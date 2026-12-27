package providerhttp

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const discoverCacheSchemaVersion = 1

type discoverCacheEnvelope struct {
	SchemaVersion int             `json:"schema_version"`
	ProviderID    string          `json:"provider_id"`
	Operation     string          `json:"operation"`
	CacheKey      string          `json:"cache_key"`
	Input         json.RawMessage `json:"input"`
	DiscoveredAt  time.Time       `json:"discovered_at"`
	Data          json.RawMessage `json:"data"`
}

func cacheKey(operation string, input any) (string, error) {
	encoded, err := json.Marshal(input)
	if err != nil { return "", err }
	hashInput, err := json.Marshal(struct { Operation string `json:"operation"`; Input json.RawMessage `json:"input"` }{Operation:operation, Input:encoded})
	if err != nil { return "", err }
	sum := sha256.Sum256(hashInput)
	return hex.EncodeToString(sum[:]), nil
}

func (p *Provider) cacheFile(key string) string {
	provider := strings.Map(func(r rune) rune {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' { return r }
		return '-'
	}, p.ID())
	return filepath.Join(p.cacheDir, "providers", provider, key+".json")
}

func (p *Provider) readCache(key, operation string, target any) (bool, error) {
	if strings.TrimSpace(p.cacheDir) == "" { return false, nil }
	data, err := os.ReadFile(p.cacheFile(key))
	if errors.Is(err, os.ErrNotExist) { return false, nil }
	if err != nil { return false, err }
	var envelope discoverCacheEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil { return false, nil }
	if envelope.SchemaVersion != discoverCacheSchemaVersion || envelope.ProviderID != p.ID() || envelope.Operation != operation || envelope.CacheKey != key || len(envelope.Data) == 0 || !json.Valid(envelope.Data) { return false, nil }
	if err := json.Unmarshal(envelope.Data, target); err != nil { return false, nil }
	return true, nil
}

func (p *Provider) writeCache(key, operation string, input, value any) error {
	if strings.TrimSpace(p.cacheDir) == "" { return nil }
	data, err := json.Marshal(value)
	if err != nil { return err }
	inputData, err := json.Marshal(input)
	if err != nil { return err }
	envelope := discoverCacheEnvelope{SchemaVersion:discoverCacheSchemaVersion, ProviderID:p.ID(), Operation:operation, CacheKey:key, Input:inputData, DiscoveredAt:time.Now().UTC(), Data:data}
	encoded, err := json.MarshalIndent(envelope, "", "  ")
	if err != nil { return err }
	path := p.cacheFile(key)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil { return err }
	tmp, err := os.CreateTemp(dir, ".discover-*.tmp")
	if err != nil { return err }
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0600); err != nil { tmp.Close(); return err }
	if _, err := tmp.Write(encoded); err != nil { tmp.Close(); return err }
	if err := tmp.Sync(); err != nil { tmp.Close(); return err }
	if err := tmp.Close(); err != nil { return err }
	return os.Rename(tmpName, path)
}
