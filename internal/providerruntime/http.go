package providerruntime

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"hash"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"text/template"
	"time"

	"github.com/mcqwyhud/unified-service-tool/internal/providerconfig"
)

const maxRequestBytes = 2 << 20

var (
	ErrResultUnknown = errors.New("provider write result is unknown")
	ErrDefinitiveRejection = errors.New("provider definitively rejected the write")
)

type Response struct { StatusCode int; Header http.Header; Body json.RawMessage }
type RequestOptions struct { Query map[string]string; Path map[string]string; Headers map[string]string }
type Runtime struct {
	client *http.Client
	oauthMu sync.Mutex
	oauthTokens map[string]oauthToken
}

type oauthToken struct {
	value string
	expiresAt time.Time
}

func New(client *http.Client) *Runtime {
	if client == nil { client = &http.Client{} }
	return &Runtime{client: client, oauthTokens: map[string]oauthToken{}}
}

func (r *Runtime) Do(ctx context.Context, cfg providerconfig.Config, operation string, payload any) (Response, error) {
	return r.DoWithOptions(ctx, cfg, operation, payload, RequestOptions{})
}

func (r *Runtime) DoWithQuery(ctx context.Context, cfg providerconfig.Config, operation string, payload any, query map[string]string) (Response, error) {
	return r.DoWithOptions(ctx, cfg, operation, payload, RequestOptions{Query: query})
}

