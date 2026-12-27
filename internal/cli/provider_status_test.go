package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/mcqwyhud/unified-service-tool/internal/providerconfig"
)

func TestProviderCredentialStatusIsScopedToProviderID(t *testing.T) {
	root := t.TempDir()
	for directory, id := range map[string]string{
		"OnesProxy静态住宅": "onesproxy-static",
		"OnesProxy动态住宅": "onesproxy-dynamic",
	} {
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

	assertStatus := func(want map[string]string) {
		t.Helper()
		configs, err := providerconfig.LoadDirectory(root)
		if err != nil {
			t.Fatalf("load provider directory: %v", err)
		}
		summary := configsSummary(configs)
		got := make(map[string]string, len(summary))
		for _, item := range summary {
			got[item.ID] = item.ConfigStatus
		}
		for id, status := range want {
			if got[id] != status {
				t.Errorf("%s config_status = %q, want %q (all=%v)", id, got[id], status, got)
			}
		}
	}

	save := func(providerID, userID, token string) {
		t.Helper()
		_, err := providerconfig.SaveCredentials(root, providerID, "main", map[string]any{
			"headers": map[string]any{"Userid": userID, "Token": token},
		})
		if err != nil {
			t.Fatalf("save %s credentials: %v", providerID, err)
		}
	}

	assertStatus(map[string]string{
		"onesproxy-static": "not_configured",
		"onesproxy-dynamic": "not_configured",
	})
	save("onesproxy-static", "static-user", "static-token")
	assertStatus(map[string]string{
		"onesproxy-static": "configured",
		"onesproxy-dynamic": "not_configured",
	})
	save("onesproxy-dynamic", "dynamic-user", "dynamic-token")
	assertStatus(map[string]string{
		"onesproxy-static": "configured",
		"onesproxy-dynamic": "configured",
	})
}
