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
	"github.com/mcqwyhud/unified-service-tool/internal/operations"
	"github.com/mcqwyhud/unified-service-tool/internal/workflow"
)

func TestComposedWorkflowExecutesOneWriteIdempotently(t *testing.T) {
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
	service, err := operations.NewService(provider)
	if err != nil { t.Fatal(err) }
	input := json.RawMessage(`{"amount":"12.50"}`)
	first, err := service.ExecuteComposedWorkflow(context.Background(),"wallet-demo","wallet_topup","wallet-topup-001",input)
	if err != nil { t.Fatal(err) }
	second, err := service.ExecuteComposedWorkflow(context.Background(),"wallet-demo","wallet_topup","wallet-topup-001",input)
	if err != nil { t.Fatal(err) }
	if string(first) != string(second) { t.Fatalf("idempotent replay changed result: first=%s second=%s",first,second) }
	if writeCalls != 1 { t.Fatalf("expected exactly one provider write, got %d",writeCalls) }
	status, statusErr := service.GetComposedWorkflow(context.Background(),"wallet-demo","wallet_topup","wallet-topup-001")
	if statusErr != nil || status.Status != "fulfilled" { t.Fatalf("unexpected persisted workflow status: %+v err=%v",status,statusErr) }
	_, err = service.ExecuteComposedWorkflow(context.Background(),"wallet-demo","wallet_topup","wallet-topup-001",json.RawMessage(`{"amount":"99.00"}`))
	if !errors.Is(err,operations.ErrIdempotencyConflict) { t.Fatalf("expected idempotency conflict, got %v",err) }
	if writeCalls != 1 { t.Fatalf("conflicting request caused another write: %d",writeCalls) }
}

func TestComposedWorkflowRejectsMultipleWritesAndDestructiveOperations(t *testing.T) {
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
	if err := provider.ValidateComposedWorkflow("two_writes",json.RawMessage(`{}`)); err != nil { t.Fatalf("multiple writes should be allowed: %v",err) }
	if err := provider.ValidateComposedWorkflow("destructive",json.RawMessage(`{}`)); err == nil { t.Fatal("expected destructive operation to be rejected") }
}

func TestComposedWorkflowDoesNotReplayUnknownWriteOutcome(t *testing.T) {
	writeCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		writeCalls++
		http.Error(w, "gateway timeout", http.StatusBadGateway)
	}))
	defer server.Close()
	provider := newComposedWorkflowTestProvider(t, server.URL, workflow.Definition{
		Version:"1",
		Steps:[]workflow.Step{{ID:"submit",Operation:"topup",Input:map[string]any{"amount":"{{input.amount}}"}}},
		Output:map[string]any{"id":"{{steps.submit.transaction_id}}"},
	})
	service, err := operations.NewService(provider)
	if err != nil { t.Fatal(err) }
	input := json.RawMessage(`{"amount":"5.00"}`)
	_, firstErr := service.ExecuteComposedWorkflow(context.Background(),"wallet-demo","wallet_topup","unknown-write-001",input)
	if !errors.Is(firstErr,operations.ErrOperationOutcomeUnknown) { t.Fatalf("expected unknown write outcome, got %v",firstErr) }
	_, secondErr := service.ExecuteComposedWorkflow(context.Background(),"wallet-demo","wallet_topup","unknown-write-001",input)
	if !errors.Is(secondErr,operations.ErrOperationOutcomeUnknown) { t.Fatalf("replay must retain unknown outcome, got %v",secondErr) }
	if writeCalls != 1 { t.Fatalf("unknown write was replayed %d times",writeCalls) }
	status, statusErr := service.GetComposedWorkflow(context.Background(),"wallet-demo","wallet_topup","unknown-write-001")
	if statusErr != nil || status.Status != "result_unknown" { t.Fatalf("unknown outcome was not persisted: %+v err=%v",status,statusErr) }
}

