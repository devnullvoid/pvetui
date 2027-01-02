package extensions

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestHostSettingsProtectRoundTrip(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "plugins", "settings-plugin")
	action := Action{ID: "settings", Label: "Settings", Scope: "global", HostOperations: []string{SettingsProtectOperation, SettingsUnprotectOperation}}
	value, _ := json.Marshal("secret-value")
	encrypted, handled, err := runHostService(dir, action, pluginEvent{Operation: SettingsProtectOperation, Value: value})
	if err != nil || !handled {
		t.Fatalf("protect handled=%v err=%v", handled, err)
	}
	protected, ok := encrypted.(string)
	if !ok || !strings.HasPrefix(protected, "age1:") {
		t.Fatalf("unexpected protected value %#v", encrypted)
	}
	encryptedJSON, _ := json.Marshal(protected)
	decrypted, handled, err := runHostService(dir, action, pluginEvent{Operation: SettingsUnprotectOperation, Value: encryptedJSON})
	if err != nil || !handled || decrypted != "secret-value" {
		t.Fatalf("unprotect handled=%v value=%v err=%v", handled, decrypted, err)
	}
}

func TestHostCacheOperations(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "plugins", "cache-plugin")
	ops := []string{CacheGetOperation, CacheSetOperation, CacheDeleteOperation, CacheClearOperation}
	action := Action{ID: "cache", Label: "Cache", Scope: "global", HostOperations: ops}
	setValue := json.RawMessage(`{"answer":42}`)
	if _, handled, err := runHostService(dir, action, pluginEvent{Operation: CacheSetOperation, Key: "demo:key", Value: setValue, TTLMS: 60_000}); err != nil || !handled {
		t.Fatalf("cache.set handled=%v err=%v", handled, err)
	}
	got, handled, err := runHostService(dir, action, pluginEvent{Operation: CacheGetOperation, Key: "demo:key"})
	if err != nil || !handled {
		t.Fatalf("cache.get handled=%v err=%v", handled, err)
	}
	if result, ok := got.(cacheGetResult); !ok || !result.Found || string(result.Value) != string(setValue) {
		t.Fatalf("unexpected cache result %#v", got)
	}
	if _, _, err := runHostService(dir, action, pluginEvent{Operation: CacheDeleteOperation, Key: "demo:key"}); err != nil {
		t.Fatal(err)
	}
	got, _, err = runHostService(dir, action, pluginEvent{Operation: CacheGetOperation, Key: "demo:key"})
	if err != nil || got.(cacheGetResult).Found {
		t.Fatalf("deleted cache key still found: %#v, %v", got, err)
	}
	if _, _, err := runHostService(dir, action, pluginEvent{Operation: CacheClearOperation}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := runHostService(dir, action, pluginEvent{Operation: CacheSetOperation, Key: "bad/key", Value: setValue}); err == nil {
		t.Fatal("accepted cache key with slash")
	}
}

func TestHostLogWriteValidatesLevel(t *testing.T) {
	t.Parallel()
	dir := filepath.Join(t.TempDir(), "plugins", "log-plugin")
	action := Action{ID: "log", Label: "Log", Scope: "global", HostOperations: []string{LogWriteOperation}}
	if _, handled, err := runHostService(dir, action, pluginEvent{Operation: LogWriteOperation, Level: "debug", Message: "hello"}); err != nil || !handled {
		t.Fatalf("log.write handled=%v err=%v", handled, err)
	}
	if _, _, err := runHostService(dir, action, pluginEvent{Operation: LogWriteOperation, Level: "loud", Message: "hello"}); err == nil {
		t.Fatal("accepted invalid log level")
	}
	if _, _, err := runHostService(dir, Action{ID: "log", Label: "Log", Scope: "global"}, pluginEvent{Operation: LogWriteOperation, Level: "info", Message: "hello"}); err == nil {
		t.Fatal("accepted ungranted host service")
	}
}
