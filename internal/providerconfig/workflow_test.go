package providerconfig

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mcqwyhud/unified-service-tool/internal/workflow"
)

func TestLoadDirectoryLoadsDeclarativeBusinessWorkflow(t *testing.T) {
	root := t.TempDir()
	providerDir := filepath.Join(root, "providers", "demo")
	if err := os.MkdirAll(filepath.Join(providerDir, "workflows"), 0700); err != nil { t.Fatal(err) }
	if err := os.MkdirAll(filepath.Join(providerDir, "business_workflows"), 0700); err != nil { t.Fatal(err) }
	provider := `schema_version: "1"
provider:
  id: demo
  name: Demo
api:
  base_url: https://api.example.test
  allowed_hosts: [api.example.test]
  timeout: 10s
`
	if err := os.WriteFile(filepath.Join(providerDir, "provider.yaml"), []byte(provider), 0600); err != nil { t.Fatal(err) }
	operation := `effect: read
method: GET
path: /balance
response_mapping:
  amount: data.amount
`
	if err := os.WriteFile(filepath.Join(providerDir, "workflows", "balance.yaml"), []byte(operation), 0600); err != nil { t.Fatal(err) }
	definition := `version: "1"
steps:
  - id: account
    operation: balance
    input: {}
output:
  balance: "{{steps.account.amount}}"
`
	if err := os.WriteFile(filepath.Join(providerDir, "business_workflows", "account_balance.yaml"), []byte(definition), 0600); err != nil { t.Fatal(err) }
	configs, err := LoadDirectory(root)
	if err != nil { t.Fatal(err) }
	if len(configs) != 1 { t.Fatalf("expected one provider, got %d", len(configs)) }
	loaded, ok := configs[0].Workflows["account_balance"]
	if !ok || len(loaded.Steps) != 1 || loaded.Steps[0].Operation != "balance" {
		t.Fatalf("business workflow was not loaded: %+v", configs[0].Workflows)
	}
}

func TestBusinessWorkflowRejectsUnknownOperationAndIgnoredWriteFailure(t *testing.T) {
	base := Config{
		SchemaVersion: "1",
		Provider: Provider{ID:"demo", Name:"Demo"},
		API: API{BaseURL:"https://api.example.test",AllowedHosts:[]string{"api.example.test"},Timeout:Duration(10_000_000_000)},
		Operations: map[string]Operation{"charge":{Effect:"write",Method:"POST",Path:"/charge"}},
	}
	base.Workflows = map[string]workflow.Definition{
		"bad": {Version:"1",Steps:[]workflow.Step{{ID:"unknown",Operation:"missing"}},Output:map[string]any{"ok":true}},
	}
	if err := base.Validate(); err == nil { t.Fatal("expected unknown operation reference rejection") }
	base.Workflows = map[string]workflow.Definition{
		"bad": {Version:"1",Steps:[]workflow.Step{{ID:"charge",Operation:"charge",OnError:"continue"}},Output:map[string]any{"ok":true}},
	}
	if err := base.Validate(); err == nil { t.Fatal("expected non-read on_error continue rejection") }
}

func TestPurchaseBusinessWorkflowAllowsOnlyOnePurchaseWrite(t *testing.T) {
	cfg := Config{
		SchemaVersion:"1",
		Provider:Provider{ID:"demo",Name:"Demo"},
		API:API{BaseURL:"https://api.example.test",AllowedHosts:[]string{"api.example.test"},Timeout:Duration(10_000_000_000)},
		Operations:map[string]Operation{
			"purchase":{Effect:"write",Method:"POST",Path:"/purchase"},
			"balance":{Effect:"read",Method:"GET",Path:"/balance"},
		},
		Workflows:map[string]workflow.Definition{
			"purchase":{Version:"1",Steps:[]workflow.Step{
				{ID:"submit1",Operation:"purchase"},
				{ID:"submit2",Operation:"purchase"},
			},Output:map[string]any{"ok":true}},
		},
	}
	if err := cfg.Validate(); err == nil { t.Fatal("expected duplicate purchase writes to be rejected") }
}