func (r *Runtime) DoWithOptions(ctx context.Context, cfg providerconfig.Config, operation string, payload any, options RequestOptions) (Response, error) {
	if err := cfg.Validate(); err != nil { return Response{}, err }
	op, ok := cfg.Operations[operation]
	if !ok { return Response{}, fmt.Errorf("unknown provider operation %q", operation) }
	if op.Effect == "read" && payload != nil && op.QueryParameter == "" && op.Method != http.MethodPost { return Response{}, errors.New("read request bodies require the POST method") }
	for key := range options.Path { if _, ok := op.PathParameters[key]; !ok { return Response{}, fmt.Errorf("undeclared provider path parameter %q", key) } }
	for key := range options.Headers { if _, ok := op.HeaderMapping[key]; !ok { return Response{}, fmt.Errorf("undeclared provider header mapping %q", key) } }
	allowedQuery := make(map[string]struct{}, len(op.QueryMapping)+len(op.AllowedQueryParameters))
	for key := range op.QueryMapping { allowedQuery[key] = struct{}{} }
	for _, key := range op.AllowedQueryParameters { allowedQuery[key] = struct{}{} }
	if op.Pagination != nil {
		allowedQuery[op.Pagination.RequestParameter] = struct{}{}
		if op.Pagination.PageSizeParameter != "" { allowedQuery[op.Pagination.PageSizeParameter] = struct{}{} }
	}
	for key := range options.Query { if _, ok := allowedQuery[key]; !ok { return Response{}, fmt.Errorf("undeclared provider query mapping %q", key) } }

	base, _ := url.Parse(cfg.API.BaseURL)
	// Treat the configured API base path as a directory. Workflow paths are
	// commonly written with a leading slash (for example, /plans); resolving
	// them directly would discard a version prefix such as /v2.
	base.Path = strings.TrimRight(base.Path, "/") + "/"
	base.RawPath = ""
	pathValue := strings.TrimLeft(op.Path, "/")
	for key, value := range options.Path {
		if value == "" || value == "." || value == ".." || strings.Contains(value, "/") || strings.Contains(value, string(rune(92))) || strings.ContainsAny(value, "\r\n") {
			return Response{}, fmt.Errorf("unsafe value for provider path parameter %q", key)
		}
		pathValue = strings.ReplaceAll(pathValue, "{"+key+"}", url.PathEscape(value))
	}
	if strings.ContainsAny(pathValue, "{}") { return Response{}, errors.New("provider path parameter is missing") }
	rel, _ := url.Parse(pathValue)
	target := base.ResolveReference(rel)
	values := target.Query()
	for key, value := range options.Query { values.Set(key, value) }
	if payload != nil && op.Effect == "read" && op.QueryParameter != "" {
		encoded, err := json.Marshal(payload); if err != nil { return Response{}, fmt.Errorf("encode provider query payload: %w", err) }
		values.Set(op.QueryParameter, string(encoded))
	}

	auth := providerconfig.Auth{}
	if op.AuthProfile != "" { auth = cfg.AuthProfiles[op.AuthProfile] }
	oauthAccessToken := ""
	if auth.Type == "oauth2_client_credentials" {
		token, tokenErr := r.oauthClientCredentialsToken(ctx, cfg, op.AuthProfile, auth)
		if tokenErr != nil { return Response{}, tokenErr }
		oauthAccessToken = token
	}
	customHeaders := map[string]string{}
	customForm := map[string]string{}
	customBody := map[string]string{}
	for _, parameter := range auth.Parameters {
		value := auth.Values[parameter.Field]
		if strings.TrimSpace(value) == "" { return Response{}, fmt.Errorf("credential file is missing custom authentication field %q", parameter.Field) }
		if strings.ContainsAny(value, "\r\n\x00") { return Response{}, fmt.Errorf("custom authentication field %q contains invalid control characters", parameter.Field) }
		value = parameter.Prefix + value + parameter.Suffix
		switch parameter.Location {
		case "header": customHeaders[parameter.Name] = value
		case "query": values.Set(parameter.Name, value)
		case "form": customForm[parameter.Name] = value
		case "body": customBody[parameter.Name] = value
		}
	}
	switch auth.Type {
	case "":
	case "bearer":
		if auth.Token == "" { return Response{}, errors.New("credential file is missing the bearer token") }
		if strings.ContainsAny(auth.Token, "\r\n") { return Response{}, errors.New("Bearer token contains invalid control characters") }
	case "api_key":
		if auth.APIKey == "" { return Response{}, errors.New("credential file is missing the API key") }
		if strings.ContainsAny(auth.APIKey, "\r\n") { return Response{}, errors.New("API key contains invalid control characters") }
		if auth.KeyLocation == "query" { values.Set(auth.KeyName, auth.APIKey) }
	case "basic":
		if auth.Username == "" || auth.Password == "" { return Response{}, errors.New("credential file is missing Basic authentication credentials") }
		if strings.ContainsAny(auth.Username+auth.Password, "\r\n") { return Response{}, errors.New("Basic authentication credentials contain invalid control characters") }
	case "alibaba_rpc":
		if auth.AccessKeyID == "" || auth.AccessKeySecret == "" { return Response{}, errors.New("credential file is missing Alibaba RPC access key credentials") }
	case "headers":
		if len(auth.Headers) == 0 { return Response{}, errors.New("credential file is missing custom authentication headers") }
		for name, value := range auth.Headers { if !validAuthHeader(name) || value == "" || strings.ContainsAny(value, "\r\n") { return Response{}, errors.New("custom authentication headers contain invalid names or values") } }
	case "custom":
		if len(auth.Parameters) == 0 { return Response{}, errors.New("custom authentication parameters are not configured") }
	case "hmac":
		if auth.Signature == nil || strings.TrimSpace(auth.Values[auth.Signature.SecretField]) == "" { return Response{}, errors.New("credential file is missing the HMAC secret") }
	case "oauth2_client_credentials":
		if oauthAccessToken == "" { return Response{}, errors.New("OAuth2 access token could not be acquired") }
	default:
		return Response{}, errors.New("unsupported authentication profile")
	}

	target.RawQuery = values.Encode()
	if !sameHostAllowed(target, cfg.API.AllowedHosts) { return Response{}, errors.New("request target host is not allowed") }

	var body io.Reader
	var encoded []byte
	contentType := ""
	if payload != nil || auth.Type == "api_key" && auth.KeyLocation == "form" || auth.Type == "alibaba_rpc" || len(customForm) > 0 || len(customBody) > 0 {
		if auth.Type == "api_key" && auth.KeyLocation == "form" || len(customForm) > 0 || len(customBody) > 0 {
			var object map[string]any
			if payload != nil {
				encoded, err := json.Marshal(payload); if err != nil { return Response{}, err }
				if err := json.Unmarshal(encoded, &object); err != nil { return Response{}, errors.New("form API key requires an object request payload") }
			}
			if object == nil { object = map[string]any{} }
			if auth.Type == "api_key" && auth.KeyLocation == "form" { object[auth.KeyName] = auth.APIKey }
			for name, value := range customForm { object[name] = value }
			for name, value := range customBody { object[name] = value }
			payload = object
		}
		var mime string
		var err error
		encoded, mime, err = EncodeBody(op.RequestFormat, payload, op.XMLRoot)
		if err != nil { return Response{}, fmt.Errorf("encode provider request: %w", err) }
		if len(encoded) > maxRequestBytes { return Response{}, errors.New("provider request body exceeded 2 MiB limit") }
		if len(encoded) > 0 { body = bytes.NewReader(encoded); contentType = mime }
		if auth.Type == "alibaba_rpc" {
			var raw []byte
			if body != nil { raw = encoded }
			if op.Method != http.MethodGet && op.RequestFormat != "form" { return Response{}, errors.New("Alibaba RPC write operations require request_format form") }
			signed, signErr := signAlibabaRPC(target, op.Method, raw, op.RPCAction, op.RPCVersion, auth.AccessKeyID, auth.AccessKeySecret)
			if signErr != nil { return Response{}, fmt.Errorf("sign Alibaba RPC request: %w", signErr) }
			if op.Method == http.MethodGet { body = nil } else { body = bytes.NewReader(signed); contentType = "application/x-www-form-urlencoded" }
		}
	}
	hmacHeaders := map[string]string{}
	if auth.Type == "hmac" {
		signature, signErr := signConfiguredHMAC(auth.Signature, op.Method, target, values, encoded, auth.Values)
		if signErr != nil { return Response{}, fmt.Errorf("sign provider request: %w", signErr) }
		if auth.Signature.OutputLocation == "query" {
			values.Set(auth.Signature.OutputName, auth.Signature.Prefix+signature)
			target.RawQuery = values.Encode()
		} else {
			hmacHeaders[auth.Signature.OutputName] = auth.Signature.Prefix+signature
		}
	}

	timeout := time.Duration(cfg.API.Timeout)
	if time.Duration(op.Timeout) > 0 && time.Duration(op.Timeout) < timeout { timeout = time.Duration(op.Timeout) }
	requestCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, op.Method, target.String(), body)
	if err != nil { return Response{}, err }
	if contentType != "" { req.Header.Set("Content-Type", contentType) }
	switch op.ResponseFormat {
	case "", CodecJSON: req.Header.Set("Accept", "application/json")
	case CodecXML: req.Header.Set("Accept", "application/xml, text/xml")
	}
	for name, value := range options.Headers {
		if strings.ContainsAny(value, "\r\n") { return Response{}, errors.New("provider header mapping contains invalid control characters") }
		req.Header.Set(name, value)
	}
	switch auth.Type {
	case "bearer":
		req.Header.Set("Authorization", "Bearer "+auth.Token)
	case "api_key":
		if auth.KeyLocation == "header" { req.Header.Set(auth.KeyName, auth.APIKey) }
	case "basic":
		req.SetBasicAuth(auth.Username, auth.Password)
	case "alibaba_rpc":
	case "headers":
		for name, value := range auth.Headers { req.Header.Set(name, value) }
	case "custom":
		for name, value := range customHeaders { req.Header.Set(name, value) }
	case "hmac":
		for name, value := range customHeaders { req.Header.Set(name, value) }
		for name, value := range hmacHeaders { req.Header.Set(name, value) }
	case "oauth2_client_credentials":
		for name, value := range customHeaders { req.Header.Set(name, value) }
		req.Header.Set("Authorization", "Bearer "+oauthAccessToken)
	}

	client := *r.client
	client.Timeout = timeout
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) >= 3 { return errors.New("provider redirect limit exceeded") }
		if !sameHostAllowed(next.URL, cfg.API.AllowedHosts) { return errors.New("provider redirect target host is not allowed") }
		return http.ErrUseLastResponse
	}
	resp, err := client.Do(req)
	if err != nil {
		if auth.Type == "api_key" && auth.KeyLocation == "query" {
			if op.Effect != "read" { return Response{}, fmt.Errorf("%w: provider transport failed", ErrResultUnknown) }
			return Response{}, errors.New("provider transport failed")
		}
		if op.Effect != "read" { return Response{}, fmt.Errorf("%w: %v", ErrResultUnknown, err) }
		return Response{}, err
	}
	defer resp.Body.Close()
	limit := op.MaxResponseBytes
	if limit == 0 { limit = 2 << 20 }
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if readErr != nil {
		if op.Effect != "read" { return Response{}, fmt.Errorf("%w: response read failed", ErrResultUnknown) }
		return Response{}, readErr
	}
	if int64(len(data)) > limit {
		if op.Effect != "read" { return Response{}, fmt.Errorf("%w: response exceeded size limit", ErrResultUnknown) }
		return Response{}, errors.New("provider response exceeded size limit")
	}
	success := contains(op.SuccessStatus, resp.StatusCode)
	if len(op.SuccessStatus) == 0 && resp.StatusCode >= 200 && resp.StatusCode <= 299 { success = true }
	if op.Effect != "read" && !success {
		if !contains(op.DefinitiveFailureStatus, resp.StatusCode) { return Response{}, fmt.Errorf("%w: HTTP status %d", ErrResultUnknown, resp.StatusCode) }
		return Response{}, fmt.Errorf("%w: HTTP status %d", ErrDefinitiveRejection, resp.StatusCode)
	}
	if op.Effect == "read" && (resp.StatusCode < 200 || resp.StatusCode > 299) {
		detail := providerErrorDetail(data)
		if detail != "" { return Response{}, fmt.Errorf("provider returned HTTP status %d: %s", resp.StatusCode, detail) }
		return Response{}, fmt.Errorf("provider returned HTTP status %d", resp.StatusCode)
	}

	normalized, decodeErr := DecodeBody(op.ResponseFormat, data)
	if decodeErr != nil {
		if op.Effect != "read" { return Response{}, fmt.Errorf("%w: response decode failed", ErrResultUnknown) }
		return Response{}, decodeErr
	}
	if len(normalized) > 0 && !json.Valid(normalized) { return Response{}, errors.New("normalized provider response is not valid JSON") }
	if op.SuccessResponse != nil {
		var decoded any
		if err := json.Unmarshal(normalized, &decoded); err != nil { return Response{}, fmt.Errorf("decode success response condition: %w", err) }
		value, ok := responseField(decoded, op.SuccessResponse.Path)
		if !ok {
			if op.Effect != "read" { return Response{}, fmt.Errorf("%w: provider business response omitted configured success field", ErrResultUnknown) }
			return Response{}, errors.New("provider business response omitted configured success field")
		}
		if fmt.Sprint(value) != op.SuccessResponse.Equals {
			detail := providerErrorDetail(normalized)
			message := "provider business response did not match configured success condition"
			if detail != "" { message += ": " + detail }
			if op.Effect != "read" { return Response{}, fmt.Errorf("%w: %s", ErrDefinitiveRejection, message) }
			return Response{}, errors.New(message)
		}
	}
	return Response{StatusCode: resp.StatusCode, Header: safeHeaders(resp.Header), Body: json.RawMessage(normalized)}, nil
}

