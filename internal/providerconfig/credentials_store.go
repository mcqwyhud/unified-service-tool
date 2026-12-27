package providerconfig

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// CredentialRequirements returns the authentication type and the exact input
// fields required by a provider profile. It never reads or returns credential values.
func CredentialRequirements(configDir, providerID, profileName string) (string, []string, error) {
	if !idPattern.MatchString(providerID) || !idPattern.MatchString(profileName) {
		return "", nil, errors.New("invalid provider or auth profile identifier")
	}
	cfg, err := loadProviderConfig(configDir, providerID)
	if err != nil {
		return "", nil, errors.New("provider configuration could not be loaded")
	}
	if cfg.Provider.ID != providerID {
		return "", nil, errors.New("provider identifier does not match provider configuration")
	}
	auth, ok := cfg.AuthProfiles[profileName]
	if !ok {
		return "", nil, errors.New("auth profile does not exist for this provider")
	}
	var fields []string
	switch auth.Type {
	case "bearer":
		fields = []string{"token"}
	case "api_key":
		fields = []string{"api_key"}
	case "basic":
		fields = []string{"username", "password"}
	case "alibaba_rpc":
		fields = []string{"access_key_id", "access_key_secret"}
	case "headers":
		fields = []string{"headers"}
	case "custom", "hmac", "oauth2_client_credentials":
		for _, field := range auth.Fields { fields = append(fields, field.Name) }
	default:
		return "", nil, errors.New("unsupported provider authentication type")
	}
	return auth.Type, fields, nil
}

// SaveCredentials merges the supplied values into the selected profile and
// atomically writes credentials.yaml. Secret values are never returned.
func mergeCredential(primary, fallback Credential) Credential {
	if primary.Token == "" { primary.Token = fallback.Token }
	if primary.APIKey == "" { primary.APIKey = fallback.APIKey }
	if primary.Username == "" { primary.Username = fallback.Username }
	if primary.Password == "" { primary.Password = fallback.Password }
	if primary.AccessKeyID == "" { primary.AccessKeyID = fallback.AccessKeyID }
	if primary.AccessKeySecret == "" { primary.AccessKeySecret = fallback.AccessKeySecret }
	if primary.Headers == nil && fallback.Headers != nil { primary.Headers = map[string]string{} }
	for key, value := range fallback.Headers {
		if strings.TrimSpace(primary.Headers[key]) == "" { primary.Headers[key] = value }
	}
	if primary.Values == nil && fallback.Values != nil { primary.Values = map[string]string{} }
	for key, value := range fallback.Values { if strings.TrimSpace(primary.Values[key]) == "" { primary.Values[key] = value } }
	return primary
}

