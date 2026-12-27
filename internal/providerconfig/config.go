package providerconfig

import (
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"path"
	"regexp"
	"strings"
	"text/template"
	"time"

	"gopkg.in/yaml.v3"
	"github.com/mcqwyhud/unified-service-tool/internal/workflow"
)

const MaxConfigBytes = 1 << 20

var (
	idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,62}$`)
	operationPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
)

type Duration time.Duration

func (d *Duration) UnmarshalYAML(node *yaml.Node) error {
	if node.Kind != yaml.ScalarNode { return errors.New("duration must be a string") }
	parsed, err := time.ParseDuration(node.Value)
	if err != nil { return err }
	*d = Duration(parsed)
	return nil
}

type Config struct {
	ProviderDir string `yaml:"-"`
	SchemaVersion string `yaml:"schema_version"`
	Provider Provider `yaml:"provider"`
	API API `yaml:"api"`
	AuthProfiles map[string]Auth `yaml:"auth_profiles,omitempty"`
	Operations map[string]Operation `yaml:"operations"`
	Workflows map[string]workflow.Definition `yaml:"-"`
}

type Provider struct {
	ID string `yaml:"id"`
	Name string `yaml:"name"`
	Description string `yaml:"description,omitempty"`
	Website string `yaml:"website,omitempty"`
	LogoURL string `yaml:"logo_url,omitempty"`
	ProductTypes []string `yaml:"product_types,omitempty"`
}

type API struct {
	BaseURL string `yaml:"base_url"`
	DefaultBaseURL string `yaml:"-"`
	AllowedHosts []string `yaml:"allowed_hosts"`
	Timeout Duration `yaml:"timeout"`
}

type Auth struct {
	Type string `yaml:"type"`
	Fields []CredentialField `yaml:"fields,omitempty"`
	CredentialRef string `yaml:"credential_ref"`
	KeyLocation string `yaml:"key_location,omitempty"`
	KeyName string `yaml:"key_name,omitempty"`
	Token string `yaml:"-" json:"-"`
	APIKey string `yaml:"-" json:"-"`
	Username string `yaml:"-" json:"-"`
	Password string `yaml:"-" json:"-"`
	AccessKeyID string `yaml:"-" json:"-"`
	AccessKeySecret string `yaml:"-" json:"-"`
	Headers map[string]string `yaml:"-" json:"-"`
	Values map[string]string `yaml:"-" json:"-"`
	Parameters []AuthParameter `yaml:"parameters,omitempty"`
	Signature *AuthSignature `yaml:"signature,omitempty"`
	OAuth2 *OAuth2Config `yaml:"oauth2,omitempty"`
}

type CredentialField struct {
	Name string `yaml:"name"`
	Label string `yaml:"label"`
	Type string `yaml:"type"`
	Required bool `yaml:"required"`
}

// AuthParameter maps one provider-defined credential field into an HTTP request.
type AuthParameter struct {
	Field string `yaml:"field"`
	Location string `yaml:"location"`
	Name string `yaml:"name"`
	Prefix string `yaml:"prefix,omitempty"`
	Suffix string `yaml:"suffix,omitempty"`
}

// AuthSignature describes a provider-neutral HMAC request signature.
type AuthSignature struct {
	Algorithm string `yaml:"algorithm"`
	SecretField string `yaml:"secret_field"`
	MessageTemplate string `yaml:"message_template"`
	OutputLocation string `yaml:"output_location"`
	OutputName string `yaml:"output_name"`
	Encoding string `yaml:"encoding"`
	Prefix string `yaml:"prefix,omitempty"`
}

// OAuth2Config describes the standard client-credentials grant.
type OAuth2Config struct {
	TokenURL string `yaml:"token_url"`
	ClientIDField string `yaml:"client_id_field"`
	ClientSecretField string `yaml:"client_secret_field"`
	TokenAuthMethod string `yaml:"token_auth_method,omitempty"`
	ScopeField string `yaml:"scope_field,omitempty"`
	AccessTokenPath string `yaml:"access_token_path"`
	ExpiresInPath string `yaml:"expires_in_path,omitempty"`
	RequestParameters map[string]string `yaml:"request_parameters,omitempty"`
}

type Credential struct {
	Token string `yaml:"token,omitempty"`
	APIKey string `yaml:"api_key,omitempty"`
	Username string `yaml:"username,omitempty"`
	Password string `yaml:"password,omitempty"`
	AccessKeyID string `yaml:"access_key_id,omitempty"`
	AccessKeySecret string `yaml:"access_key_secret,omitempty"`
	Headers map[string]string `yaml:"headers,omitempty"`
	Values map[string]string `yaml:"values,omitempty"`
}

type CredentialsFile struct {
	SchemaVersion string `yaml:"schema_version"`
	Providers map[string]map[string]Credential `yaml:"providers"`
	APIOverrides map[string]string `yaml:"api_overrides,omitempty"`
}

type ResponseCondition struct { Path string `yaml:"path"`; Equals string `yaml:"equals"` }

// Enrichment performs a configured read and maps its response into the result.
type Enrichment struct {
 Method string `yaml:"method"`
 Path string `yaml:"path"`
 RPCAction string `yaml:"rpc_action,omitempty"`
 RPCVersion string `yaml:"rpc_version,omitempty"`
 AuthProfile string `yaml:"auth_profile,omitempty"`
 QueryMapping map[string]string `yaml:"query_mapping,omitempty"`
 QueryTemplates map[string]string `yaml:"query_templates,omitempty"`
 ForEach string `yaml:"for_each,omitempty"`
 ResponseMapping map[string]string `yaml:"response_mapping,omitempty"`
 ResponseDefaults map[string]any `yaml:"response_defaults,omitempty"`
 ResponseCollectionPath string `yaml:"response_collection_path,omitempty"`
 ResponseItemMapping map[string]string `yaml:"response_item_mapping,omitempty"`
 TargetPath string `yaml:"target_path,omitempty"`
 SkipMissing bool `yaml:"skip_missing,omitempty"`
}

// PaginationConfig bounds provider-neutral pagination for a read operation.
type PaginationConfig struct {
	Strategy string `yaml:"strategy"`
	RequestLocation string `yaml:"request_location,omitempty"`
	RequestValueType string `yaml:"request_value_type,omitempty"`
	RequestParameter string `yaml:"request_parameter"`
	NextTokenPath string `yaml:"next_token_path,omitempty"`
	HasMorePath string `yaml:"has_more_path,omitempty"`
	PageSizeParameter string `yaml:"page_size_parameter,omitempty"`
	PageSize int `yaml:"page_size"`
	Start int `yaml:"start,omitempty"`
	ResponseCollectionPath string `yaml:"response_collection_path"`
	MaxPages int `yaml:"max_pages"`
	MaxItems int `yaml:"max_items"`
	MaxTotalResponseBytes int64 `yaml:"max_total_response_bytes"`
}

// FieldValueMetadata defines a provider value's stable normalized value and localized label.
type FieldValueMetadata struct {
	Label string `yaml:"label"`
	StandardValue any `yaml:"standard_value,omitempty"`
}

// FieldMetadata describes a field without replacing its original value.
type FieldMetadata struct {
	Label string `yaml:"label"`
	Type string `yaml:"type"`
	Unit string `yaml:"unit,omitempty"`
	Placement string `yaml:"placement,omitempty"`
	Normalization string `yaml:"normalization,omitempty"`
	Values map[string]FieldValueMetadata `yaml:"values,omitempty"`
}

type Operation struct {
	Effect string `yaml:"effect"`
	InputSchema map[string]any `yaml:"input_schema,omitempty"`
	Method string `yaml:"method"`
	Path string `yaml:"path"`
	PathParameters map[string]string `yaml:"path_parameters,omitempty"`
	HeaderMapping map[string]string `yaml:"header_mapping,omitempty"`
	Timeout Duration `yaml:"timeout,omitempty"`
	AuthProfile string `yaml:"auth_profile,omitempty"`
	RPCAction string `yaml:"rpc_action,omitempty"`
	RPCVersion string `yaml:"rpc_version,omitempty"`
	SuccessStatus []int `yaml:"success_status,omitempty"`
	DefinitiveFailureStatus []int `yaml:"definitive_failure_status,omitempty"`
	SuccessResponse *ResponseCondition `yaml:"success_response,omitempty"`
	MaxResponseBytes int64 `yaml:"max_response_bytes,omitempty"`
	RequestFormat string `yaml:"request_format,omitempty"`
	ResponseFormat string `yaml:"response_format,omitempty"`
	XMLRoot string `yaml:"xml_root,omitempty"`
	QueryParameter string `yaml:"query_parameter,omitempty"`
	QueryMapping map[string]string `yaml:"query_mapping,omitempty"`
	RequestMapping map[string]string `yaml:"request_mapping,omitempty"`
	OptionalRequestMapping map[string]string `yaml:"optional_request_mapping,omitempty"`
	BodyFile string `yaml:"body_file,omitempty"`
	ResponseMapping map[string]string `yaml:"response_mapping,omitempty"`
	ResponseValueMappings map[string]map[string]string `yaml:"response_value_mappings,omitempty"`
	FieldLabels map[string]map[string]string `yaml:"field_labels,omitempty"`
	FieldMetadata map[string]FieldMetadata `yaml:"field_metadata,omitempty"`
	ResponseUnixTimestampFields []string `yaml:"response_unix_timestamp_fields,omitempty"`
	ResponseDefaults map[string]any `yaml:"response_defaults,omitempty"`
	ResponseCollectionPath string `yaml:"response_collection_path,omitempty"`
	ResponseCollectionName string `yaml:"response_collection_name,omitempty"`
	ResponseItemMapping map[string]string `yaml:"response_item_mapping,omitempty"`
	ResponseItemDefaults map[string]any `yaml:"response_item_defaults,omitempty"`
	ResponseEnrichments []Enrichment `yaml:"response_enrichments,omitempty"`
	Pagination *PaginationConfig `yaml:"pagination,omitempty"`
	AllowedQueryParameters []string `yaml:"-"`
}

func LoadFile(filename string) (Config,error) {
	f,err:=os.Open(filename); if err!=nil{return Config{},err}; defer f.Close()
	return Load(f)
}

func Load(reader io.Reader) (Config,error) {
	data,err:=io.ReadAll(io.LimitReader(reader,MaxConfigBytes+1)); if err!=nil{return Config{},err}
	if len(data)>MaxConfigBytes{return Config{},errors.New("provider config exceeds 1 MiB")}
	decoder:=yaml.NewDecoder(strings.NewReader(string(data))); decoder.KnownFields(true)
	var cfg Config
	if err:=decoder.Decode(&cfg); err!=nil{return Config{},fmt.Errorf("decode provider config: %w",err)}
	var extra any
	if err:=decoder.Decode(&extra); err!=io.EOF { if err==nil{return Config{},errors.New("provider config must contain exactly one YAML document")}; return Config{},fmt.Errorf("decode trailing YAML document: %w",err) }
	if err:=cfg.Validate(); err!=nil{return Config{},err}
	return cfg,nil
}

func (c Config) Validate() error {
	if c.SchemaVersion!="1" { return fmt.Errorf("unsupported schema_version %q",c.SchemaVersion) }
	if !idPattern.MatchString(c.Provider.ID) { return errors.New("provider.id must be a lowercase slug") }
	if strings.TrimSpace(c.Provider.Name)=="" { return errors.New("provider.name is required") }
	if time.Duration(c.API.Timeout)<=0 || time.Duration(c.API.Timeout)>2*time.Minute { return errors.New("api.timeout must be between 1ns and 2m") }
	base,err:=url.Parse(c.API.BaseURL)
	if err!=nil || base.Host=="" || base.User!=nil || base.RawQuery!="" || base.Fragment!="" { return errors.New("api.base_url must be an absolute URL without credentials, query, or fragment") }
	if base.Scheme!="https" && !(base.Scheme=="http" && isLoopbackHost(base.Hostname())) { return errors.New("api.base_url must use HTTPS (HTTP is allowed only for loopback testing)") }
	allowed:=make(map[string]struct{},len(c.API.AllowedHosts))
	for _,host:=range c.API.AllowedHosts {
		host=strings.ToLower(strings.TrimSpace(host))
		if host=="" || strings.ContainsAny(host,"/:@") { return fmt.Errorf("invalid allowed host %q",host) }
		allowed[host]=struct{}{}
	}
	if _,ok:=allowed[strings.ToLower(base.Hostname())]; !ok { return errors.New("api.base_url host must appear in api.allowed_hosts") }
	for name,auth:=range c.AuthProfiles {
		if !operationPattern.MatchString(name) { return fmt.Errorf("invalid auth profile name %q",name) }
		if strings.TrimSpace(auth.CredentialRef)=="" { return fmt.Errorf("auth profile %q: credential_ref is required",name) }
		seenFields := map[string]bool{}
		for _, field := range auth.Fields {
			if strings.TrimSpace(field.Name)=="" || strings.TrimSpace(field.Label)=="" { return fmt.Errorf("auth profile %q: field name and label are required", name) }
			if field.Type!="string" && field.Type!="secret" { return fmt.Errorf("auth profile %q: unsupported credential field type %q", name, field.Type) }
			if (auth.Type=="custom" || auth.Type=="hmac" || auth.Type=="oauth2_client_credentials") && !validParameterName(field.Name) { return fmt.Errorf("auth profile %q: invalid custom credential field name %q", name, field.Name) }
			if seenFields[field.Name] { return fmt.Errorf("auth profile %q: duplicate credential field %q", name, field.Name) }
			seenFields[field.Name] = true
			if auth.Type=="headers" && !validHeaderName(field.Name) { return fmt.Errorf("auth profile %q: invalid credential header name %q", name, field.Name) }
		}
		switch auth.Type {
		case "bearer":
		case "api_key":
			if strings.TrimSpace(auth.KeyName)=="" { return fmt.Errorf("auth profile %q: key_name is required",name) }
			if auth.KeyLocation!="header" && auth.KeyLocation!="query" && auth.KeyLocation!="form" { return fmt.Errorf("auth profile %q: key_location must be header, query, or form",name) }
			if auth.KeyLocation=="header" && !validHeaderName(auth.KeyName) { return fmt.Errorf("auth profile %q: invalid API key header name",name) }
			if auth.KeyLocation!="header" && !validParameterName(auth.KeyName) { return fmt.Errorf("auth profile %q: invalid API key parameter name",name) }
		case "basic":
		case "alibaba_rpc":
		case "headers":
		case "custom", "hmac", "oauth2_client_credentials":
			if len(auth.Fields)==0 { return fmt.Errorf("auth profile %q: %s auth requires credential fields", name, auth.Type) }
			if auth.Type!="hmac" && auth.Signature!=nil { return fmt.Errorf("auth profile %q: signature is only valid for hmac auth", name) }
			if auth.Type!="oauth2_client_credentials" && auth.OAuth2!=nil { return fmt.Errorf("auth profile %q: oauth2 settings are only valid for oauth2_client_credentials auth", name) }
			declared := map[string]CredentialField{}
			for _, field := range auth.Fields { declared[field.Name] = field }
			seenParameters := map[string]bool{}
			for i, parameter := range auth.Parameters {
				field, exists := declared[parameter.Field]
				if !exists { return fmt.Errorf("auth profile %q: parameter %d references undeclared field %q", name, i, parameter.Field) }
				if !field.Required { return fmt.Errorf("auth profile %q: injected credential field %q must be required", name, parameter.Field) }
				targetKey := parameter.Location + ":" + strings.ToLower(parameter.Name)
				if seenParameters[targetKey] { return fmt.Errorf("auth profile %q: duplicate auth parameter target %q", name, targetKey) }
				seenParameters[targetKey] = true
				switch parameter.Location {
				case "header": if !validAuthParameterHeader(parameter.Name) { return fmt.Errorf("auth profile %q: invalid auth header name %q", name, parameter.Name) }
				case "query", "form", "body": if !validParameterName(parameter.Name) { return fmt.Errorf("auth profile %q: invalid auth parameter name %q", name, parameter.Name) }
				default: return fmt.Errorf("auth profile %q: parameter %d location must be header, query, or form", name, i)
				}
				if strings.ContainsAny(parameter.Prefix+parameter.Suffix, "\r\n\x00") { return fmt.Errorf("auth profile %q: parameter %d contains invalid control characters", name, i) }
			}
			if auth.Type=="custom" && len(auth.Parameters)==0 { return fmt.Errorf("auth profile %q: custom auth requires parameters", name) }
			if auth.Type=="hmac" {
				sig := auth.Signature
				if sig==nil { return fmt.Errorf("auth profile %q: hmac signature is required", name) }
				if field, ok := declared[sig.SecretField]; !ok || field.Type!="secret" || !field.Required { return fmt.Errorf("auth profile %q: hmac secret_field must reference a required secret credential field", name) }
				if sig.Algorithm!="hmac-sha1" && sig.Algorithm!="hmac-sha256" && sig.Algorithm!="hmac-sha512" { return fmt.Errorf("auth profile %q: unsupported HMAC algorithm %q", name, sig.Algorithm) }
				if strings.TrimSpace(sig.MessageTemplate)=="" { return fmt.Errorf("auth profile %q: hmac message_template is required", name) }
				if _, parseErr := template.New("provider-hmac").Option("missingkey=error").Parse(sig.MessageTemplate); parseErr != nil { return fmt.Errorf("auth profile %q: invalid hmac message_template: %w", name, parseErr) }
				if sig.OutputLocation=="header" { if !validAuthParameterHeader(sig.OutputName) { return fmt.Errorf("auth profile %q: invalid HMAC output header", name) } } else if sig.OutputLocation=="query" { if !validParameterName(sig.OutputName) { return fmt.Errorf("auth profile %q: invalid HMAC output query parameter", name) } } else { return fmt.Errorf("auth profile %q: HMAC output_location must be header or query", name) }
				if sig.Encoding!="hex" && sig.Encoding!="base64" { return fmt.Errorf("auth profile %q: HMAC encoding must be hex or base64", name) }
			}
			if auth.Type=="oauth2_client_credentials" {
				oauth := auth.OAuth2
				if oauth==nil { return fmt.Errorf("auth profile %q: oauth2 configuration is required", name) }
				tokenURL, parseErr := url.Parse(oauth.TokenURL)
				if parseErr!=nil || tokenURL.Host=="" || tokenURL.User!=nil || tokenURL.RawQuery!="" || tokenURL.Fragment!="" || (tokenURL.Scheme!="https" && !(tokenURL.Scheme=="http" && isLoopbackHost(tokenURL.Hostname()))) { return fmt.Errorf("auth profile %q: oauth2 token_url must be HTTPS (HTTP only for loopback testing) without credentials, query, or fragment", name) }
				if _, ok := allowed[strings.ToLower(tokenURL.Hostname())]; !ok { return fmt.Errorf("auth profile %q: oauth2 token_url host must appear in api.allowed_hosts", name) }
				clientID, idOK := declared[oauth.ClientIDField]
				clientSecret, secretOK := declared[oauth.ClientSecretField]
				if !idOK || clientID.Type!="string" || !clientID.Required || !secretOK || clientSecret.Type!="secret" || !clientSecret.Required { return fmt.Errorf("auth profile %q: oauth2 client_id_field and client_secret_field must reference required string and secret fields", name) }
				if oauth.TokenAuthMethod!="" && oauth.TokenAuthMethod!="client_secret_post" && oauth.TokenAuthMethod!="client_secret_basic" { return fmt.Errorf("auth profile %q: unsupported oauth2 token_auth_method", name) }
				if oauth.ScopeField!="" { if field, ok := declared[oauth.ScopeField]; !ok || field.Type!="string" { return fmt.Errorf("auth profile %q: oauth2 scope_field must reference a string credential field", name) } }
				if !validFieldPath(oauth.AccessTokenPath) { return fmt.Errorf("auth profile %q: oauth2 access_token_path is invalid", name) }
				if oauth.ExpiresInPath!="" && !validFieldPath(oauth.ExpiresInPath) { return fmt.Errorf("auth profile %q: oauth2 expires_in_path is invalid", name) }
				for parameter, fieldName := range oauth.RequestParameters {
					if !validParameterName(parameter) || parameter=="grant_type" || parameter=="client_id" || parameter=="client_secret" || parameter=="scope" { return fmt.Errorf("auth profile %q: invalid or reserved oauth2 request parameter %q", name, parameter) }
					field, ok := declared[fieldName]
					if !ok || !field.Required { return fmt.Errorf("auth profile %q: oauth2 request parameter references an unknown or non-required field %q", name, fieldName) }
				}
			}
		default:
			return fmt.Errorf("auth profile %q: unsupported auth type %q",name,auth.Type)
		}
	}
	
	for name,op:=range c.Operations {
		if op.InputSchema != nil { if err := ValidateInputSchemaDefinition(op.InputSchema); err != nil { return fmt.Errorf("operation %s input_schema: %w", name, err) } }
		if !operationPattern.MatchString(name) { return fmt.Errorf("invalid operation name %q",name) }
		if op.Effect!="read" && op.Effect!="write" && op.Effect!="destructive" { return fmt.Errorf("operation %s: invalid effect",name) }
		method:=strings.ToUpper(op.Method)
		if method!=op.Method { return fmt.Errorf("operation %s: method must be uppercase",name) }
		switch op.Effect {
		case "read": if method!="GET" && method!="POST" { return fmt.Errorf("operation %s: read requires GET or POST",name) }
		case "write": if method!="POST" && method!="PUT" && method!="PATCH" { return fmt.Errorf("operation %s: write requires POST, PUT, or PATCH",name) }
		case "destructive": if method!="DELETE" && method!="POST" { return fmt.Errorf("operation %s: destructive requires DELETE or POST",name) }
		}
		if err:=validatePath(op.Path); err!=nil { return fmt.Errorf("operation %s: %w",name,err) }
		if op.BodyFile!="" { clean:=filepath.Clean(op.BodyFile); if filepath.IsAbs(clean) || clean=="." || clean==".." || strings.HasPrefix(clean,".."+string(filepath.Separator)) { return fmt.Errorf("operation %s: body_file must stay inside provider directory",name) } }
		if err:=validatePathParameters(op.Path, op.PathParameters); err!=nil { return fmt.Errorf("operation %s: %w",name,err) }
		for header,source:=range op.HeaderMapping { if !validHeaderName(header) || !validFieldPath(source) { return fmt.Errorf("operation %s: invalid header_mapping",name) } }
		if op.Timeout<0 || time.Duration(op.Timeout)>time.Duration(c.API.Timeout) { return fmt.Errorf("operation %s: timeout exceeds API timeout",name) }
		if op.MaxResponseBytes<0 || op.MaxResponseBytes>16<<20 { return fmt.Errorf("operation %s: max_response_bytes must be <= 16 MiB",name) }
		if op.AuthProfile!="" { if _,ok:=c.AuthProfiles[op.AuthProfile]; !ok { return fmt.Errorf("operation %s: unknown auth_profile",name) } }
		if op.RequestFormat!="" && op.RequestFormat!="json" && op.RequestFormat!="form" && op.RequestFormat!="xml" { return fmt.Errorf("operation %s: unsupported request_format",name) }
		if op.ResponseFormat!="" && op.ResponseFormat!="json" && op.ResponseFormat!="xml" { return fmt.Errorf("operation %s: unsupported response_format",name) }
		if op.XMLRoot!="" && !validXMLRoot(op.XMLRoot) { return fmt.Errorf("operation %s: invalid xml_root",name) }
		if op.XMLRoot!="" && op.RequestFormat!="xml" { return fmt.Errorf("operation %s: xml_root requires request_format xml",name) }
		if op.QueryParameter!="" && (op.Effect!="read" || strings.TrimSpace(op.QueryParameter)!=op.QueryParameter) { return fmt.Errorf("operation %s: query_parameter is allowed only for read operations",name) }
		if op.QueryParameter!="" && len(op.QueryMapping)>0 { return fmt.Errorf("operation %s: use query_parameter or query_mapping, not both",name) }
		if len(op.QueryMapping)>0 && (len(op.RequestMapping)>0 || len(op.OptionalRequestMapping)>0) { return fmt.Errorf("operation %s: use query_mapping or request body mappings, not both",name) }
		if op.ResponseCollectionPath!="" && len(op.ResponseMapping)>0 { return fmt.Errorf("operation %s: use response_mapping or response_collection_path, not both",name) }
		for _,parameter:=range op.AllowedQueryParameters { if !validParameterName(parameter) { return fmt.Errorf("operation %s: invalid allowed query parameter",name) } }
		for target,source:=range op.QueryMapping { if !validParameterName(target) || !validFieldPath(source) { return fmt.Errorf("operation %s: invalid query_mapping",name) } }
		for target,source:=range op.RequestMapping { if !validFieldPath(target) || !validFieldPath(source) { return fmt.Errorf("operation %s: invalid request_mapping path",name) } }
		for target,source:=range op.OptionalRequestMapping { if !validFieldPath(target) || !validFieldPath(source) { return fmt.Errorf("operation %s: invalid optional_request_mapping path",name) }; if _,exists:=op.RequestMapping[target]; exists { return fmt.Errorf("operation %s: request mapping target %q is both required and optional",name,target) } }
		for target,source:=range op.ResponseMapping { if !validFieldPath(target) || !validFieldPath(source) { return fmt.Errorf("operation %s: invalid response_mapping path",name) } }
		for target,values:=range op.ResponseValueMappings {
			if !validFieldPath(target) || len(values)==0 { return fmt.Errorf("operation %s: response_value_mappings requires a valid target and non-empty values",name) }
			if _,mapped:=op.ResponseMapping[target]; !mapped { return fmt.Errorf("operation %s: response_value_mappings target %q must exist in response_mapping",name,target) }
			for source,value:=range values { if strings.TrimSpace(source)=="" || strings.TrimSpace(value)=="" { return fmt.Errorf("operation %s: response_value_mappings entries must be non-empty",name) } }
		}
		for target, metadata := range op.FieldMetadata {
			if !validDisplayFieldPath(target) { return fmt.Errorf("operation %s: field_metadata requires a valid target path", name) }
			if strings.TrimSpace(metadata.Label)=="" { return fmt.Errorf("operation %s: field_metadata %q requires label", name, target) }
			if metadata.Type!="string" && metadata.Type!="number" && metadata.Type!="integer" && metadata.Type!="boolean" && metadata.Type!="array" && metadata.Type!="object" { return fmt.Errorf("operation %s: field_metadata %q has unsupported type %q", name, target, metadata.Type) }
			if metadata.Placement!="" && metadata.Placement!="product_attribute" && metadata.Placement!="sku_spec" && metadata.Placement!="resource_attribute" { return fmt.Errorf("operation %s: field_metadata %q has invalid placement %q", name, target, metadata.Placement) }
			if metadata.Normalization!="" && metadata.Normalization!="enum" && metadata.Normalization!="region" && metadata.Normalization!="boolean" { return fmt.Errorf("operation %s: field_metadata %q has unsupported normalization %q", name, target, metadata.Normalization) }
			for raw, value := range metadata.Values {
				if strings.TrimSpace(raw)=="" || strings.TrimSpace(value.Label)=="" { return fmt.Errorf("operation %s: field_metadata %q values require non-empty raw keys and labels", name, target) }
			}
		}
		for target,values:=range op.FieldLabels {
			if !validDisplayFieldPath(target) || len(values)==0 { return fmt.Errorf("operation %s: field_labels requires a valid path and non-empty values",name) }
			for source,label:=range values { if strings.TrimSpace(source)=="" || strings.TrimSpace(label)=="" { return fmt.Errorf("operation %s: field_labels entries must be non-empty",name) } }
		}
		for _,target:=range op.ResponseUnixTimestampFields {
			if !validFieldPath(target) { return fmt.Errorf("operation %s: invalid response_unix_timestamp_fields path",name) }
			if _,mapped:=op.ResponseMapping[target]; !mapped { return fmt.Errorf("operation %s: response_unix_timestamp_fields target %q must exist in response_mapping",name,target) }
		}
		for target:=range op.ResponseDefaults { if !validFieldPath(target) { return fmt.Errorf("operation %s: invalid response_defaults path",name) } }
		for target,source:=range op.ResponseItemMapping { if !validFieldPath(target) || !validFieldPath(source) { return fmt.Errorf("operation %s: invalid response_item_mapping path",name) } }
		for target:=range op.ResponseItemDefaults { if !validFieldPath(target) { return fmt.Errorf("operation %s: invalid response_item_defaults path",name) } }
		for i, e := range op.ResponseEnrichments {
   prefix := fmt.Sprintf("operation %s response_enrichments %d", name, i)
   if e.Method != "GET" && e.Method != "POST" { return fmt.Errorf("%s: method must be GET or POST", prefix) }
   if err := validatePath(e.Path); err != nil { return fmt.Errorf("%s: %w", prefix, err) }
   profile := e.AuthProfile
   if profile == "" { profile = op.AuthProfile }
   auth, exists := c.AuthProfiles[profile]
   if profile != "" && !exists { return fmt.Errorf("%s: unknown auth_profile", prefix) }
   if auth.Type == "alibaba_rpc" && (e.RPCAction == "" || e.RPCVersion == "") { return fmt.Errorf("%s: RPC action and version required", prefix) }
   if auth.Type != "alibaba_rpc" && (e.RPCAction != "" || e.RPCVersion != "") { return fmt.Errorf("%s: RPC fields require alibaba_rpc", prefix) }
   if e.ForEach != "" {
    if !validFieldPath(e.ForEach) || len(e.ResponseMapping)==0 || e.TargetPath!="" || e.ResponseCollectionPath!="" { return fmt.Errorf("%s: invalid for_each mapping", prefix) }
   } else if !validFieldPath(e.TargetPath) || !validFieldPath(e.ResponseCollectionPath) || len(e.ResponseItemMapping)==0 { return fmt.Errorf("%s: collection and target_path required", prefix) }
   for key, path := range e.QueryMapping { if !validParameterName(key) || !validFieldPath(path) { return fmt.Errorf("%s: invalid query_mapping", prefix) } }
   for key := range e.QueryTemplates { if !validParameterName(key) { return fmt.Errorf("%s: invalid query_templates", prefix) }; if _, exists := e.QueryMapping[key]; exists { return fmt.Errorf("%s: duplicate query parameter", prefix) } }
   for target := range e.ResponseMapping { if !validFieldPath(target) { return fmt.Errorf("%s: invalid response_mapping target", prefix) } }
   for target := range e.ResponseDefaults { if !validFieldPath(target) { return fmt.Errorf("%s: invalid response_defaults target", prefix) } }
   for target, path := range e.ResponseItemMapping { if !validFieldPath(target) || !validFieldPath(path) { return fmt.Errorf("%s: invalid response_item_mapping", prefix) } }
  }
		if op.Pagination != nil {
			p := op.Pagination
			if op.Effect != "read" || (op.Method != "GET" && op.Method != "POST") { return fmt.Errorf("operation %s: pagination is allowed only for read GET/POST operations", name) }
			if op.ResponseCollectionPath == "" || p.ResponseCollectionPath != op.ResponseCollectionPath || len(op.ResponseItemMapping) == 0 { return fmt.Errorf("operation %s: pagination response_collection_path must match response_collection_path and have response_item_mapping", name) }
			if !validFieldPath(p.ResponseCollectionPath) || !validParameterName(p.RequestParameter) { return fmt.Errorf("operation %s: pagination requires a valid collection path and request_parameter", name) }
			if p.RequestLocation != "" && p.RequestLocation != "query" && p.RequestLocation != "body" { return fmt.Errorf("operation %s: pagination request_location must be query or body", name) }
			if p.RequestValueType != "" && p.RequestValueType != "string" && p.RequestValueType != "integer" { return fmt.Errorf("operation %s: pagination request_value_type must be string or integer", name) }
			if p.RequestLocation == "body" && (op.Method != "POST" || (op.RequestFormat != "json" && op.RequestFormat != "form")) { return fmt.Errorf("operation %s: body pagination requires POST with json or form request_format", name) }
			if p.RequestLocation == "body" {
				for _, target := range []string{p.RequestParameter, p.PageSizeParameter} {
					if target == "" { continue }
					for mapped := range op.RequestMapping { if pathsOverlap(mapped, target) { return fmt.Errorf("operation %s: body pagination parameter %q conflicts with request_mapping", name, target) } }
					for mapped := range op.OptionalRequestMapping { if pathsOverlap(mapped, target) { return fmt.Errorf("operation %s: body pagination parameter %q conflicts with optional_request_mapping", name, target) } }
				}
			}
			if _, exists := op.QueryMapping[p.RequestParameter]; exists && (p.RequestLocation == "" || p.RequestLocation == "query") { return fmt.Errorf("operation %s: pagination request_parameter conflicts with query_mapping", name) }
			if p.RequestLocation == "body" {
				for mapped := range op.RequestMapping { if pathsOverlap(mapped, p.RequestParameter) { return fmt.Errorf("operation %s: pagination request_parameter conflicts with request_mapping", name) } }
				for mapped := range op.OptionalRequestMapping { if pathsOverlap(mapped, p.RequestParameter) { return fmt.Errorf("operation %s: pagination request_parameter conflicts with optional_request_mapping", name) } }
			}
			if p.PageSizeParameter != "" && (!validParameterName(p.PageSizeParameter) || p.PageSizeParameter == p.RequestParameter) { return fmt.Errorf("operation %s: invalid pagination page_size_parameter", name) }
			if p.PageSizeParameter != "" {
				if _, exists := op.QueryMapping[p.PageSizeParameter]; exists && (p.RequestLocation == "" || p.RequestLocation == "query") { return fmt.Errorf("operation %s: pagination page_size_parameter conflicts with query_mapping", name) }
				if p.RequestLocation == "body" {
					for mapped := range op.RequestMapping { if pathsOverlap(mapped, p.PageSizeParameter) { return fmt.Errorf("operation %s: pagination page_size_parameter conflicts with request_mapping", name) } }
					for mapped := range op.OptionalRequestMapping { if pathsOverlap(mapped, p.PageSizeParameter) { return fmt.Errorf("operation %s: pagination page_size_parameter conflicts with optional_request_mapping", name) } }
				}
			}
			if p.PageSize < 1 || p.PageSize > 1000 || p.MaxPages < 1 || p.MaxPages > 1000 || p.MaxItems < 1 || p.MaxItems > 100000 || p.MaxTotalResponseBytes < 1 || p.MaxTotalResponseBytes > 128<<20 { return fmt.Errorf("operation %s: pagination page_size must be 1..1000, max_pages 1..1000, max_items 1..100000, max_total_response_bytes 1..128 MiB", name) }
			switch p.Strategy {
			case "next_token", "cursor":
				if !validFieldPath(p.NextTokenPath) || p.HasMorePath != "" { return fmt.Errorf("operation %s: next_token/cursor pagination requires next_token_path only", name) }
			case "page":
				if !validFieldPath(p.HasMorePath) || p.NextTokenPath != "" || p.Start < 1 { return fmt.Errorf("operation %s: page pagination requires has_more_path and start >= 1", name) }
			case "offset":
				if !validFieldPath(p.HasMorePath) || p.NextTokenPath != "" || p.Start < 0 { return fmt.Errorf("operation %s: offset pagination requires has_more_path and start >= 0", name) }
			default:
				return fmt.Errorf("operation %s: unsupported pagination strategy %q", name, p.Strategy)
			}
		}
		if op.SuccessResponse!=nil && (!validFieldPath(op.SuccessResponse.Path) || strings.TrimSpace(op.SuccessResponse.Equals)=="") { return fmt.Errorf("operation %s: success_response requires a valid path and non-empty equals",name) }
		if op.SuccessResponse!=nil && op.ResponseFormat!="" && op.ResponseFormat!="json" { return fmt.Errorf("operation %s: success_response requires JSON responses",name) }
		if op.ResponseCollectionPath!="" && (!validFieldPath(op.ResponseCollectionPath) || len(op.ResponseItemMapping)==0) { return fmt.Errorf("operation %s: response_collection_path requires a valid response_item_mapping",name) }
		if op.ResponseCollectionPath=="" && (len(op.ResponseItemMapping)>0 || op.ResponseCollectionName!="") { return fmt.Errorf("operation %s: response collection settings require response_collection_path",name) }
		if op.ResponseCollectionName!="" && !validFieldPath(op.ResponseCollectionName) { return fmt.Errorf("operation %s: invalid response_collection_name",name) }
		if op.AuthProfile!="" {
			auth:=c.AuthProfiles[op.AuthProfile]
			for _, parameter := range auth.Parameters {
				if parameter.Location=="form" && (op.RequestFormat!="form" || op.Method=="GET") { return fmt.Errorf("operation %s: custom form authentication requires a non-GET form request", name) }
				if parameter.Location=="body" && (op.RequestFormat!="json" || op.Method=="GET") { return fmt.Errorf("operation %s: custom body authentication requires a non-GET JSON request", name) }
				switch parameter.Location {
				case "header": for header := range op.HeaderMapping { if strings.EqualFold(header, parameter.Name) { return fmt.Errorf("operation %s: auth header %q conflicts with header_mapping", name, parameter.Name) } }
				case "query": if _, exists := op.QueryMapping[parameter.Name]; exists { return fmt.Errorf("operation %s: auth query %q conflicts with query_mapping", name, parameter.Name) }
				case "form", "body":
					for mapped := range op.RequestMapping { if pathsOverlap(mapped, parameter.Name) { return fmt.Errorf("operation %s: auth body field %q conflicts with request_mapping", name, parameter.Name) } }
					for mapped := range op.OptionalRequestMapping { if pathsOverlap(mapped, parameter.Name) { return fmt.Errorf("operation %s: auth body field %q conflicts with optional_request_mapping", name, parameter.Name) } }
				}
			}
			if auth.Type=="hmac" && auth.Signature!=nil {
				if auth.Signature.OutputLocation=="header" {
					for header := range op.HeaderMapping { if strings.EqualFold(header, auth.Signature.OutputName) { return fmt.Errorf("operation %s: HMAC output header conflicts with header_mapping", name) } }
					for _, parameter := range auth.Parameters { if parameter.Location=="header" && strings.EqualFold(parameter.Name, auth.Signature.OutputName) { return fmt.Errorf("operation %s: HMAC output header conflicts with auth parameter", name) } }
				}
				if auth.Signature.OutputLocation=="query" {
					if _, exists := op.QueryMapping[auth.Signature.OutputName]; exists { return fmt.Errorf("operation %s: HMAC output query conflicts with query_mapping", name) }
					for _, parameter := range auth.Parameters { if parameter.Location=="query" && parameter.Name==auth.Signature.OutputName { return fmt.Errorf("operation %s: HMAC output query conflicts with auth parameter", name) } }
				}
			}
			if auth.Type=="oauth2_client_credentials" { for _, parameter := range auth.Parameters { if parameter.Location=="header" && strings.EqualFold(parameter.Name, "Authorization") { return fmt.Errorf("operation %s: OAuth2 Authorization header is managed by the token provider", name) } } }
			if auth.Type=="alibaba_rpc" {
				if op.RPCAction=="" || op.RPCVersion=="" { return fmt.Errorf("operation %s: alibaba_rpc requires rpc_action and rpc_version",name) }
				if op.Method!="GET" && op.RequestFormat!="form" { return fmt.Errorf("operation %s: alibaba_rpc write operations require request_format form",name) }
				if op.RequestFormat!="" && op.RequestFormat!="form" { return fmt.Errorf("operation %s: alibaba_rpc only supports form requests",name) }
			} else if op.RPCAction!="" || op.RPCVersion!="" { return fmt.Errorf("operation %s: rpc_action and rpc_version require alibaba_rpc auth",name) }
			if auth.Type=="api_key" && auth.KeyLocation=="form" && (op.RequestFormat!="form" || op.Effect=="read") { return fmt.Errorf("operation %s: form API key requires a non-read operation with request_format form",name) }
			if auth.Type=="api_key" && auth.KeyLocation=="header" { for header:=range op.HeaderMapping { if strings.EqualFold(header,auth.KeyName) { return fmt.Errorf("operation %s: API key header conflicts with header_mapping",name) } } }
			if auth.Type=="api_key" && auth.KeyLocation=="query" { if _,exists:=op.QueryMapping[auth.KeyName]; exists { return fmt.Errorf("operation %s: API key query parameter conflicts with query_mapping",name) }; if op.Pagination != nil && (op.Pagination.RequestParameter == auth.KeyName || op.Pagination.PageSizeParameter == auth.KeyName) { return fmt.Errorf("operation %s: API key query parameter conflicts with pagination",name) } }
		}
		seen:=map[int]struct{}{}
		for _,status:=range op.SuccessStatus { if status<200 || status>299 { return fmt.Errorf("operation %s: invalid success status",name) }; seen[status]=struct{}{} }
		for _,status:=range op.DefinitiveFailureStatus { if status<400 || status>499 { return fmt.Errorf("operation %s: definitive failure status must be 4xx",name) }; if _,ok:=seen[status]; ok { return fmt.Errorf("operation %s: status appears in multiple classes",name) }; seen[status]=struct{}{} }
	}
	for name, definition := range c.Workflows {
  if definition.InputSchema != nil { if err:=ValidateInputSchemaDefinition(definition.InputSchema);err!=nil{return fmt.Errorf("composed workflow %s input_schema: %w",name,err)} }
		if !operationPattern.MatchString(name) { return fmt.Errorf("invalid composed workflow name %q", name) }
		if err := definition.Validate(); err != nil { return fmt.Errorf("composed workflow %s: %w", name, err) }
		for _, step := range definition.Steps {
			if step.Join != nil { continue }
			operation, exists := c.Operations[step.Operation]
			if !exists {
				return fmt.Errorf("composed workflow %s references unknown operation %q", name, step.Operation)
			}
			if (step.ForEach != "" || step.ForEachValues != nil) && operation.Effect != "read" {
				return fmt.Errorf("workflow %s step %s: for_each is only allowed for read operations", name, step.ID)
			}
			if step.OnError == "continue" && operation.Effect != "read" {
				return fmt.Errorf("composed workflow %s step %s: on_error continue is only allowed for read operations", name, step.ID)
			}
			if (step.Retry != nil || step.Poll != nil) && operation.Effect != "read" {
				return fmt.Errorf("composed workflow %s step %s: retry and poll are only allowed for read operations", name, step.ID)
			}
		}

	}
	return nil
}

func validatePath(value string) error {
	if !strings.HasPrefix(value,"/") || strings.HasPrefix(value,"//") || strings.ContainsAny(value,"\\?#") { return errors.New("path must be a safe absolute path relative to the API base URL") }
	for _,segment:=range strings.Split(value,"/") { if segment=="." || segment==".." { return errors.New("path traversal is not allowed") } }
	decoded,err:=url.PathUnescape(value)
	if err!=nil || strings.Contains(decoded,"\\") { return errors.New("invalid encoded path") }
	for _,segment:=range strings.Split(decoded,"/") { if segment=="." || segment==".." { return errors.New("encoded path traversal is not allowed") } }
	if path.Clean(value)!=value { return errors.New("path must be normalized") }
	return nil
}

func isLoopbackHost(host string) bool {
	if strings.EqualFold(host,"localhost") { return true }
	ip:=net.ParseIP(host)
	return ip!=nil && ip.IsLoopback()
}

func validDisplayFieldPath(value string) bool {
	if value=="" || strings.HasPrefix(value,".") || strings.HasSuffix(value,".") || strings.Contains(value,"..") { return false }
	for _,part:=range strings.Split(value,".") {
		if strings.HasSuffix(part,"[]") { part=strings.TrimSuffix(part,"[]") }
		if part=="" { return false }
		for _,r:=range part { if !(r>='a'&&r<='z') && !(r>='A'&&r<='Z') && !(r>='0'&&r<='9') && r!='_' && r!='-' { return false } }
	}
	return true
}

func pathsOverlap(a, b string) bool {
	return a == b || strings.HasPrefix(a, b+".") || strings.HasPrefix(b, a+".")
}

func validFieldPath(value string) bool {
	if value=="" || strings.HasPrefix(value,".") || strings.HasSuffix(value,".") || strings.Contains(value,"..") { return false }
	for _,r:=range value { if !(r>='a'&&r<='z') && !(r>='A'&&r<='Z') && !(r>='0'&&r<='9') && r!='_' && r!='-' && r!='.' { return false } }
	return true
}

func validatePathParameters(pathValue string, mappings map[string]string) error {
	used := map[string]struct{}{}
	for i := 0; i < len(pathValue); {
		if pathValue[i] == '}' { return errors.New("unmatched path parameter closing brace") }
		if pathValue[i] != '{' { i++; continue }
		end := strings.IndexByte(pathValue[i+1:], '}')
		if end < 0 { return errors.New("unterminated path parameter") }
		end += i + 1
		name := pathValue[i+1:end]
		if !validPathParameterName(name) { return fmt.Errorf("invalid path parameter name %q", name) }
		if _, ok := mappings[name]; !ok { return fmt.Errorf("path parameter %q has no path_parameters mapping", name) }
		used[name] = struct{}{}
		i = end + 1
	}
	for name, source := range mappings {
		if !validPathParameterName(name) || !validFieldPath(source) { return fmt.Errorf("invalid path_parameters mapping %q", name) }
		if _, ok := used[name]; !ok { return fmt.Errorf("path_parameters mapping %q is not used by path", name) }
	}
	return nil
}

func validPathParameterName(value string) bool {
	if value == "" || !((value[0] >= 'a' && value[0] <= 'z') || (value[0] >= 'A' && value[0] <= 'Z') || value[0] == '_') { return false }
	for _, r := range value[1:] { if !(r >= 'a' && r <= 'z') && !(r >= 'A' && r <= 'Z') && !(r >= '0' && r <= '9') && r != '_' { return false } }
	return true
}

func validParameterName(value string) bool {
	if strings.TrimSpace(value)=="" || strings.ContainsAny(value,"&=?#\r\n") { return false }
	return true
}

func validAuthParameterHeader(value string) bool {
	if strings.EqualFold(value, "Authorization") { return true }
	return validHeaderName(value)
}

func validHeaderName(value string) bool {
	if value=="" { return false }
	switch strings.ToLower(value) {
	case "host", "content-length", "transfer-encoding", "connection", "proxy-authorization", "proxy-authenticate", "trailer", "te", "upgrade", "authorization", "accept", "content-type", "cookie", "set-cookie":
		return false
	}
	for _,r:=range value { if !(r>='a'&&r<='z') && !(r>='A'&&r<='Z') && !(r>='0'&&r<='9') && !strings.ContainsRune("!#$%&'*+-.^_`|~",r) { return false } }
	return true
}

func validXMLRoot(value string) bool {
	if value=="" { return false }
	for i,r:=range value { if !(r=='_' || r>='A'&&r<='Z' || r>='a'&&r<='z' || i>0&&(r>='0'&&r<='9'||r=='-'||r=='.')) { return false } }
	return true
}
