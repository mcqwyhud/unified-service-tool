package providerconfig

import (
    "fmt"
    "io"
	"encoding/json"
    "os"
    "path/filepath"
    "sort"
    "strings"

    "gopkg.in/yaml.v3"
    "github.com/mcqwyhud/unified-service-tool/internal/workflow"
)

// LoadDirectory loads provider metadata and discovers one workflow YAML per
// supported operation. Missing workflow files mean the operation is unsupported.
func LoadDirectory(configDir string) ([]Config, error) {
    root := filepath.Join(configDir, "providers")
    entries, err := os.ReadDir(root)
    if err != nil { return nil, fmt.Errorf("read provider directory: %w", err) }
    credentials, err := loadCredentials(filepath.Join(configDir, "credentials.yaml"))
    if err != nil { return nil, err }
    configs := make([]Config, 0, len(entries))
    for _, entry := range entries {
        if !entry.IsDir() { continue }
        providerDir := filepath.Join(root, entry.Name())
        filename := filepath.Join(providerDir, "provider.yaml")
        if _, err := os.Stat(filename); err != nil {
            if os.IsNotExist(err) { continue }
            return nil, err
        }
        cfg, err := LoadFile(filename)
        if err != nil { return nil, fmt.Errorf("load provider %s: %w", entry.Name(), err) }
        if cfg.Provider.ID != entry.Name() && cfg.Provider.Name != entry.Name() { return nil, fmt.Errorf("provider directory %q must match provider.id %q or provider.name %q", entry.Name(), cfg.Provider.ID, cfg.Provider.Name) }
        cfg.ProviderDir = providerDir
        cfg.API.DefaultBaseURL = cfg.API.BaseURL
        if override := credentials.APIOverrides[cfg.Provider.ID]; strings.TrimSpace(override) != "" {
            cfg.API.BaseURL = override
        }
        providerCredentials := credentials.Providers[cfg.Provider.ID]
        for profileName, auth := range cfg.AuthProfiles {
            credential, ok := providerCredentials[auth.CredentialRef]
            if !ok { continue }
            switch auth.Type {
            case "bearer": auth.Token = credential.Token
            case "api_key": auth.APIKey = credential.APIKey
            case "basic": auth.Username, auth.Password = credential.Username, credential.Password
            case "alibaba_rpc": auth.AccessKeyID, auth.AccessKeySecret = credential.AccessKeyID, credential.AccessKeySecret
            case "headers": auth.Headers = credential.Headers
            case "custom", "hmac", "oauth2_client_credentials": auth.Values = credential.Values
            }
            cfg.AuthProfiles[profileName] = auth
        }
        // Ignore orphaned/legacy credential references. A stale secret entry must
        // never make the entire provider directory (and every other provider)
        // disappear from discovery. Only declared credential_ref values are loaded.
        if cfg.Operations == nil { cfg.Operations = make(map[string]Operation) }
        workflowsDir := filepath.Join(providerDir, "workflows")
        workflows, err := os.ReadDir(workflowsDir)
        if err != nil && !os.IsNotExist(err) { return nil, fmt.Errorf("read workflows for %s: %w", entry.Name(), err) }
        for _, workflow := range workflows {
            if workflow.IsDir() || !strings.HasSuffix(workflow.Name(), ".yaml") { continue }
            name := strings.TrimSuffix(workflow.Name(), ".yaml")
            if !operationPattern.MatchString(name) { return nil, fmt.Errorf("provider %s: invalid workflow filename %q", entry.Name(), workflow.Name()) }
            if _, exists := cfg.Operations[name]; exists { return nil, fmt.Errorf("provider %s: duplicate operation %q", entry.Name(), name) }
            data, err := os.ReadFile(filepath.Join(workflowsDir, workflow.Name()))
            if err != nil { return nil, err }
            decoder := yaml.NewDecoder(strings.NewReader(string(data)))
            decoder.KnownFields(true)
            var operation Operation
            if err := decoder.Decode(&operation); err != nil { return nil, fmt.Errorf("provider %s workflow %s: %w", entry.Name(), name, err) }
            cfg.Operations[name] = operation
        }
        if len(cfg.Operations) == 0 { return nil, fmt.Errorf("provider %s has no workflow files", entry.Name()) }

        cfg.Workflows = make(map[string]workflow.Definition)
        businessDir := filepath.Join(providerDir, "composed_workflows")
        businessFiles, businessErr := os.ReadDir(businessDir)
        if businessErr != nil && !os.IsNotExist(businessErr) { return nil, fmt.Errorf("read composed workflows for %s: %w", entry.Name(), businessErr) }
        for _, file := range businessFiles {
            if file.IsDir() || !strings.HasSuffix(file.Name(), ".yaml") { continue }
            name := strings.TrimSuffix(file.Name(), ".yaml")
            if !operationPattern.MatchString(name) { return nil, fmt.Errorf("provider %s: invalid composed workflow filename %q", entry.Name(), file.Name()) }
            data, readErr := os.ReadFile(filepath.Join(businessDir, file.Name()))
            if readErr != nil { return nil, readErr }
            decoder := yaml.NewDecoder(strings.NewReader(string(data)))
            decoder.KnownFields(true)
            var definition workflow.Definition
            if decodeErr := decoder.Decode(&definition); decodeErr != nil { return nil, fmt.Errorf("provider %s composed workflow %s: %w", entry.Name(), name, decodeErr) }
            var extra any
            if decodeErr := decoder.Decode(&extra); decodeErr != io.EOF { return nil, fmt.Errorf("provider %s composed workflow %s must contain one YAML document", entry.Name(), name) }
            if _, exists := cfg.Workflows[name]; exists { return nil, fmt.Errorf("provider %s: duplicate composed workflow %q", entry.Name(), name) }
            cfg.Workflows[name] = definition
        }
        for name, operation := range cfg.Operations {
            if operation.Output != nil { continue }
            if _, wrapped := cfg.Workflows[name]; wrapped { continue }
            return nil, fmt.Errorf("provider %s operation %s must declare output or be wrapped by a same-named composed workflow", entry.Name(), name)
        }
        if err := cfg.Validate(); err != nil { return nil, fmt.Errorf("validate provider %s workflows: %w", entry.Name(), err) }
        for name, operation := range cfg.Operations {
            if operation.BodyFile == "" { continue }
            bodyPath := filepath.Join(providerDir, filepath.Clean(operation.BodyFile))
            body, err := os.ReadFile(bodyPath)
            if err != nil { return nil, fmt.Errorf("provider %s workflow %s body_file: %w", entry.Name(), name, err) }
            if !json.Valid(body) { return nil, fmt.Errorf("provider %s workflow %s body_file is not valid JSON", entry.Name(), name) }
        }
        configs = append(configs, cfg)
    }
    sort.Slice(configs, func(i,j int) bool { return configs[i].Provider.ID < configs[j].Provider.ID })
    return configs, nil
}