func SaveCredentials(configDir, providerID, profileName string, values map[string]any) ([]string, error) {
	authType, required, err := CredentialRequirements(configDir, providerID, profileName)
	if err != nil {
		return nil, err
	}
	providerConfig, err := loadProviderConfig(configDir, providerID)
	if err != nil || providerConfig.Provider.ID != providerID {
		return nil, errors.New("provider configuration could not be loaded")
	}
	authProfile, ok := providerConfig.AuthProfiles[profileName]
	if !ok || strings.TrimSpace(authProfile.CredentialRef) == "" {
		return nil, errors.New("auth profile credential reference is invalid")
	}
	credentialRef := authProfile.CredentialRef
	allowed := make(map[string]bool, len(required)+1)
	for _, key := range required {
		allowed[key] = true
	}
	allowed["api_base_url"] = true
	for key := range values {
		if !allowed[key] {
			return nil, fmt.Errorf("unexpected credential field %q for %s authentication", key, authType)
		}
	}
	credentialPath := filepath.Join(configDir, "credentials.yaml")
	if info, statErr := os.Lstat(credentialPath); statErr == nil && info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("credentials file must not be a symbolic link")
	} else if statErr != nil && !os.IsNotExist(statErr) {
		return nil, errors.New("credentials file cannot be accessed")
	}
	// UST CLI calls run in separate processes. Atomic rename protects readers
	// from partial files but does not serialize read-modify-write operations.
	// Hold a cross-process lock from the read through the final replacement.
	unlock, lockErr := acquireCredentialsLock(credentialPath)
	if lockErr != nil { return nil, lockErr }
	defer unlock()
	if info, statErr := os.Lstat(credentialPath); statErr == nil && info.Mode()&os.ModeSymlink != 0 {
		return nil, errors.New("credentials file must not be a symbolic link")
	} else if statErr != nil && !os.IsNotExist(statErr) {
		return nil, errors.New("credentials file cannot be accessed")
	}
	credentials, err := loadCredentials(credentialPath)
	if err != nil {
		return nil, errors.New("existing credentials file is invalid; no changes were made")
	}
	if len(values) == 0 {
		return nil, errors.New("at least one credential or api_base_url value is required")
	}
	if rawURL, ok := values["api_base_url"]; ok {
		endpoint, valueErr := credentialString(rawURL, "api_base_url")
		if valueErr != nil { return nil, valueErr }
		providerConfig, loadErr := loadProviderConfig(configDir, providerID)
		if loadErr != nil || providerConfig.Provider.ID != providerID {
			return nil, errors.New("provider API configuration could not be loaded")
		}
		parsed, parseErr := url.Parse(endpoint)
		if parseErr != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
			return nil, errors.New("api_base_url must be an absolute URL without credentials, query, or fragment")
		}
		if parsed.Scheme != "https" && !(parsed.Scheme == "http" && isLoopbackHost(parsed.Hostname())) {
			return nil, errors.New("api_base_url must use HTTPS (HTTP is allowed only for loopback testing)")
		}
		allowedHost := false
		for _, host := range providerConfig.API.AllowedHosts {
			if strings.EqualFold(strings.TrimSpace(host), parsed.Hostname()) { allowedHost = true; break }
		}
		if !allowedHost { return nil, errors.New("api_base_url host is not in the provider's allowed_hosts list") }
		if credentials.APIOverrides == nil { credentials.APIOverrides = map[string]string{} }
		credentials.APIOverrides[providerID] = endpoint
	}
	hasAuthInput := false
	for key := range values { if key != "api_base_url" { hasAuthInput = true } }
	if hasAuthInput && credentials.Providers[providerID] == nil {
		credentials.Providers[providerID] = map[string]Credential{}
	}
	// Migrate credentials written by older versions under the auth profile name
	// when that name is not itself referenced by another profile.
	legacyRefUsed := false
	for otherName, otherProfile := range providerConfig.AuthProfiles {
		if otherName != profileName && otherProfile.CredentialRef == profileName {
			legacyRefUsed = true
			break
		}
	}
	if credentialRef != profileName && !legacyRefUsed && credentials.Providers[providerID] != nil {
		if legacy, exists := credentials.Providers[providerID][profileName]; exists {
			current := credentials.Providers[providerID][credentialRef]
			credentials.Providers[providerID][credentialRef] = mergeCredential(current, legacy)
			delete(credentials.Providers[providerID], profileName)
		}
	}
	current := credentials.Providers[providerID][credentialRef]
	switch authType {
	case "bearer":
		value, ok := values["token"]
		if ok {
			current.Token, err = credentialString(value, "token")
		}
	case "api_key":
		value, ok := values["api_key"]
		if ok {
			current.APIKey, err = credentialString(value, "api_key")
		}
	case "basic":
		if value, ok := values["username"]; ok {
			current.Username, err = credentialString(value, "username")
			if err != nil { break }
		}
		if value, ok := values["password"]; ok {
			current.Password, err = credentialString(value, "password")
		}
	case "alibaba_rpc":
		if value, ok := values["access_key_id"]; ok {
			current.AccessKeyID, err = credentialString(value, "access_key_id")
			if err != nil { break }
		}
		if value, ok := values["access_key_secret"]; ok {
			current.AccessKeySecret, err = credentialString(value, "access_key_secret")
		}
	case "custom", "hmac", "oauth2_client_credentials":
		if current.Values == nil { current.Values = map[string]string{} }
		for _, field := range authProfile.Fields {
			if raw, ok := values[field.Name]; ok {
				current.Values[field.Name], err = credentialString(raw, field.Name)
				if err != nil { break }
			}
		}
	case "headers":
		if value, ok := values["headers"]; ok {
			headers, valid := value.(map[string]any)
			if !valid || len(headers) == 0 {
				return nil, errors.New("headers must be a non-empty object of header names and values")
			}
			merged := make(map[string]string, len(current.Headers)+len(headers))
			for name, oldValue := range current.Headers { merged[name] = oldValue }
			allowedHeaders := map[string]bool{}
			for _, field := range mustHeaderFields(configDir, providerID, profileName) { allowedHeaders[field] = true }
			for name, raw := range headers {
				if !validHeaderName(name) || (len(allowedHeaders)>0 && !allowedHeaders[name]) {
					return nil, fmt.Errorf("headers contains an undefined header name %q", name)
				}
				text, convErr := credentialString(raw, "header value")
				if convErr != nil { return nil, convErr }
				merged[name] = text
			}
			current.Headers = merged
		}
	}
	if err != nil {
		return nil, err
	}
	if hasAuthInput {
		switch authType {
		case "bearer":
			if strings.TrimSpace(current.Token) == "" { return nil, errors.New("token is required") }
		case "api_key":
			if strings.TrimSpace(current.APIKey) == "" { return nil, errors.New("api_key is required") }
		case "basic", "alibaba_rpc":
			// Multi-field credentials may be saved incrementally. providers list
			// reports partial configuration until every required field is present.
		case "custom", "hmac", "oauth2_client_credentials":
			// Provider-defined fields may be saved incrementally; required fields
			// are reflected in providers list until all are configured.
		case "headers":
			if len(current.Headers) == 0 { return nil, errors.New("at least one authentication header is required") }
			for _, value := range current.Headers { if strings.TrimSpace(value) == "" { return nil, errors.New("authentication header values must not be empty") } }
			// Required fields are reported by providers list as missing until configured.
			// Saving credentials is intentionally incremental: a caller may fill one
			// header at a time, while all previously saved headers remain merged above.
		}
		credentials.Providers[providerID][credentialRef] = current
	}
	data, err := yaml.Marshal(credentials)
	if err != nil { return nil, errors.New("credentials could not be serialized") }
	if len(data) > MaxConfigBytes { return nil, errors.New("credentials file exceeds 1 MiB") }
	if err := os.MkdirAll(configDir, 0700); err != nil { return nil, errors.New("credentials directory is not writable") }
	tmp, err := os.CreateTemp(configDir, ".credentials-*.yaml")
	if err != nil { return nil, errors.New("temporary credentials file could not be created") }
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := tmp.Chmod(0600); err != nil { tmp.Close(); return nil, errors.New("credentials file permissions could not be secured") }
	if _, err := tmp.Write(data); err != nil { tmp.Close(); return nil, errors.New("credentials could not be written") }
	if err := tmp.Sync(); err != nil { tmp.Close(); return nil, errors.New("credentials could not be flushed to disk") }
	if err := tmp.Close(); err != nil { return nil, errors.New("credentials file could not be closed") }
	if err := replaceCredentialFile(tmpName, credentialPath); err != nil {
		return nil, errors.New("credentials file could not be atomically replaced")
	}
	if err := os.Chmod(credentialPath, 0600); err != nil {
		return nil, errors.New("credentials were saved but file permissions could not be verified")
	}
	saved := make([]string, 0, len(values))
	for key := range values { saved = append(saved, key) }
	sort.Strings(saved)
	return saved, nil
}