var providerErrorSecretPattern = regexp.MustCompile("(?i)(Bearer\\s+|(?:token|api[_-]?key|secret|password|authorization)\\s*[:=]\\s*)[^\\s,;\"]+")

// providerErrorDetail extracts only conventional JSON error-message fields.
// It never returns the raw response body and redacts credential-like values.
func providerErrorDetail(data []byte) string {
	var payload map[string]any
	if err := json.Unmarshal(data, &payload); err != nil { return "" }
	for _, key := range []string{"message", "detail", "error_description", "error"} {
		value, ok := payload[key]
		if !ok { continue }
		if nested, ok := value.(map[string]any); ok {
			for _, nestedKey := range []string{"message", "detail", "description"} {
				if text, ok := nested[nestedKey].(string); ok && strings.TrimSpace(text) != "" {
					return sanitizeProviderErrorText(text)
				}
			}
		}
		if text, ok := value.(string); ok && strings.TrimSpace(text) != "" {
			return sanitizeProviderErrorText(text)
		}
	}
	return ""
}

func sanitizeProviderErrorText(value string) string {
	value = providerErrorSecretPattern.ReplaceAllString(value, "$1[redacted]")
	value = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f { return ' ' }
		return r
	}, value)
	value = strings.Join(strings.Fields(value), " ")
	if len(value) > 512 { value = value[:512] }
	return value
}

