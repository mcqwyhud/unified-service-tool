package providerconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOnesProxyStaticDiscoverUsesWorkflowContextForRequestFields(t *testing.T) {
	configRoot := filepath.Join("..", "..", "config")
	configs, err := LoadDirectory(configRoot)
	if err != nil {
		t.Fatalf("load repository provider configs: %v", err)
	}
	var static Config
	for _, cfg := range configs {
		if cfg.Provider.ID == "onesproxy-static" {
			static = cfg
			break
		}
	}
	if static.Provider.ID == "" {
		t.Fatal("onesproxy-static provider was not loaded")
	}
	discover := static.Operations["discover"]
	for _, target := range []string{"attributes.proxy_format.value", "attributes.term_days.value"} {
		if source, exists := discover.ResponseItemMapping[target]; exists {
			t.Errorf("%s must not be read from the API response (found mapping to %q); it is supplied by the composed workflow input", target, source)
		}
	}
	composedPath := filepath.Join(configRoot, "providers", "OnesProxy静态住宅", "composed_workflows", "discover.yaml")
	composed, err := os.ReadFile(composedPath)
	if err != nil {
		t.Fatalf("read composed discover workflow: %v", err)
	}
	for _, expected := range []string{
		"attributes.proxy_format.value: item.proxy_format",
		"attributes.term_days.value: item.days",
	} {
		if !strings.Contains(string(composed), expected) {
			t.Errorf("composed discover workflow must enrich collected offers with %q", expected)
		}
	}
}

func TestOnesProxyCredentialsAreIsolatedByProviderID(t *testing.T) {
	root := t.TempDir()
	providers := map[string]string{
		"OnesProxy静态住宅": "onesproxy-static",
		"OnesProxy动态住宅": "onesproxy-dynamic",
	}
	for directory, id := range providers {
		providerDir := filepath.Join(root, "providers", directory)
		workflowsDir := filepath.Join(providerDir, "workflows")
		if err := os.MkdirAll(workflowsDir, 0700); err != nil {
			t.Fatal(err)
		}
		provider := "schema_version: \"1\"\nprovider:\n  id: " + id + "\n  name: " + directory + "\napi:\n  base_url: https://thirdapi.onesproxy.com\n  allowed_hosts: [thirdapi.onesproxy.com]\n  timeout: 30s\nauth_profiles:\n  main:\n    type: headers\n    credential_ref: main\n    fields:\n      - {name: Userid, label: User ID, type: string, required: true}\n      - {name: Token, label: API Token, type: secret, required: true}\n"
		if err := os.WriteFile(filepath.Join(providerDir, "provider.yaml"), []byte(provider), 0600); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(workflowsDir, "discover.yaml"), []byte("effect: read\nmethod: GET\npath: /discover\nauth_profile: main\n"), 0600); err != nil {
			t.Fatal(err)
		}
	}

	save := func(providerID, userID, token string) {
		t.Helper()
		_, err := SaveCredentials(root, providerID, "main", map[string]any{
			"headers": map[string]any{"Userid": userID, "Token": token},
		})
		if err != nil {
			t.Fatalf("save %s credentials: %v", providerID, err)
		}
	}
	loadByID := func() map[string]Config {
		t.Helper()
		configs, err := LoadDirectory(root)
		if err != nil {
			t.Fatalf("load provider directory: %v", err)
		}
		result := make(map[string]Config, len(configs))
		for _, cfg := range configs {
			result[cfg.Provider.ID] = cfg
		}
		return result
	}

	save("onesproxy-static", "static-user", "static-token")
	configs := loadByID()
	if got := configs["onesproxy-static"].AuthProfiles["main"].Headers["Token"]; got != "static-token" {
		t.Fatalf("static credentials were not loaded: %q", got)
	}
	if got := configs["onesproxy-dynamic"].AuthProfiles["main"].Headers["Token"]; got != "" {
		t.Fatalf("static credentials leaked into dynamic provider: %q", got)
	}

	save("onesproxy-dynamic", "dynamic-user", "dynamic-token")
	configs = loadByID()
	if got := configs["onesproxy-static"].AuthProfiles["main"].Headers["Token"]; got != "static-token" {
		t.Fatalf("dynamic save changed static credentials: %q", got)
	}
	if got := configs["onesproxy-dynamic"].AuthProfiles["main"].Headers["Token"]; got != "dynamic-token" {
		t.Fatalf("dynamic credentials were not loaded: %q", got)
	}
}
