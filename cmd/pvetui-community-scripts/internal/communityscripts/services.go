package communityscripts

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// Cache is the plugin-local cache contract backed by host cache operations in production.
type Cache interface {
	Get(key string, dest any) (bool, error)
	Set(key string, value any, ttl time.Duration) error
	Delete(key string) error
	Clear() error
	Close() error
}

// Logger is the minimal plugin logger contract; production forwards messages to the host log.
type Logger interface {
	Debug(format string, args ...any)
}

type noopLogger struct{}

func (noopLogger) Debug(string, ...any) {}

type memoryItem struct {
	data      json.RawMessage
	expiresAt time.Time
}

// MemoryCache is a small in-memory cache used as the default and by tests.
type MemoryCache struct {
	mu    sync.Mutex
	items map[string]memoryItem
}

// NewMemoryCache creates an empty in-memory cache.
func NewMemoryCache() *MemoryCache {
	return &MemoryCache{items: make(map[string]memoryItem)}
}

func (c *MemoryCache) Get(key string, dest any) (bool, error) {
	c.mu.Lock()
	item, ok := c.items[key]
	if ok && !item.expiresAt.IsZero() && time.Now().After(item.expiresAt) {
		delete(c.items, key)
		ok = false
	}
	c.mu.Unlock()
	if !ok {
		return false, nil
	}
	if err := json.Unmarshal(item.data, dest); err != nil {
		return false, fmt.Errorf("decode cached value: %w", err)
	}
	return true, nil
}

func (c *MemoryCache) Set(key string, value any, ttl time.Duration) error {
	data, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode cached value: %w", err)
	}
	var expires time.Time
	if ttl > 0 {
		expires = time.Now().Add(ttl)
	}
	c.mu.Lock()
	c.items[key] = memoryItem{data: data, expiresAt: expires}
	c.mu.Unlock()
	return nil
}

func (c *MemoryCache) Delete(key string) error {
	c.mu.Lock()
	delete(c.items, key)
	c.mu.Unlock()
	return nil
}

func (c *MemoryCache) Clear() error {
	c.mu.Lock()
	c.items = make(map[string]memoryItem)
	c.mu.Unlock()
	return nil
}

func (c *MemoryCache) Close() error { return nil }

var (
	serviceMu     sync.RWMutex
	pluginCache   Cache  = NewMemoryCache()
	scriptsLogger Logger = noopLogger{}
)

// SetHostServices configures host-backed cache and log adapters for this plugin process.
func SetHostServices(cache Cache, logger Logger) {
	serviceMu.Lock()
	defer serviceMu.Unlock()
	if cache != nil {
		pluginCache = cache
	}
	if logger != nil {
		scriptsLogger = logger
	}
}

func getPluginCache() Cache {
	serviceMu.RLock()
	defer serviceMu.RUnlock()
	return pluginCache
}

func getScriptsLogger() Logger {
	serviceMu.RLock()
	defer serviceMu.RUnlock()
	return scriptsLogger
}

func expandHomePath(path string) string {
	path = strings.TrimSpace(path)
	if path == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			return home
		}
		return path
	}
	if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		if home, err := os.UserHomeDir(); err == nil {
			return filepath.Join(home, path[2:])
		}
	}
	return path
}
