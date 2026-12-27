package providerruntime

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mcqwyhud/unified-service-tool/internal/providerconfig"
)

func testConfig(serverURL string) providerconfig.Config {
	return providerconfig.Config{
		SchemaVersion: "1",
		Provider: providerconfig.Provider{ID:"test-cloud", Name:"Test Cloud"},
		API: providerconfig.API{BaseURL:serverURL, AllowedHosts:[]string{"127.0.0.1"}, Timeout:providerconfig.Duration(2*time.Second)},
		Operations: map[string]providerconfig.Operation{
			"discover": {Effect:"read", Method:"GET", Path:"/products"},
			"purchase": {Effect:"write", Method:"POST", Path:"/orders", SuccessStatus:[]int{200,201}, DefinitiveFailureStatus:[]int{400,401}},
		},
	}
}

func TestRuntimeExecutesConfiguredOperation(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/products" || r.Method != http.MethodGet { t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path) }
		w.Header().Set("Content-Type","application/json")
		_, _ = w.Write([]byte(`{"items":[]}`))
	}))
	defer server.Close()
	cfg := testConfig(server.URL)
	response, err := New(nil).Do(context.Background(), cfg, "discover", nil)
	if err != nil { t.Fatal(err) }
	if response.StatusCode != 200 || string(response.Body) != `{"items":[]}` { t.Fatalf("unexpected response: %+v", response) }
}

func TestRuntimeInjectsBearerTokenFromConfig(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Bearer secret-token" { t.Errorf("unexpected authorization: %q", got) }
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()
	cfg := testConfig(server.URL)
	cfg.AuthProfiles = map[string]providerconfig.Auth{"default":{Type:"bearer",CredentialRef:"main",Token:"secret-token"}}
	op := cfg.Operations["discover"]; op.AuthProfile="default"; cfg.Operations["discover"]=op
	if _, err := New(nil).Do(context.Background(), cfg, "discover", nil); err != nil { t.Fatal(err) }
}

func TestRuntimeTreatsAmbiguousWriteStatusAsUnknown(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusInternalServerError) }))
	defer server.Close()
	_, err := New(nil).Do(context.Background(), testConfig(server.URL), "purchase", map[string]string{"sku":"x"})
	if !errors.Is(err, ErrResultUnknown) { t.Fatalf("expected unknown result, got %v", err) }
}

func TestRuntimeRecognizesDefinitiveWriteRejection(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusBadRequest) }))
	defer server.Close()
	_, err := New(nil).Do(context.Background(), testConfig(server.URL), "purchase", map[string]string{"sku":"x"})
	if err == nil || errors.Is(err, ErrResultUnknown) { t.Fatalf("expected definitive rejection, got %v", err) }
}

func TestRuntimeWriteTimeoutIsUnknown(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { time.Sleep(100*time.Millisecond); _, _ = w.Write([]byte(`{}`)) }))
	defer server.Close()
	cfg := testConfig(server.URL)
	cfg.API.Timeout = providerconfig.Duration(10*time.Millisecond)
	_, err := New(nil).Do(context.Background(), cfg, "purchase", map[string]string{"sku":"x"})
	if !errors.Is(err, ErrResultUnknown) { t.Fatalf("expected unknown result, got %v", err) }
}

func TestRuntimeRejectsNonJSONAndResponseTooLarge(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(strings.Repeat("x", 20))) }))
	defer server.Close()
	cfg := testConfig(server.URL)
	op := cfg.Operations["discover"]; op.MaxResponseBytes=8; cfg.Operations["discover"]=op
	if _, err := New(nil).Do(context.Background(), cfg, "discover", nil); err == nil { t.Fatal("expected response limit error") }
}

