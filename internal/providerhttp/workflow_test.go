package providerhttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mcqwyhud/unified-service-tool/internal/providerconfig"
	"github.com/mcqwyhud/unified-service-tool/internal/providerruntime"
	"github.com/mcqwyhud/unified-service-tool/internal/workflow"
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


func TestProviderCallDispatchesSameNamedComposedReadWorkflow(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"offers":[{"id":"region"}]}`))
	}))
	defer server.Close()
	cfg := providerconfig.Config{
		SchemaVersion: "1",
		Provider: providerconfig.Provider{ID:"demo",Name:"Demo"},
		API: providerconfig.API{BaseURL:server.URL,AllowedHosts:[]string{"127.0.0.1"},Timeout:providerconfig.Duration(5_000_000_000)},
		Operations: map[string]providerconfig.Operation{
			"discover": {Effect:"read",Method:"GET",Path:"/discover"},
		},
		Workflows: map[string]workflow.Definition{
			"discover": {
				Version:"1",
				InputSchema:map[string]any{"type":"object","properties":map[string]any{},"additionalProperties":false},
				Steps:[]workflow.Step{{
					ID:"all",
					Operation:"discover",
					ForEachValues:[]any{map[string]any{"days":30},map[string]any{"days":90}},
					Input:map[string]any{"parameters":"{{item}}"},
					Collect:"offers",
				}},
				Output:map[string]any{"offers":"{{steps.all}}"},
			},
		},
	}
	p, err := New(cfg,providerruntime.New(server.Client()))
	if err != nil { t.Fatal(err) }
	schema, err := p.WorkflowSchema("discover")
	if err != nil { t.Fatal(err) }
	if string(schema) == "null" || len(schema)==0 { t.Fatalf("expected composed workflow schema, got %s",schema) }
	result, err := p.CallWorkflow(context.Background(),"discover",json.RawMessage(`{}`))
	if err != nil { t.Fatal(err) }
	var decoded struct { Offers []map[string]any `json:"offers"` }
	if err := json.Unmarshal(result,&decoded); err != nil { t.Fatal(err) }
	if calls != 2 || len(decoded.Offers) != 2 { t.Fatalf("expected two calls and two merged offers, calls=%d result=%s",calls,result) }
}

func TestSingleOperationRendersFinalOutputButKeepsComposedStepResponseRaw(t *testing.T) {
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
			"get_value": {
				Effect: "read", Method: "GET", Path: "/value",
				ResponseMapping: map[string]string{"value": "value"},
				Output: map[string]any{"data": []any{map[string]any{
					"编号": "value_record", "类型": "record", "名称": "Value",
					"字段定义": []any{map[string]any{"编号": "value", "名称": "Value"}},
					"数据": []any{[]any{"{{response.value}}"}},
				}}},
			},
		},
		Workflows: map[string]workflow.Definition{
			"combined": {
				Version: "1",
				InputSchema: map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false},
				Steps: []workflow.Step{{ID: "source", Operation: "get_value", Input: map[string]any{}}},
				Output: map[string]any{"intermediate": "{{steps.source.value}}"},
			},
		},
	}
	p, err := New(cfg, providerruntime.New(server.Client()))
	if err != nil { t.Fatal(err) }
	result, err := p.CallWorkflow(context.Background(), "get_value", json.RawMessage(`{}`))
	if err != nil { t.Fatal(err) }
	var contract map[string]any
	if err := json.Unmarshal(result, &contract); err != nil { t.Fatal(err) }
	data := contract["data"].([]any)
	record := data[0].(map[string]any)
	rows := record["数据"].([]any)
	if rows[0].([]any)[0] != "ok" { t.Fatalf("unexpected final output: %s", result) }
	composed, err := p.CallComposedWorkflow(context.Background(), "combined", json.RawMessage(`{}`))
	if err != nil { t.Fatal(err) }
	var intermediate map[string]any
	if err := json.Unmarshal(composed, &intermediate); err != nil { t.Fatal(err) }
	if intermediate["intermediate"] != "ok" { t.Fatalf("composed workflow received wrapped output: %s", composed) }
	if calls != 2 { t.Fatalf("expected two API calls, got %d", calls) }
}
