package providerconfig

import (
	"os"
	"path/filepath"
	"reflect"
	"runtime"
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
