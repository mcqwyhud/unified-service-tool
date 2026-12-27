package providerconfig

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"sync"
	"testing"
)

func TestSaveCredentialsBearerDoesNotReturnSecret(t *testing.T) {
	root := t.TempDir()
	providerDir := filepath.Join(root, "providers", "vultr")
	if err := os.MkdirAll(providerDir, 0700); err != nil { t.Fatal(err) }
	provider := []byte("schema_version: \"1\"\nprovider:\n  id: vultr\n  name: Vultr\napi:\n  base_url: https://api.vultr.com/v2\n  allowed_hosts: [api.vultr.com]\n  timeout: 30s\nauth_profiles:\n  main:\n    type: bearer\n    credential_ref: main\n")
	if err := os.WriteFile(filepath.Join(providerDir, "provider.yaml"), provider, 0600); err != nil { t.Fatal(err) }
	fields, err := SaveCredentials(root, "vultr", "main", map[string]any{"token":"test-secret-value"})
	if err != nil { t.Fatal(err) }
	if !reflect.DeepEqual(fields, []string{"token"}) { t.Fatalf("unexpected saved fields: %#v", fields) }
	if string(fields[0]) == "test-secret-value" { t.Fatal("secret was returned") }
	info, err := os.Stat(filepath.Join(root, "credentials.yaml"))
	if err != nil { t.Fatal(err) }
	if runtime.GOOS != "windows" && info.Mode().Perm() != 0600 { t.Fatalf("credentials mode is %o, want 600", info.Mode().Perm()) }
	loaded, err := loadCredentials(filepath.Join(root, "credentials.yaml"))
	if err != nil { t.Fatal(err) }
	if loaded.Providers["vultr"]["main"].Token != "test-secret-value" { t.Fatal("credential was not persisted") }
}

func TestSaveCredentialsRejectsWrongFieldsAndPreservesExisting(t *testing.T) {
	root := t.TempDir()
	providerDir := filepath.Join(root, "providers", "vultr")
	if err := os.MkdirAll(providerDir, 0700); err != nil { t.Fatal(err) }
	provider := []byte("schema_version: \"1\"\nprovider:\n  id: vultr\n  name: Vultr\napi:\n  base_url: https://api.vultr.com/v2\n  allowed_hosts: [api.vultr.com]\n  timeout: 30s\nauth_profiles:\n  main:\n    type: bearer\n    credential_ref: main\n")
	if err := os.WriteFile(filepath.Join(providerDir, "provider.yaml"), provider, 0600); err != nil { t.Fatal(err) }
	if _, err := SaveCredentials(root, "vultr", "main", map[string]any{"password":"wrong"}); err == nil { t.Fatal("expected unsupported field to be rejected") }
	if _, err := os.Stat(filepath.Join(root, "credentials.yaml")); !os.IsNotExist(err) { t.Fatal("invalid input must not create credentials file") }
}

func TestSaveCredentialsAcceptsOnlyAllowlistedAPIEndpoint(t *testing.T) {
	root := t.TempDir()
	providerDir := filepath.Join(root, "providers", "vultr")
	if err := os.MkdirAll(providerDir, 0700); err != nil { t.Fatal(err) }
	provider := []byte("schema_version: \"1\"\nprovider:\n  id: vultr\n  name: Vultr\napi:\n  base_url: https://api.vultr.com/v2\n  allowed_hosts: [api.vultr.com]\n  timeout: 30s\nauth_profiles:\n  main:\n    type: bearer\n    credential_ref: main\n")
	if err := os.WriteFile(filepath.Join(providerDir, "provider.yaml"), provider, 0600); err != nil { t.Fatal(err) }
	if _, err := SaveCredentials(root, "vultr", "main", map[string]any{"api_base_url":"https://api.vultr.com/custom"}); err != nil { t.Fatal(err) }
	loaded, err := loadCredentials(filepath.Join(root, "credentials.yaml"))
	if err != nil { t.Fatal(err) }
	if loaded.APIOverrides["vultr"] != "https://api.vultr.com/custom" { t.Fatal("API endpoint override was not persisted") }
	if _, err := SaveCredentials(root, "vultr", "main", map[string]any{"api_base_url":"https://attacker.invalid/api"}); err == nil {
		t.Fatal("unapproved API endpoint host must be rejected")
	}
}


