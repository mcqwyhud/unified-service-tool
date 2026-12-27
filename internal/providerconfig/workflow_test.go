package providerconfig

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mcqwyhud/unified-service-tool/internal/workflow"
)

func TestLoadDirectoryLoadsDeclarativeComposedWorkflow(t *testing.T) {
	root := t.TempDir()
	providerDir := filepath.Join(root, "providers", "demo")
	if err := os.MkdirAll(filepath.Join(providerDir, "workflows"), 0700); err != nil { t.Fatal(err) }
	if err := os.MkdirAll(filepath.Join(providerDir, "composed_workflows"), 0700); err != nil { t.Fatal(err) }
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
	if err := os.WriteFile(filepath.Join(providerDir, "composed_workflows", "account_balance.yaml"), []byte(definition), 0600); err != nil { t.Fatal(err) }
	configs, err := LoadDirectory(root)
	if err != nil { t.Fatal(err) }
	if len(configs) != 1 { t.Fatalf("expected one provider, got %d", len(configs)) }
	loaded, ok := configs[0].Workflows["account_balance"]
	if !ok || len(loaded.Steps) != 1 || loaded.Steps[0].Operation != "balance" {
		t.Fatalf("composed workflow was not loaded: %+v", configs[0].Workflows)
	}
}

func TestComposedWorkflowRejectsUnknownOperationAndIgnoredWriteFailure(t *testing.T) {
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

func TestWorkflowNamesDoNotImplyBusinessRules(t *testing.T) {
	cfg := Config{
		SchemaVersion: "1",
		Provider: Provider{ID: "demo", Name: "Demo"},
		API: API{BaseURL: "https://api.example.test", AllowedHosts: []string{"api.example.test"}, Timeout: Duration(10_000_000_000)},
		Operations: map[string]Operation{
			"charge": {Effect: "write", Method: "POST", Path: "/charge"},
		},
		Workflows: map[string]workflow.Definition{
			"purchase": {Version: "1", Steps: []workflow.Step{
				{ID: "submit", Operation: "charge"},
			}, Output: map[string]any{"ok": true}},
		},
	}
	if err := cfg.Validate(); err != nil { t.Fatalf("workflow name must not impose business rules: %v", err) }
}


func TestComposedWorkflowAllowsProviderNeutralJoinStep(t *testing.T) {
	cfg := Config{
		SchemaVersion:"1",
		Provider:Provider{ID:"demo",Name:"Demo"},
		API:API{BaseURL:"https://api.example.test",AllowedHosts:[]string{"api.example.test"},Timeout:Duration(10_000_000_000)},
		Operations:map[string]Operation{
			"catalog":{Effect:"read",Method:"GET",Path:"/catalog"},
			"prices":{Effect:"read",Method:"GET",Path:"/prices"},
		},
		Workflows:map[string]workflow.Definition{"discover":{Version:"1",Steps:[]workflow.Step{
			{ID:"catalog",Operation:"catalog"},
			{ID:"prices",Operation:"prices"},
			{ID:"join",Join:&workflow.JoinPolicy{Left:"steps.catalog.items",Right:"steps.prices.items",LeftKeys:[]string{"id"},RightKeys:[]string{"catalog_id"},Type:"left",Cardinality:"many",Target:"prices"}},
		},Output:map[string]any{"products":"{{steps.join}}"}}},
	}
	if err:=cfg.Validate();err!=nil {t.Fatalf("pure join step should validate: %v",err)}
}