// acquireCredentialsLock serializes credential read-modify-write cycles across
// independent UST CLI processes on Windows, Linux and macOS.
func acquireCredentialsLock(credentialPath string) (func(), error) {
	lockPath := credentialPath + ".lock"
	deadline := time.Now().Add(15 * time.Second)
	for {
		file, err := os.OpenFile(lockPath, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
		if err == nil {
			_, _ = fmt.Fprintf(file, "%d\n", os.Getpid())
			_ = file.Sync()
			_ = file.Close()
			return func() { _ = os.Remove(lockPath) }, nil
		}
		if !os.IsExist(err) {
			return nil, errors.New("credentials lock could not be created")
		}
		if info, statErr := os.Stat(lockPath); statErr == nil && time.Since(info.ModTime()) > 5*time.Minute {
			// Recover a lock left behind by a crashed process.
			_ = os.Remove(lockPath)
			continue
		}
		if time.Now().After(deadline) {
			return nil, errors.New("credentials are being updated by another UST process; retry shortly")
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func credentialString(value any, field string) (string, error) {
	text, ok := value.(string)
	if !ok || strings.TrimSpace(text) == "" {
		return "", fmt.Errorf("%s must be a non-empty string", field)
	}
	if strings.ContainsAny(text, "\r\n\x00") {
		return "", fmt.Errorf("%s contains invalid control characters", field)
	}
	return text, nil
}

func mustHeaderFields(configDir, providerID, profileName string) []string {
	cfg, err := loadProviderConfig(configDir, providerID)
	if err != nil { return nil }
	auth := cfg.AuthProfiles[profileName]
	fields := make([]string, 0, len(auth.Fields))
	for _, field := range auth.Fields { fields = append(fields, field.Name) }
	return fields
}


// loadProviderConfig resolves a provider by its declared ID instead of assuming
// that the on-disk directory name is identical to provider.id. Provider
// directories may use provider.name as their directory name.
func loadProviderConfig(configDir, providerID string) (Config, error) {
	providersDir := filepath.Join(configDir, "providers")
	entries, err := os.ReadDir(providersDir)
	if err != nil {
		return Config{}, err
	}
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		filename := filepath.Join(providersDir, entry.Name(), "provider.yaml")
		if _, statErr := os.Stat(filename); statErr != nil {
			if os.IsNotExist(statErr) {
				continue
			}
			return Config{}, statErr
		}
		cfg, loadErr := LoadFile(filename)
		if loadErr != nil {
			// An unrelated provider must not prevent resolving the requested one.
			continue
		}
		if cfg.Provider.ID == providerID {
			return cfg, nil
		}
	}
	return Config{}, fmt.Errorf("provider %q was not found in %s", providerID, providersDir)
}