// Saving one provider must preserve credentials belonging to every other provider.
// This also exercises providers whose directory name is their display name, not ID.
func TestSaveCredentialsPreservesOtherProvidersAndResolvesDisplayNameDirectory(t *testing.T) {
	root := t.TempDir()
	providerDir := filepath.Join(root, "providers", "OnesProxy静态住宅")
	if err := os.MkdirAll(providerDir, 0700); err != nil {
		t.Fatal(err)
	}
	provider := []byte("schema_version: \"1\"\nprovider:\n  id: onesproxy-static\n  name: OnesProxy静态住宅\napi:\n  base_url: https://api.example.com\n  allowed_hosts: [api.example.com]\n  timeout: 30s\nauth_profiles:\n  main:\n    type: bearer\n    credential_ref: main\n")
	if err := os.WriteFile(filepath.Join(providerDir, "provider.yaml"), provider, 0600); err != nil {
		t.Fatal(err)
	}

	existing := []byte("schema_version: \"1\"\nproviders:\n  vultr:\n    main:\n      token: keep-vultr-token\n  another-provider:\n    production:\n      api_key: keep-api-key\n")
	if err := os.WriteFile(filepath.Join(root, "credentials.yaml"), existing, 0600); err != nil {
		t.Fatal(err)
	}

	if _, err := SaveCredentials(root, "onesproxy-static", "main", map[string]any{"token": "new-onesproxy-token"}); err != nil {
		t.Fatalf("save credentials: %v", err)
	}
	loaded, err := loadCredentials(filepath.Join(root, "credentials.yaml"))
	if err != nil {
		t.Fatalf("reload credentials: %v", err)
	}
	if got := loaded.Providers["vultr"]["main"].Token; got != "keep-vultr-token" {
		t.Fatalf("existing Vultr credential was lost: %q", got)
	}
	if got := loaded.Providers["another-provider"]["production"].APIKey; got != "keep-api-key" {
		t.Fatalf("existing API key was lost: %q", got)
	}
	if got := loaded.Providers["onesproxy-static"]["main"].Token; got != "new-onesproxy-token" {
		t.Fatalf("new provider credential was not saved: %q", got)
	}
}


func TestSaveCredentialsAllowsIncrementalHeadersAndKeepsOtherProviders(t *testing.T) {
	root := t.TempDir()
	providers := map[string]string{
		"OnesProxy静态住宅": `schema_version: "1"
provider: {id: onesproxy-static, name: OnesProxy静态住宅}
api:
  base_url: https://thirdapi.onesproxy.com
  allowed_hosts: [thirdapi.onesproxy.com]
  timeout: 30s
auth_profiles:
  main:
    type: headers
    credential_ref: main
    fields:
      - {name: Userid, label: 用户 ID, type: string, required: true}
      - {name: Token, label: API Token, type: secret, required: true}
`,
		"vultr": `schema_version: "1"
provider: {id: vultr, name: Vultr}
api:
  base_url: https://api.vultr.com
  allowed_hosts: [api.vultr.com]
  timeout: 30s
auth_profiles:
  main: {type: bearer, credential_ref: main}
`,
		"unconfigured-provider": `schema_version: "1"
provider: {id: unconfigured-provider, name: Unconfigured Provider}
api:
  base_url: https://api.unconfigured.invalid
  allowed_hosts: [api.unconfigured.invalid]
  timeout: 30s
auth_profiles:
  main: {type: bearer, credential_ref: main}
`,
		"basic-provider": `schema_version: "1"
provider: {id: basic-provider, name: Basic Provider}
api:
  base_url: https://api.basic.invalid
  allowed_hosts: [api.basic.invalid]
  timeout: 30s
auth_profiles:
  main: {type: basic, credential_ref: main}
`,
	}
	for directory, config := range providers {
		dir := filepath.Join(root, "providers", directory)
		workflows := filepath.Join(dir, "workflows")
		if err := os.MkdirAll(workflows, 0700); err != nil { t.Fatal(err) }
		if err := os.WriteFile(filepath.Join(dir, "provider.yaml"), []byte(config), 0600); err != nil { t.Fatal(err) }
		if err := os.WriteFile(filepath.Join(workflows, "discover.yaml"), []byte("effect: read\nmethod: GET\npath: /discover\n"), 0600); err != nil { t.Fatal(err) }
	}
	existing := `schema_version: "1"
providers:
  vultr:
    main:
      token: keep-vultr-token
    stale-profile:
      token: legacy-orphan-token
`
	if err := os.WriteFile(filepath.Join(root, "credentials.yaml"), []byte(existing), 0600); err != nil { t.Fatal(err) }

	var saves sync.WaitGroup
	saveErrors := make(chan error, 2)
	for _, header := range []map[string]any{
		{"Userid": "new-user-id"},
		{"Token": "new-api-token"},
	} {
		saves.Add(1)
		go func(values map[string]any) {
			defer saves.Done()
			_, saveErr := SaveCredentials(root, "onesproxy-static", "main", map[string]any{"headers": values})
			if saveErr != nil { saveErrors <- saveErr }
		}(header)
	}
	saves.Wait()
	close(saveErrors)
	for saveErr := range saveErrors { t.Fatalf("concurrent header save failed: %v", saveErr) }
	loaded, err := loadCredentials(filepath.Join(root, "credentials.yaml"))
	if err != nil { t.Fatal(err) }
	if got := loaded.Providers["onesproxy-static"]["main"].Headers["Userid"]; got != "new-user-id" {
		t.Fatalf("Userid was not saved: %q", got)
	}
	if got := loaded.Providers["vultr"]["main"].Token; got != "keep-vultr-token" {
		t.Fatalf("another provider's credential was lost: %q", got)
	}
	if _, err := SaveCredentials(root, "basic-provider", "main", map[string]any{"username": "first"}); err != nil {
		t.Fatalf("saving only the Basic username should be allowed: %v", err)
	}
	if _, err := SaveCredentials(root, "basic-provider", "main", map[string]any{"password": "second"}); err != nil {
		t.Fatalf("saving the Basic password separately should be allowed: %v", err)
	}
	loaded, err = loadCredentials(filepath.Join(root, "credentials.yaml"))
	if err != nil { t.Fatal(err) }
	if got := loaded.Providers["basic-provider"]["main"]; got.Username != "first" || got.Password != "second" {
		t.Fatalf("incremental Basic credentials were not merged: %#v", got)
	}


	loaded, err = loadCredentials(filepath.Join(root, "credentials.yaml"))
	if err != nil { t.Fatal(err) }
	headers := loaded.Providers["onesproxy-static"]["main"].Headers
	if headers["Userid"] != "new-user-id" || headers["Token"] != "new-api-token" {
		t.Fatalf("incremental headers were not merged: %#v", headers)
	}

	configs, err := LoadDirectory(root)
	if err != nil { t.Fatalf("load provider directory: %v", err) }
	if len(configs) != 4 {
		t.Fatalf("unconfigured/partially configured providers disappeared: got %d providers", len(configs))
	}
}