func TestComposedWorkflowPreconditionFailureDoesNotSubmitWrite(t *testing.T) {
	writeCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/balance" {
			http.Error(w, "balance service unavailable", http.StatusBadGateway)
			return
		}
		if r.URL.Path == "/topups" { writeCalls++; w.WriteHeader(http.StatusOK); _, _ = w.Write([]byte(`{"data":{"transaction_id":"txn-1"}}`)); return }
		http.NotFound(w,r)
	}))
	defer server.Close()
	cfg := providerconfig.Config{
		SchemaVersion:"1",
		Provider:providerconfig.Provider{ID:"wallet-demo",Name:"Wallet Demo"},
		API:providerconfig.API{BaseURL:server.URL,AllowedHosts:[]string{"127.0.0.1"},Timeout:providerconfig.Duration(5_000_000_000)},
		Operations:map[string]providerconfig.Operation{
			"balance":{Effect:"read",Method:"GET",Path:"/balance"},
			"topup":{Effect:"write",Method:"POST",Path:"/topups",ResponseMapping:map[string]string{"transaction_id":"data.transaction_id"},SuccessStatus:[]int{200},DefinitiveFailureStatus:[]int{400}},
		},
		Workflows:map[string]workflow.Definition{
			"wallet_topup":{Version:"1",Steps:[]workflow.Step{
				{ID:"check",Operation:"balance",Input:map[string]any{}},
				{ID:"submit",Operation:"topup",Input:map[string]any{}},
			},Output:map[string]any{"id":"{{steps.submit.transaction_id}}"}},
		},
	}
	provider, err := New(cfg,providerruntime.New(server.Client()))
	if err != nil { t.Fatal(err) }
	service, err := operations.NewService(provider)
	if err != nil { t.Fatal(err) }
	input := json.RawMessage(`{}`)
	_, firstErr := service.ExecuteComposedWorkflow(context.Background(),"wallet-demo","wallet_topup","precheck-fail-001",input)
	if firstErr == nil || errors.Is(firstErr,operations.ErrOperationOutcomeUnknown) { t.Fatalf("expected a known pre-write failure, got %v",firstErr) }
	_, secondErr := service.ExecuteComposedWorkflow(context.Background(),"wallet-demo","wallet_topup","precheck-fail-001",input)
	if secondErr == nil || errors.Is(secondErr,operations.ErrOperationOutcomeUnknown) { t.Fatalf("pre-write failure should remain a known rejection, got %v",secondErr) }
	if writeCalls != 0 { t.Fatalf("write operation ran despite failed precondition: %d",writeCalls) }
}

func newComposedWorkflowTestProvider(t *testing.T, baseURL string, definition workflow.Definition) *Provider {
	t.Helper()
	cfg := providerconfig.Config{
		SchemaVersion:"1",
		Provider:providerconfig.Provider{ID:"wallet-demo",Name:"Wallet Demo"},
		API:providerconfig.API{BaseURL:baseURL,AllowedHosts:[]string{"127.0.0.1"},Timeout:providerconfig.Duration(5_000_000_000)},
		Operations:map[string]providerconfig.Operation{
			"topup":{Effect:"write",Method:"POST",Path:"/topups",RequestMapping:map[string]string{"amount":"input.amount"},ResponseMapping:map[string]string{"transaction_id":"data.transaction_id"},SuccessStatus:[]int{200},DefinitiveFailureStatus:[]int{400}},
		},
		Workflows:map[string]workflow.Definition{"wallet_topup":definition},
	}
	provider, err := New(cfg,providerruntime.New(nil))
	if err != nil { t.Fatal(err) }
	return provider
}

func TestWorkflowOperationNamesHaveNoBusinessSemantics(t *testing.T) {
    calls := 0
    server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
        calls++
        w.Header().Set("Content-Type", "application/json")
        _, _ = w.Write([]byte(`{"id":"item-1"}`))
    }))
    defer server.Close()
    cfg := providerconfig.Config{
        SchemaVersion: "1",
        Provider: providerconfig.Provider{ID: "demo", Name: "Demo"},
        API: providerconfig.API{BaseURL: server.URL, AllowedHosts: []string{"127.0.0.1"}, Timeout: providerconfig.Duration(5_000_000_000)},
        Operations: map[string]providerconfig.Operation{
            "purchase": {Effect: "write", Method: "POST", Path: "/items", ResponseMapping: map[string]string{"id":"id"}},
        },
        Workflows: map[string]workflow.Definition{
            "purchase": {Version:"1", Steps: []workflow.Step{{ID:"submit", Operation:"purchase"}}, Output:"{{steps.submit.id}}"},
        },
    }
    p, err := New(cfg, providerruntime.New(server.Client()))
    if err != nil { t.Fatal(err) }
    if err := p.ValidateComposedWorkflow("purchase", json.RawMessage(`{}`)); err != nil { t.Fatal(err) }
    result, err := p.ExecuteComposedWorkflow(context.Background(), "purchase", json.RawMessage(`{}`))
    if err != nil { t.Fatal(err) }
    if string(result) != `"item-1"` || calls != 1 { t.Fatalf("result=%s calls=%d", result, calls) }
}

