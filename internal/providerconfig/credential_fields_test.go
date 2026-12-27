package providerconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const credentialFieldsProviderYAML = `schema_version: "1"
provider:
  id: onesproxy-static
  name: OnesProxy Static
api:
  base_url: https://thirdapi.onesproxy.com
  allowed_hosts: [thirdapi.onesproxy.com]
  timeout: 30s
auth_profiles:
  main:
    type: headers
    credential_ref: main
    fields:
      - name: Userid
        label: 用户 ID
        type: string
        required: true
      - name: Token
        label: API Token
        type: secret
        required: true
operations: {}
`

func TestProviderDefinedCredentialFields(t *testing.T) {
	cfg, err := Load(strings.NewReader(credentialFieldsProviderYAML))
	if err != nil { t.Fatal(err) }
	fields := cfg.AuthProfiles["main"].Fields
	if len(fields) != 2 || fields[0].Name != "Userid" || fields[1].Type != "secret" {
		t.Fatalf("unexpected fields: %#v", fields)
	}

	root := t.TempDir()
	dir := filepath.Join(root, "providers", "onesproxy-static")
	if err := os.MkdirAll(dir, 0700); err != nil { t.Fatal(err) }
	if err := os.WriteFile(filepath.Join(dir, "provider.yaml"), []byte(credentialFieldsProviderYAML), 0600); err != nil { t.Fatal(err) }

	if _, err := SaveCredentials(root, "onesproxy-static", "main", map[string]any{
		"headers": map[string]any{"Userid": "user-1", "Token": "token-1"},
	}); err != nil { t.Fatal(err) }
	if _, err := SaveCredentials(root, "onesproxy-static", "main", map[string]any{
		"headers": map[string]any{"Userid": "user-2", "Unknown": "value"},
	}); err == nil { t.Fatal("expected undefined header to be rejected") }
	missingRoot := t.TempDir()
	missingDir := filepath.Join(missingRoot, "providers", "onesproxy-static")
	if err := os.MkdirAll(filepath.Join(missingDir, "workflows"), 0700); err != nil { t.Fatal(err) }
	if err := os.WriteFile(filepath.Join(missingDir, "provider.yaml"), []byte(credentialFieldsProviderYAML), 0600); err != nil { t.Fatal(err) }
	if err := os.WriteFile(filepath.Join(missingDir, "workflows", "discover.yaml"), []byte("effect: read\nmethod: GET\npath: /discover\n"), 0600); err != nil { t.Fatal(err) }
	if _, err := SaveCredentials(missingRoot, "onesproxy-static", "main", map[string]any{
		"headers": map[string]any{"Userid": "user-2"},
	}); err != nil { t.Fatalf("partial required headers should be saved incrementally: %v", err) }
	configs, err := LoadDirectory(missingRoot)
	if err != nil { t.Fatalf("load partial provider config: %v", err) }
	if got := configs[0].AuthProfiles["main"].Headers["Userid"]; got != "user-2" {
		t.Fatalf("partial Userid was not loaded: %q", got)
	}
	if got := configs[0].AuthProfiles["main"].Headers["Token"]; got != "" {
		t.Fatalf("missing Token should remain unconfigured, got %q", got)
	}
}


func TestCustomAuthCredentialsAreSavedByDeclaredFieldName(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "providers", "custom-auth")
	if err := os.MkdirAll(dir, 0700); err != nil { t.Fatal(err) }
	config := `schema_version: "1"
provider:
  id: custom-auth
  name: Custom Auth
api:
  base_url: https://api.example.test
  allowed_hosts: [api.example.test]
  timeout: 15s
auth_profiles:
  main:
    type: custom
    credential_ref: account
    fields:
      - name: api_key
        label: API Key
        type: secret
        required: true
      - name: tenant
        label: Tenant
        type: string
        required: true
    parameters:
      - field: api_key
        location: header
        name: X-API-Key
      - field: tenant
        location: query
        name: tenant_id
operations: {}
`
	if err := os.WriteFile(filepath.Join(dir, "provider.yaml"), []byte(config), 0600); err != nil { t.Fatal(err) }
	if _, err := SaveCredentials(root, "custom-auth", "main", map[string]any{"api_key":"secret-1"}); err != nil { t.Fatal(err) }
	if _, err := SaveCredentials(root, "custom-auth", "main", map[string]any{"tenant":"tenant-1"}); err != nil { t.Fatal(err) }
	credentials, err := loadCredentials(filepath.Join(root, "credentials.yaml"))
	if err != nil { t.Fatal(err) }
	values := credentials.Providers["custom-auth"]["account"].Values
	if values["api_key"] != "secret-1" || values["tenant"] != "tenant-1" {
		t.Fatalf("custom credential values were not incrementally merged: %#v", values)
	}
}