func validAuthHeader(name string) bool {
	if name == "" || strings.ContainsAny(name, "\r\n :") { return false }
	switch strings.ToLower(name) { case "host", "content-length", "transfer-encoding", "connection", "authorization", "proxy-authorization", "cookie", "set-cookie", "content-type", "accept": return false }
	return true
}

func responseField(source any, path string) (any, bool) {
	current := source
	for _, part := range strings.Split(path, ".") { object, ok := current.(map[string]any); if !ok { return nil, false }; current, ok = object[part]; if !ok { return nil, false } }
	return current, true
}

func sameHostAllowed(target *url.URL, allowed []string) bool {
	if target == nil || target.User != nil || target.Host == "" { return false }
	for _, host := range allowed { if strings.EqualFold(target.Hostname(), strings.TrimSpace(host)) { return true } }
	return false
}

func safeHeaders(source http.Header) http.Header {
	out := make(http.Header)
	for _, key := range []string{"Content-Type", "Retry-After", "X-Request-Id"} {
		if value := source.Values(key); len(value) > 0 { out[key] = append([]string(nil), value...) }
	}
	return out
}

func contains(values []int, wanted int) bool {
	for _, value := range values { if value == wanted { return true } }
	return false
}


func signConfiguredHMAC(config *providerconfig.AuthSignature, method string, target *url.URL, query url.Values, body []byte, credentials map[string]string) (string, error) {
	if config == nil { return "", errors.New("HMAC signature configuration is missing") }
	secret := credentials[config.SecretField]
	if secret == "" { return "", errors.New("HMAC secret credential is missing") }
	var nonceBytes [16]byte
	if _, err := rand.Read(nonceBytes[:]); err != nil { return "", errors.New("could not generate HMAC nonce") }
	now := time.Now().UTC()
	data := map[string]any{
		"method": strings.ToUpper(method),
		"scheme": target.Scheme,
		"host": target.Host,
		"path": target.EscapedPath(),
		"query": query.Encode(),
		"body": string(body),
		"timestamp": now.Format(time.RFC3339),
		"unix_timestamp": fmt.Sprint(now.Unix()),
		"nonce": hex.EncodeToString(nonceBytes[:]),
		"credentials": credentials,
	}
	tmpl, err := template.New("provider-hmac").Option("missingkey=error").Parse(config.MessageTemplate)
	if err != nil { return "", fmt.Errorf("invalid HMAC message_template: %w", err) }
	var message bytes.Buffer
	if err := tmpl.Execute(&message, data); err != nil { return "", fmt.Errorf("render HMAC message_template: %w", err) }
	var hash func() hash.Hash
	switch config.Algorithm {
	case "hmac-sha1": hash = sha1.New
	case "hmac-sha256": hash = sha256.New
	case "hmac-sha512": hash = sha512.New
	default: return "", fmt.Errorf("unsupported HMAC algorithm %q", config.Algorithm)
	}
	mac := hmac.New(hash, []byte(secret))
	_, _ = mac.Write(message.Bytes())
	sum := mac.Sum(nil)
	switch config.Encoding {
	case "hex": return hex.EncodeToString(sum), nil
	case "base64": return base64.StdEncoding.EncodeToString(sum), nil
	default: return "", fmt.Errorf("unsupported HMAC encoding %q", config.Encoding)
	}
}


