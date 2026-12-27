package providerhttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mcqwyhud/unified-service-tool/internal/providerconfig"
	"github.com/mcqwyhud/unified-service-tool/internal/providerruntime"
)

func TestGenericReadWorkflowCache(t *testing.T) {
    calls := 0
    server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        calls++
        w.Header().Set("Content-Type", "application/json")
        _, _ = w.Write([]byte(`{"value":"ok"}`))
    }))
    defer server.Close()
    cfg := providerconfig.Config{
        SchemaVersion: "1",
        Provider: providerconfig.Provider{ID: "demo", Name: "Demo"},
        API: providerconfig.API{BaseURL: server.URL, AllowedHosts: []string{"127.0.0.1"}, Timeout: providerconfig.Duration(5_000_000_000)},
        Operations: map[string]providerconfig.Operation{
            "list_items": {Effect: "read", Method: "GET", Path: "/items"},
        },
    }
    p, err := New(cfg, providerruntime.New(server.Client()), Options{CacheDir: t.TempDir()})
    if err != nil { t.Fatal(err) }
    for _, tc := range []struct{ mode string; want int }{
        {"refresh", 1}, {"prefer", 1}, {"bypass", 2}, {"refresh", 3}, {"prefer", 3},
    } {
        _, err := p.CallWorkflow(context.Background(), "list_items", json.RawMessage(`{"cache":{"mode":"`+tc.mode+`"}}`))
        if err != nil { t.Fatal(err) }
        if calls != tc.want { t.Fatalf("mode %s: got %d calls, want %d", tc.mode, calls, tc.want) }
    }
}