func TestRuntimeMissingFileCredentialFailsClosed(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{}`)) }))
	defer server.Close()
	cfg := testConfig(server.URL)
	cfg.AuthProfiles = map[string]providerconfig.Auth{"default":{Type:"bearer",CredentialRef:"main"}}
	op := cfg.Operations["discover"]; op.AuthProfile="default"; cfg.Operations["discover"]=op
	if _, err := New(nil).Do(context.Background(), cfg, "discover", nil); err == nil { t.Fatal("expected missing credential error") }
}

func TestRuntimeRejectsReadRequestBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte(`{}`)) }))
	defer server.Close()
	_, err := New(nil).Do(context.Background(), testConfig(server.URL), "discover", map[string]string{"filter":"x"})
	if err == nil { t.Fatal("expected read request body rejection") }
}

func TestRuntimeIncludesSanitizedProviderErrorMessage(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"message":"invalid token=must-not-leak","error":"API key rejected"}`))
	}))
	defer server.Close()
	_, err := New(nil).Do(context.Background(), testConfig(server.URL), "discover", nil)
	if err == nil { t.Fatal("expected unauthorized provider response") }
	if !strings.Contains(err.Error(), "HTTP status 401") { t.Fatalf("status missing from error: %v", err) }
	if !strings.Contains(err.Error(), "invalid token=[redacted]") || strings.Contains(err.Error(), "must-not-leak") {
		t.Fatalf("provider error detail was not safely redacted or preserved: %v", err)
	}
}