func (r *Runtime) oauthClientCredentialsToken(ctx context.Context, cfg providerconfig.Config, profileName string, auth providerconfig.Auth) (string, error) {
	config := auth.OAuth2
	if config == nil { return "", errors.New("OAuth2 configuration is missing") }
	key := cfg.Provider.ID + ":" + profileName + ":" + config.TokenURL
	r.oauthMu.Lock()
	defer r.oauthMu.Unlock()
	if r.oauthTokens == nil { r.oauthTokens = map[string]oauthToken{} }
	now := time.Now()
	if cached, ok := r.oauthTokens[key]; ok && now.Before(cached.expiresAt) { return cached.value, nil }

	tokenURL, err := url.Parse(config.TokenURL)
	if err != nil || !sameHostAllowed(tokenURL, cfg.API.AllowedHosts) { return "", errors.New("OAuth2 token endpoint is not allowed") }
	clientID := auth.Values[config.ClientIDField]
	clientSecret := auth.Values[config.ClientSecretField]
	if strings.TrimSpace(clientID) == "" || strings.TrimSpace(clientSecret) == "" { return "", errors.New("credential file is missing OAuth2 client credentials") }
	form := url.Values{}
	form.Set("grant_type", "client_credentials")
	if config.ScopeField != "" {
		scope := auth.Values[config.ScopeField]
		if scope != "" { form.Set("scope", scope) }
	}
	for parameter, fieldName := range config.RequestParameters {
		value := auth.Values[fieldName]
		if strings.TrimSpace(value) == "" { return "", fmt.Errorf("credential file is missing OAuth2 request field %q", fieldName) }
		form.Set(parameter, value)
	}
	authMethod := config.TokenAuthMethod
	if authMethod == "" { authMethod = "client_secret_post" }
	if authMethod == "client_secret_post" {
		form.Set("client_id", clientID)
		form.Set("client_secret", clientSecret)
	}
	requestCtx, cancel := context.WithTimeout(ctx, time.Duration(cfg.API.Timeout))
	defer cancel()
	req, err := http.NewRequestWithContext(requestCtx, http.MethodPost, tokenURL.String(), strings.NewReader(form.Encode()))
	if err != nil { return "", errors.New("could not create OAuth2 token request") }
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	if authMethod == "client_secret_basic" { req.SetBasicAuth(clientID, clientSecret) }
	client := *r.client
	client.Timeout = time.Duration(cfg.API.Timeout)
	client.CheckRedirect = func(next *http.Request, via []*http.Request) error {
		if len(via) >= 3 || !sameHostAllowed(next.URL, cfg.API.AllowedHosts) { return errors.New("OAuth2 token redirect target host is not allowed") }
		return http.ErrUseLastResponse
	}
	response, err := client.Do(req)
	if err != nil { return "", errors.New("OAuth2 token endpoint request failed") }
	defer response.Body.Close()
	data, readErr := io.ReadAll(io.LimitReader(response.Body, (1<<20)+1))
	if readErr != nil || len(data) > 1<<20 { return "", errors.New("OAuth2 token response could not be read within the size limit") }
	if response.StatusCode < 200 || response.StatusCode > 299 {
		detail := providerErrorDetail(data)
		if detail != "" { return "", fmt.Errorf("OAuth2 token endpoint returned HTTP %d: %s", response.StatusCode, detail) }
		return "", fmt.Errorf("OAuth2 token endpoint returned HTTP %d", response.StatusCode)
	}
	var decoded any
	if err := json.Unmarshal(data, &decoded); err != nil { return "", errors.New("OAuth2 token response is not valid JSON") }
	value, ok := responseField(decoded, config.AccessTokenPath)
	token, stringOK := value.(string)
	if !ok || !stringOK || strings.TrimSpace(token) == "" { return "", fmt.Errorf("OAuth2 access token field %q is missing or invalid", config.AccessTokenPath) }
	ttl := time.Hour
	if config.ExpiresInPath != "" {
		if raw, exists := responseField(decoded, config.ExpiresInPath); exists {
			switch typed := raw.(type) {
			case float64: if typed > 0 { ttl = time.Duration(typed * float64(time.Second)) }
			case string: if seconds, parseErr := strconv.ParseFloat(typed, 64); parseErr == nil && seconds > 0 { ttl = time.Duration(seconds * float64(time.Second)) }
			}
		}
	}
	buffer := 30 * time.Second
	if ttl <= buffer { buffer = ttl / 10 }
	r.oauthTokens[key] = oauthToken{value: token, expiresAt: time.Now().Add(ttl-buffer)}
	return token, nil
}
