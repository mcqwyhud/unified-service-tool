package providerhttp

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/mcqwyhud/unified-service-tool/internal/providerconfig"
	"github.com/mcqwyhud/unified-service-tool/internal/providerruntime"
	"github.com/mcqwyhud/unified-service-tool/internal/purchase"
	"github.com/mcqwyhud/unified-service-tool/internal/workflow"
)

func TestBusinessWorkflowExecutesOneWriteIdempotently(t *testing.T) {
	writeCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/topups" || r.Method != http.MethodPost { http.NotFound(w, r); return }
		writeCalls++
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"data":{"transaction_id":"txn-1","state":"accepted"}}`))
	}))
	defer server.Close()

	cfg := providerconfig.Config{
		SchemaVersion:"1",
		Provider:providerconfig.Provider{ID:"wallet-demo",Name:"Wallet Demo"},
		API:providerconfig.API{BaseURL:server.URL,AllowedHosts:[]string{"127.0.0.1"},Timeout:providerconfig.Duration(5_000_000_000)},
		Operations:map[string]providerconfig.Operation{
			"topup":{
				Effect:"write",Method:"POST",Path:"/topups",
				RequestMapping:map[string]string{"amount":"input.amount"},
				ResponseMapping:map[string]string{"transaction_id":"data.transaction_id","status":"data.state"},
				SuccessStatus:[]int{200},
				DefinitiveFailureStatus:[]int{400,422},
			},
		},
		Workflows:map[string]workflow.Definition{
			"wallet_topup":{
				Version:"1",
				Steps:[]workflow.Step{{ID:"submit",Operation:"topup",Input:map[string]any{"amount":"{{input.amount}}"}}},
				Output:map[string]any{"transaction_id":"{{steps.submit.transaction_id}}","status":"{{steps.submit.status}}"},
			},
		},
	}
	provider, err := New(cfg,providerruntime.New(server.Client()))
	if err != nil { t.Fatal(err) }
	service, err := purchase.NewService(provider)
	if err != nil { t.Fatal(err) }
	input := json.RawMessage(`{"amount":"12.50"}`)
	first, err := service.ExecuteBusinessWorkflow(context.Background(),"wallet-demo","wallet_topup","wallet-topup-001",input)
	if err != nil { t.Fatal(err) }
	second, err := service.ExecuteBusinessWorkflow(context.Background(),"wallet-demo","wallet_topup","wallet-topup-001",input)
	if err != nil { t.Fatal(err) }
	if string(first) != string(second) { t.Fatalf("idempotent replay changed result: first=%s second=%s",first,second) }
	if writeCalls != 1 { t.Fatalf("expected exactly one provider write, got %d",writeCalls) }
	_, err = service.ExecuteBusinessWorkflow(context.Background(),"wallet-demo","wallet_topup","wallet-topup-001",json.RawMessage(`{"amount":"99.00"}`))
	if !errors.Is(err,purchase.ErrIdempotencyConflict) { t.Fatalf("expected idempotency conflict, got %v",err) }
	if writeCalls != 1 { t.Fatalf("conflicting request caused another write: %d",writeCalls) }
}

func TestBusinessWorkflowRejectsMultipleWritesAndDestructiveOperations(t *testing.T) {
	cfg := providerconfig.Config{
		SchemaVersion:"1",
		Provider:providerconfig.Provider{ID:"wallet-demo",Name:"Wallet Demo"},
		API:providerconfig.API{BaseURL:"https://api.example.test",AllowedHosts:[]string{"api.example.test"},Timeout:providerconfig.Duration(5_000_000_000)},
		Operations:map[string]providerconfig.Operation{
			"topup":{Effect:"write",Method:"POST",Path:"/topups"},
			"withdraw":{Effect:"write",Method:"POST",Path:"/withdrawals"},
			"erase":{Effect:"destructive",Method:"DELETE",Path:"/resources"},
		},
		Workflows:map[string]workflow.Definition{
			"two_writes":{Version:"1",Steps:[]workflow.Step{{ID:"a",Operation:"topup"},{ID:"b",Operation:"withdraw"}},Output:map[string]any{"ok":true}},
			"destructive":{Version:"1",Steps:[]workflow.Step{{ID:"erase",Operation:"erase"}},Output:map[string]any{"ok":true}},
		},
	}
	provider, err := New(cfg,providerruntime.New(nil))
	if err != nil { t.Fatal(err) }
	if err := provider.ValidateBusinessWorkflow("two_writes",json.RawMessage(`{}`)); err == nil { t.Fatal("expected multiple writes to be rejected") }
	if err := provider.ValidateBusinessWorkflow("destructive",json.RawMessage(`{}`)); err == nil { t.Fatal("expected destructive operation to be rejected") }
}