func TestRuntimePreservesAPIBasePathPrefix(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v2/products" {
			t.Errorf("unexpected request path: %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()

	cfg := testConfig(server.URL + "/v2")
	if _, err := New(nil).Do(context.Background(), cfg, "discover", nil); err != nil {
		t.Fatal(err)
	}
}


func TestRuntimeInjectsProviderDefinedCustomAuthFields(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "Token secret-token" { t.Errorf("unexpected Authorization header %q", got) }
		if got := r.URL.Query().Get("tenant"); got != "tenant-42" { t.Errorf("unexpected tenant query %q", got) }
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()
	cfg := testConfig(server.URL)
	cfg.AuthProfiles = map[string]providerconfig.Auth{
		"custom": {
			Type:"custom", CredentialRef:"main",
			Fields:[]providerconfig.CredentialField{
				{Name:"token",Label:"Token",Type:"secret",Required:true},
				{Name:"tenant_id",Label:"Tenant ID",Type:"string",Required:true},
			},
			Parameters:[]providerconfig.AuthParameter{
				{Field:"token",Location:"header",Name:"Authorization",Prefix:"Token "},
				{Field:"tenant_id",Location:"query",Name:"tenant"},
			},
			Values:map[string]string{"token":"secret-token","tenant_id":"tenant-42"},
		},
	}
	op := cfg.Operations["discover"]; op.AuthProfile="custom"; cfg.Operations["discover"]=op
	if _, err := New(nil).Do(context.Background(), cfg, "discover", nil); err != nil { t.Fatal(err) }
}


func TestRuntimeCreatesConfigurableHMACSignature(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mac := hmac.New(sha256.New, []byte("client-secret"))
		_, _ = mac.Write([]byte("GET|/products||client-42"))
		expected := "HMAC " + hex.EncodeToString(mac.Sum(nil))
		if got := r.Header.Get("Authorization"); got != expected { t.Errorf("unexpected HMAC signature: got %q want %q", got, expected) }
		if got := r.Header.Get("X-Client-ID"); got != "client-42" { t.Errorf("unexpected client id header %q", got) }
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()
	cfg := testConfig(server.URL)
	cfg.AuthProfiles = map[string]providerconfig.Auth{
		"signed": {
			Type:"hmac",CredentialRef:"main",
			Fields:[]providerconfig.CredentialField{
				{Name:"client_id",Label:"Client ID",Type:"string",Required:true},
				{Name:"client_secret",Label:"Client Secret",Type:"secret",Required:true},
			},
			Values:map[string]string{"client_id":"client-42","client_secret":"client-secret"},
			Parameters:[]providerconfig.AuthParameter{{Field:"client_id",Location:"header",Name:"X-Client-ID"}},
			Signature:&providerconfig.AuthSignature{
				Algorithm:"hmac-sha256",SecretField:"client_secret",
				MessageTemplate:"{{.method}}|{{.path}}|{{.query}}|{{.credentials.client_id}}",
				OutputLocation:"header",OutputName:"Authorization",Encoding:"hex",Prefix:"HMAC ",
			},
		},
	}
	op := cfg.Operations["discover"]; op.AuthProfile="signed"; cfg.Operations["discover"]=op
	if _, err := New(nil).Do(context.Background(), cfg, "discover", nil); err != nil { t.Fatal(err) }
}


func TestRuntimeAcquiresAndCachesOAuth2ClientCredentialsToken(t *testing.T) {
	tokenCalls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/oauth/token":
			tokenCalls++
			if err := r.ParseForm(); err != nil { t.Errorf("parse token form: %v", err) }
			if r.Form.Get("grant_type") != "client_credentials" || r.Form.Get("client_id") != "client-1" || r.Form.Get("client_secret") != "secret-1" {
				t.Errorf("unexpected OAuth2 token request fields: %#v", r.Form)
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(`{"access_token":"access-1","expires_in":3600}`))
		case "/products":
			if got := r.Header.Get("Authorization"); got != "Bearer access-1" { t.Errorf("unexpected access token header %q", got) }
			_, _ = w.Write([]byte(`{}`))
		default:
			http.NotFound(w,r)
		}
	}))
	defer server.Close()
	cfg := testConfig(server.URL)
	cfg.AuthProfiles = map[string]providerconfig.Auth{
		"oauth": {
			Type:"oauth2_client_credentials",CredentialRef:"main",
			Fields:[]providerconfig.CredentialField{
				{Name:"client_id",Label:"Client ID",Type:"string",Required:true},
				{Name:"client_secret",Label:"Client Secret",Type:"secret",Required:true},
			},
			Values:map[string]string{"client_id":"client-1","client_secret":"secret-1"},
			OAuth2:&providerconfig.OAuth2Config{
				TokenURL:server.URL+"/oauth/token",
				ClientIDField:"client_id",ClientSecretField:"client_secret",
				TokenAuthMethod:"client_secret_post",AccessTokenPath:"access_token",ExpiresInPath:"expires_in",
			},
		},
	}
	op := cfg.Operations["discover"]; op.AuthProfile="oauth"; cfg.Operations["discover"]=op
	runtime := New(server.Client())
	for i:=0;i<2;i++ {
		if _,err:=runtime.Do(context.Background(),cfg,"discover",nil);err!=nil { t.Fatal(err) }
	}
	if tokenCalls!=1 { t.Fatalf("expected cached OAuth2 token to be reused, token endpoint called %d times",tokenCalls) }
}


func TestRuntimeInjectsCustomAuthIntoJSONBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err:=json.NewDecoder(r.Body).Decode(&body);err!=nil { t.Errorf("decode request body: %v",err) }
		if body["name"]!="demo" || body["tenant_id"]!="tenant-7" { t.Errorf("custom auth body injection did not preserve request fields: %#v",body) }
		_, _ = w.Write([]byte(`{}`))
	}))
	defer server.Close()
	cfg := testConfig(server.URL)
	cfg.AuthProfiles = map[string]providerconfig.Auth{
		"custom": {
			Type:"custom",CredentialRef:"main",
			Fields:[]providerconfig.CredentialField{{Name:"tenant",Label:"Tenant",Type:"string",Required:true}},
			Parameters:[]providerconfig.AuthParameter{{Field:"tenant",Location:"body",Name:"tenant_id"}},
			Values:map[string]string{"tenant":"tenant-7"},
		},
	}
	op := cfg.Operations["discover"]
	op.Method = "POST"
	op.RequestFormat = "json"
	op.AuthProfile = "custom"
	cfg.Operations["discover"] = op
	if _,err:=New(nil).Do(context.Background(),cfg,"discover",map[string]any{"name":"demo"});err!=nil { t.Fatal(err) }
}