// mergeDuplicateYAMLMappingKeys recursively merges duplicate mapping keys.
 // Mapping values are merged recursively; for duplicate scalar values the last
 // occurrence wins. This repairs credentials written by legacy incremental
 // writers while keeping normal YAML decoding strict for unknown fields.
func mergeDuplicateYAMLMappingKeys(node *yaml.Node) {
	if node == nil { return }
	for _, child := range node.Content { mergeDuplicateYAMLMappingKeys(child) }
	if node.Kind != yaml.MappingNode { return }
	keys := make(map[string]int, len(node.Content)/2)
	merged := make([]*yaml.Node, 0, len(node.Content))
	for i := 0; i+1 < len(node.Content); i += 2 {
		key, value := node.Content[i], node.Content[i+1]
		identity := key.Tag + "\x00" + key.Value
		if index, exists := keys[identity]; exists {
			mergeYAMLNodeValue(merged[index+1], value)
			continue
		}
		keys[identity] = len(merged)
		merged = append(merged, key, value)
	}
	node.Content = merged
}

func mergeYAMLNodeValue(target, incoming *yaml.Node) {
	if target != nil && incoming != nil && target.Kind == yaml.MappingNode && incoming.Kind == yaml.MappingNode {
		for i := 0; i+1 < len(incoming.Content); i += 2 {
			key, value := incoming.Content[i], incoming.Content[i+1]
			found := false
			for j := 0; j+1 < len(target.Content); j += 2 {
				if target.Content[j].Tag == key.Tag && target.Content[j].Value == key.Value {
					mergeYAMLNodeValue(target.Content[j+1], value)
					found = true
					break
				}
			}
			if !found { target.Content = append(target.Content, key, value) }
		}
		return
	}
	if target != nil && incoming != nil { *target = *incoming }
}

func loadCredentials(filename string) (CredentialsFile, error) {
	file, err := os.Open(filename)
	if err != nil {
		if os.IsNotExist(err) {
			return CredentialsFile{
				SchemaVersion: "1",
				Providers:     map[string]map[string]Credential{},
				APIOverrides: map[string]string{},
			}, nil
		}
		return CredentialsFile{}, fmt.Errorf("open credentials file: %w", err)
	}
	defer file.Close()

	data, err := io.ReadAll(io.LimitReader(file, MaxConfigBytes+1))
	if err != nil {
		return CredentialsFile{}, fmt.Errorf("read credentials file: %w", err)
	}
	if len(data) > MaxConfigBytes {
		return CredentialsFile{}, fmt.Errorf("credentials file exceeds 1 MiB")
	}

	// Decode into a zero-value struct. This ensures the complete persisted
	// providers map is reconstructed from disk before SaveCredentials changes
	// one provider/profile; defaults are applied only after decoding.
	// Older releases could append repeated provider/profile mapping keys
	// during incremental saves. Normalize duplicate YAML mappings recursively
	// before decoding so split header fields are merged instead of losing one
	// value or making every provider unavailable.
	var document yaml.Node
	nodeDecoder := yaml.NewDecoder(strings.NewReader(string(data)))
	if err := nodeDecoder.Decode(&document); err != nil {
		return CredentialsFile{}, fmt.Errorf("decode credentials file: %w", err)
	}
	var trailing yaml.Node
	if err := nodeDecoder.Decode(&trailing); err != io.EOF {
		return CredentialsFile{}, fmt.Errorf("credentials file must contain exactly one YAML document")
	}
	mergeDuplicateYAMLMappingKeys(&document)
	normalized, err := yaml.Marshal(&document)
	if err != nil {
		return CredentialsFile{}, fmt.Errorf("normalize credentials file: %w", err)
	}
	var result CredentialsFile
	decoder := yaml.NewDecoder(strings.NewReader(string(normalized)))
	decoder.KnownFields(true)
	if err := decoder.Decode(&result); err != nil {
		return CredentialsFile{}, fmt.Errorf("decode credentials file: %w", err)
	}
	var extra any
	if err := decoder.Decode(&extra); err != io.EOF {
		return CredentialsFile{}, fmt.Errorf("credentials file must contain exactly one YAML document")
	}
	if result.SchemaVersion != "1" {
		return CredentialsFile{}, fmt.Errorf("unsupported credentials schema_version %q", result.SchemaVersion)
	}
	if result.Providers == nil {
		result.Providers = map[string]map[string]Credential{}
	}
	if result.APIOverrides == nil {
		result.APIOverrides = map[string]string{}
	}
	return result, nil
}