func TestLoadCredentialsMergesLegacyDuplicateYAMLKeys(t *testing.T) {
	root := t.TempDir()
	content := `schema_version: "1"
providers:
  onesproxy-static:
    main:
      headers:
        Token: keep-token
  onesproxy-static:
    main:
      headers:
        Userid: keep-userid
  vultr:
    main:
      token: keep-vultr
`
	filename := filepath.Join(root, "credentials.yaml")
	if err := os.WriteFile(filename, []byte(content), 0600); err != nil { t.Fatal(err) }
	loaded, err := loadCredentials(filename)
	if err != nil { t.Fatalf("load duplicate legacy YAML: %v", err) }
	headers := loaded.Providers["onesproxy-static"]["main"].Headers
	if headers["Token"] != "keep-token" || headers["Userid"] != "keep-userid" {
		t.Fatalf("duplicate mappings were not recursively merged: %#v", headers)
	}
	if got := loaded.Providers["vultr"]["main"].Token; got != "keep-vultr" {
		t.Fatalf("unrelated provider credential was lost: %q", got)
	}
}

func TestSaveCredentialsUsesDeclaredCredentialRefInsteadOfProfileName(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "providers", "example")
	workflows := filepath.Join(dir, "workflows")
	if err := os.MkdirAll(workflows, 0700); err != nil { t.Fatal(err) }
	provider := `schema_version: "1"
provider: {id: example, name: Example}
api:
  base_url: https://api.example.invalid
  allowed_hosts: [api.example.invalid]
  timeout: 30s
auth_profiles:
  production:
    type: bearer
    credential_ref: shared-secret
`
	if err := os.WriteFile(filepath.Join(dir, "provider.yaml"), []byte(provider), 0600); err != nil { t.Fatal(err) }
	if err := os.WriteFile(filepath.Join(workflows, "discover.yaml"), []byte("effect: read\nmethod: GET\npath: /discover\nauth_profile: production\n"), 0600); err != nil { t.Fatal(err) }
	legacy := `schema_version: "1"
providers:
  example:
    production:
      token: legacy-token
`
	if err := os.WriteFile(filepath.Join(root, "credentials.yaml"), []byte(legacy), 0600); err != nil { t.Fatal(err) }
	if _, err := SaveCredentials(root, "example", "production", map[string]any{"token": "legacy-token"}); err != nil {
		t.Fatalf("migrate legacy profile-keyed credentials: %v", err)
	}
	migrated, err := loadCredentials(filepath.Join(root, "credentials.yaml"))
	if err != nil { t.Fatal(err) }
	if got := migrated.Providers["example"]["shared-secret"].Token; got != "legacy-token" {
		t.Fatalf("legacy credential was not migrated: %q", got)
	}
	if _, exists := migrated.Providers["example"]["production"]; exists {
		t.Fatal("legacy profile-name key was not removed")
	}

	if _, err := SaveCredentials(root, "example", "production", map[string]any{"token": "test-token"}); err != nil {
		t.Fatalf("save credentials: %v", err)
	}
	loaded, err := loadCredentials(filepath.Join(root, "credentials.yaml"))
	if err != nil { t.Fatal(err) }
	if got := loaded.Providers["example"]["shared-secret"].Token; got != "test-token" {
		t.Fatalf("credential was not stored under credential_ref: %q", got)
	}
	if _, exists := loaded.Providers["example"]["production"]; exists {
		t.Fatal("credential was incorrectly stored under auth profile name")
	}
	configs, err := LoadDirectory(root)
	if err != nil { t.Fatalf("load provider directory: %v", err) }
	if got := configs[0].AuthProfiles["production"].Token; got != "test-token" {
		t.Fatalf("credential_ref was not resolved when loading provider: %q", got)
	}
}
