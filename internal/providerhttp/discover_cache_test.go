package providerhttp

import (
	"encoding/json"
	"path/filepath"
	"testing"

	"github.com/mcqwyhud/unified-service-tool/internal/providerconfig"
)

func TestDiscoverCacheRoundTripAndOperationIsolation(t *testing.T) {
	provider := &Provider{
		config: providerconfig.Config{Provider: providerconfig.Provider{ID: "demo"}},
		cacheDir: t.TempDir(),
	}
	input := map[string]any{"parameters": map[string]any{"region": "us"}}
	key, err := cacheKey("discover", input)
	if err != nil { t.Fatal(err) }
	otherOperationKey, err := cacheKey("list", input)
	if err != nil { t.Fatal(err) }
	if key == otherOperationKey { t.Fatal("cache keys must include operation") }

	want := map[string]any{"resources": []any{map[string]any{"id": "r-1", "region": "us"}}}
	if err := provider.writeCache(key, "discover", input, want); err != nil { t.Fatal(err) }
	var got map[string]any
	ok, err := provider.readCache(key, "discover", &got)
	if err != nil { t.Fatal(err) }
	if !ok { t.Fatal("expected cache hit") }
	encodedWant, _ := json.Marshal(want)
	encodedGot, _ := json.Marshal(got)
	if string(encodedWant) != string(encodedGot) { t.Fatalf("cache mismatch: got %s want %s", encodedGot, encodedWant) }
	if _, err := filepath.Rel(provider.cacheDir, provider.cacheFile(key)); err != nil { t.Fatal(err) }

	var missing map[string]any
	ok, err = provider.readCache(otherOperationKey, "list", &missing)
	if err != nil { t.Fatal(err) }
	if ok { t.Fatal("expected cache miss for a different operation") }
}

func TestDiscoverCacheDisabledWithoutDirectory(t *testing.T) {
	provider := &Provider{config: providerconfig.Config{Provider: providerconfig.Provider{ID: "demo"}}}
	if err := provider.writeCache("key", "discover", map[string]string{}, map[string]string{"ok": "yes"}); err != nil { t.Fatal(err) }
	var got map[string]string
	ok, err := provider.readCache("key", "discover", &got)
	if err != nil { t.Fatal(err) }
	if ok { t.Fatal("cache should be disabled without a configured directory") }
}
