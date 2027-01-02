package extensions

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/devnullvoid/pvetui/internal/cache"
	"github.com/devnullvoid/pvetui/internal/config"
	"github.com/devnullvoid/pvetui/internal/logger"
)

// Host service operations shared by plugin actions.
const (
	SettingsProtectOperation   = "settings.protect"
	SettingsUnprotectOperation = "settings.unprotect"
	CacheGetOperation          = "cache.get"
	CacheSetOperation          = "cache.set"
	CacheDeleteOperation       = "cache.delete"
	CacheClearOperation        = "cache.clear"
	LogWriteOperation          = "log.write"
)

const (
	maxHostServiceValueBytes = 64 << 10
	maxCacheKeyBytes         = 256
	maxCacheValueBytes       = 1 << 20
	maxLogMessageBytes       = 4096
	maxCacheTTL              = 30 * 24 * time.Hour
)

type cacheGetResult struct {
	Found bool            `json:"found"`
	Value json.RawMessage `json:"value,omitempty"`
}

func isSharedHostServiceOperation(operation string) bool {
	switch operation {
	case CacheGetOperation, CacheSetOperation, CacheDeleteOperation, CacheClearOperation, LogWriteOperation:
		return true
	default:
		return false
	}
}

func validCacheKey(key string) bool {
	if key == "" || len(key) > maxCacheKeyBytes {
		return false
	}
	for _, r := range key {
		if r < 0x21 || r > 0x7e || r == '/' || r == '\\' {
			return false
		}
	}
	return true
}

func rawServiceString(value json.RawMessage) (string, error) {
	if len(value) == 0 || len(value) > maxHostServiceValueBytes {
		return "", fmt.Errorf("invalid settings value")
	}
	var text string
	if err := json.Unmarshal(value, &text); err != nil || len(text) > maxHostServiceValueBytes {
		return "", fmt.Errorf("invalid settings value")
	}
	return text, nil
}

func runHostService(dir string, action Action, event pluginEvent) (any, bool, error) {
	operation := event.Operation
	if !slices.Contains(action.HostOperations, operation) {
		return nil, true, fmt.Errorf("host operation not granted")
	}
	switch operation {
	case SettingsProtectOperation:
		value, err := rawServiceString(event.Value)
		if err != nil {
			return nil, true, err
		}
		keyDir := filepath.Join(pluginDataDir(dir), "keys")
		encrypted, err := config.EncryptFieldAt(keyDir, value)
		if err != nil {
			return nil, true, fmt.Errorf("protect setting: %w", err)
		}
		return encrypted, true, nil
	case SettingsUnprotectOperation:
		value, err := rawServiceString(event.Value)
		if err != nil {
			return nil, true, err
		}
		keyDir := filepath.Join(pluginDataDir(dir), "keys")
		plaintext, err := config.DecryptFieldAt(keyDir, value)
		if err != nil {
			return nil, true, fmt.Errorf("unprotect setting: %w", err)
		}
		if len(plaintext) > maxHostServiceValueBytes {
			return nil, true, fmt.Errorf("unprotected setting is too large")
		}
		return plaintext, true, nil
	case CacheGetOperation, CacheSetOperation, CacheDeleteOperation, CacheClearOperation:
		if operation != CacheClearOperation && !validCacheKey(event.Key) {
			return nil, true, fmt.Errorf("invalid cache key")
		}
		ns := cache.GetNamespacedCache(filepath.Base(filepath.Clean(dir)))
		switch operation {
		case CacheGetOperation:
			var value json.RawMessage
			found, err := ns.Get(event.Key, &value)
			if err != nil {
				return nil, true, fmt.Errorf("cache get: %w", err)
			}
			if !found {
				return cacheGetResult{}, true, nil
			}
			return cacheGetResult{Found: true, Value: value}, true, nil
		case CacheSetOperation:
			if len(event.Value) == 0 || len(event.Value) > maxCacheValueBytes || !json.Valid(event.Value) {
				return nil, true, fmt.Errorf("invalid cache value")
			}
			if event.TTLMS < 0 || time.Duration(event.TTLMS)*time.Millisecond > maxCacheTTL {
				return nil, true, fmt.Errorf("invalid cache TTL")
			}
			if err := ns.Set(event.Key, json.RawMessage(event.Value), time.Duration(event.TTLMS)*time.Millisecond); err != nil {
				return nil, true, fmt.Errorf("cache set: %w", err)
			}
			return true, true, nil
		case CacheDeleteOperation:
			if err := ns.Delete(event.Key); err != nil {
				return nil, true, fmt.Errorf("cache delete: %w", err)
			}
			return true, true, nil
		case CacheClearOperation:
			if err := ns.Clear(); err != nil {
				return nil, true, fmt.Errorf("cache clear: %w", err)
			}
			return true, true, nil
		}
	case LogWriteOperation:
		message := event.Message
		if len(message) > maxLogMessageBytes {
			return nil, true, fmt.Errorf("log message is too large")
		}
		lg := logger.GetPackageLogger(filepath.Base(filepath.Clean(dir)))
		switch strings.ToLower(strings.TrimSpace(event.Level)) {
		case "debug":
			lg.Debug("%s", message)
		case "info", "":
			lg.Info("%s", message)
		case "warn", "warning", "error":
			lg.Error("%s", message)
		default:
			return nil, true, fmt.Errorf("invalid log level")
		}
		return true, true, nil
	}
	return nil, false, nil
}
