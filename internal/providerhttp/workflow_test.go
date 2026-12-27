package providerhttp

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mcqwyhud/unified-service-tool/internal/providerconfig"
	"github.com/mcqwyhud/unified-service-tool/internal/providerruntime"
	"github.com/mcqwyhud/unified-service-tool/internal/purchase"
	"github.com/mcqwyhud/unified-service-tool/internal/workflow"
)

func TestPurchaseWorkflowKeepsAcceptedOrderWhenOptionalReadFails(t *testing.T) {
	purchaseCalls, statusCalls := 0, 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/purchase":
			purchaseCalls++
			if r.Method != http.MethodPost { t.Errorf("purchase method = %s", r.Method) }
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"data":{"id":"order-1","state":"accepted"}}`))
		case "/orders/order-1":
			statusCalls++
			http.Error(w, "temporary status lookup failure", http.StatusBadGateway)
		default:
			http.NotFound(w, r)
		}
	}))
	defer server.Close()

	cfg := providerconfig.Config{
		SchemaVersion:"1",
		Provider:providerconfig.Provider{ID:"demo",Name:"Demo"},
		API:providerconfig.API{BaseURL:server.URL,AllowedHosts:[]string{"127.0.0.1"},Timeout:providerconfig.Duration(5_000_000_000)},
		Operations:map[string]providerconfig.Operation{
			"purchase":{
				Effect:"write",Method:"POST",Path:"/purchase",
				RequestMapping:map[string]string{"product":"offer.product_id","quantity":"request.quantity"},
				ResponseMapping:map[string]string{"id":"data.id","status":"data.state"},
				SuccessStatus:[]int{200},
				DefinitiveFailureStatus:[]int{400,422},
			},
			"order_status":{
				Effect:"read",Method:"GET",Path:"/orders/{id}",
				PathParameters:map[string]string{"id":"input.order_id"},
				ResponseMapping:map[string]string{"status":"data.state"},
			},
		},
		Workflows:map[string]workflow.Definition{
			"purchase":{
				Version:"1",
				Steps:[]workflow.Step{
					{ID:"submit",Operation:"purchase",Input:map[string]any{
						"request":"{{input.request}}",
						"offer":"{{input.offer}}",
					}},
					{ID:"status",Operation:"order_status",Input:map[string]any{
						"order_id":"{{steps.submit.id}}",
					},OnError:"continue"},
				},
				Output:map[string]any{
					"id":"{{steps.submit.id}}",
					"status":"{{steps.submit.status}}",
				},
			},
		},
	}
	provider, err := New(cfg,providerruntime.New(server.Client()))
	if err != nil { t.Fatal(err) }
	order, err := provider.Purchase(context.Background(),
		purchase.Request{Category:"test",Quantity:2},
		purchase.Offer{ProductID:"sku-1"},
	)
	if err != nil { t.Fatal(err) }
	if order.ID != "order-1" || order.Status != purchase.OrderAccepted {
		t.Fatalf("purchase result was not preserved: %+v", order)
	}
	if purchaseCalls != 1 || statusCalls != 1 {
		t.Fatalf("unexpected API call counts: purchase=%d status=%d",purchaseCalls,statusCalls)
	}
	encoded, _ := json.Marshal(order)
	if !json.Valid(encoded) { t.Fatal("purchase workflow returned invalid order JSON") }
}

func TestPurchaseWithoutConfiguredPipelineUsesGenericEngine(t *testing.T) {
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/purchase" || r.Method != http.MethodPost { http.NotFound(w,r); return }
		w.Header().Set("Content-Type","application/json")
		_, _ = w.Write([]byte(`{"data":{"id":"legacy-order","state":"accepted"}}`))
	}))
	defer server.Close()
	cfg := providerconfig.Config{
		SchemaVersion:"1",
		Provider:providerconfig.Provider{ID:"legacy-demo",Name:"Legacy Demo"},
		API:providerconfig.API{BaseURL:server.URL,AllowedHosts:[]string{"127.0.0.1"},Timeout:providerconfig.Duration(5_000_000_000)},
		Operations:map[string]providerconfig.Operation{
			"purchase":{
				Effect:"write",Method:"POST",Path:"/purchase",
				RequestMapping:map[string]string{"product":"offer.product_id","quantity":"request.quantity"},
				ResponseMapping:map[string]string{"id":"data.id","status":"data.state"},
				SuccessStatus:[]int{200},
				DefinitiveFailureStatus:[]int{400,422},
			},
		},
	}
	provider, err := New(cfg,providerruntime.New(server.Client()))
	if err != nil { t.Fatal(err) }
	order, err := provider.Purchase(context.Background(),purchase.Request{Category:"test",Quantity:1},purchase.Offer{ProductID:"sku-legacy"})
	if err != nil { t.Fatal(err) }
	if order.ID != "legacy-order" || order.Status != purchase.OrderAccepted { t.Fatalf("unexpected order: %+v",order) }
	if calls != 1 { t.Fatalf("expected one purchase request, got %d",calls) }
}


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