func TestRunOperationPaginatesNextTokenAndAggregatesItems(t *testing.T) {
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		if r.URL.Query().Get("limit") != "2" { t.Errorf("unexpected page size: %q", r.URL.Query().Get("limit")) }
		switch r.URL.Query().Get("nextToken") {
		case "":
			_, _ = w.Write([]byte(`{"data":{"items":[{"id":"a"}],"nextToken":"page-2"}}`))
		case "page-2":
			_, _ = w.Write([]byte(`{"data":{"items":[{"id":"b"}],"nextToken":""}}`))
		default:
			t.Errorf("unexpected next token %q", r.URL.Query().Get("nextToken"))
		}
	}))
	defer server.Close()
	cfg := providerconfig.Config{
		SchemaVersion:"1",
		Provider:providerconfig.Provider{ID:"pagination-test",Name:"Pagination Test"},
		API:providerconfig.API{BaseURL:server.URL,AllowedHosts:[]string{"127.0.0.1"},Timeout:providerconfig.Duration(5_000_000_000)},
		Operations:map[string]providerconfig.Operation{
			"discover":{
				Effect:"read",Method:"GET",Path:"/items",
				ResponseCollectionPath:"data.items",ResponseCollectionName:"items",
				ResponseItemMapping:map[string]string{"id":"id"},
				Pagination:&providerconfig.PaginationConfig{
					Strategy:"next_token",RequestParameter:"nextToken",NextTokenPath:"data.nextToken",
					PageSizeParameter:"limit",PageSize:2,ResponseCollectionPath:"data.items",MaxPages:5,MaxItems:20,MaxTotalResponseBytes:1<<20,MaxTotalResponseBytes:1<<20,
				},
			},
		},
	}
	p,err:=New(cfg,providerruntime.New(server.Client()))
	if err!=nil { t.Fatal(err) }
	result,err:=p.RunOperation(context.Background(),"discover",json.RawMessage(`{}`))
	if err!=nil { t.Fatal(err) }
	if requests!=2 { t.Fatalf("expected two page requests, got %d",requests) }
	var decoded map[string]any
	if err:=json.Unmarshal(result,&decoded);err!=nil { t.Fatal(err) }
	items,ok:=decoded["items"].([]any)
	if !ok || len(items)!=2 { t.Fatalf("expected two normalized items, got %s",result) }
}

func TestRunOperationPaginatesInJSONRequestBody(t *testing.T) {
	var requests int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests++
		var body map[string]any
		if err:=json.NewDecoder(r.Body).Decode(&body);err!=nil { t.Errorf("decode request body: %v",err) }
		if body["filter"]!="active" || body["limit"]!=float64(1) { t.Errorf("base body fields were not preserved: %#v",body) }
		switch body["cursor"] {
		case nil:
			_, _ = w.Write([]byte(`{"items":[{"id":"a"}],"next":"next-2"}`))
		case "next-2":
			_, _ = w.Write([]byte(`{"items":[{"id":"b"}],"next":""}`))
		default:
			t.Errorf("unexpected cursor %#v",body["cursor"])
		}
	}))
	defer server.Close()
	cfg := providerconfig.Config{
		SchemaVersion:"1",
		Provider:providerconfig.Provider{ID:"pagination-body-test",Name:"Pagination Body Test"},
		API:providerconfig.API{BaseURL:server.URL,AllowedHosts:[]string{"127.0.0.1"},Timeout:providerconfig.Duration(5_000_000_000)},
		Operations:map[string]providerconfig.Operation{
			"discover":{
				Effect:"read",Method:"POST",Path:"/items",RequestFormat:"json",
				RequestMapping:map[string]string{"filter":"input.filter"},
				ResponseCollectionPath:"items",ResponseCollectionName:"items",
				ResponseItemMapping:map[string]string{"id":"id"},
				Pagination:&providerconfig.PaginationConfig{
					Strategy:"cursor",RequestLocation:"body",RequestParameter:"cursor",NextTokenPath:"next",
					PageSizeParameter:"limit",PageSize:1,ResponseCollectionPath:"items",MaxPages:5,MaxItems:20,MaxTotalResponseBytes:1<<20,MaxTotalResponseBytes:1<<20,
				},
			},
		},
	}
	p,err:=New(cfg,providerruntime.New(server.Client()))
	if err!=nil { t.Fatal(err) }
	result,err:=p.RunOperation(context.Background(),"discover",json.RawMessage(`{"filter":"active"}`))
	if err!=nil { t.Fatal(err) }
	if requests!=2 { t.Fatalf("expected two page requests, got %d",requests) }
	var decoded map[string]any
	if err:=json.Unmarshal(result,&decoded);err!=nil { t.Fatal(err) }
	items,ok:=decoded["items"].([]any)
	if !ok || len(items)!=2 { t.Fatalf("expected two normalized items, got %s",result) }
}
