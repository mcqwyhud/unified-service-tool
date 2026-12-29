package providerhttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"

	"github.com/mcqwyhud/unified-service-tool/internal/providerconfig"
	"github.com/mcqwyhud/unified-service-tool/internal/providerruntime"
	"github.com/mcqwyhud/unified-service-tool/internal/operations"
	"github.com/mcqwyhud/unified-service-tool/internal/workflow"
)

// Provider executes configured HTTP operations and declarative workflows.
type Provider struct {
	config providerconfig.Config
	runtime *providerruntime.Runtime
	cacheDir string
}

type Options struct { CacheDir string }

func New(config providerconfig.Config, runtime *providerruntime.Runtime, options ...Options) (*Provider,error) {
	if err:=config.Validate(); err!=nil { return nil,err }
	if runtime==nil { runtime=providerruntime.New(nil) }
	provider:=&Provider{config:config,runtime:runtime}
	if len(options)>0 { provider.cacheDir=options[0].CacheDir }
	return provider,nil
}
func (p *Provider) ID() string { return p.config.Provider.ID }

// WorkflowSchema returns the declared input contract for a configured read operation.
// A same-named composed workflow takes precedence over the single-operation schema.
func (p *Provider) WorkflowSchema(operationName string) (json.RawMessage, error) {
	if _, exists := p.config.Workflows[operationName]; exists {
		return p.ComposedWorkflowSchema(operationName)
	}
	operation, ok := p.config.Operations[operationName]
	if !ok { return nil, fmt.Errorf("provider %s does not define workflow %q", p.ID(), operationName) }
	if operation.InputSchema == nil { return json.RawMessage("null"), nil }
	encoded, err := json.Marshal(operation.InputSchema)
	if err != nil { return nil, fmt.Errorf("encode workflow input schema: %w", err) }
	return json.RawMessage(encoded), nil
}

// OperationEffect reports the configured side-effect class without making a network call.
func (p *Provider) OperationEffect(operationName string) (string, error) {
	operation, ok := p.config.Operations[operationName]
	if !ok { return "", fmt.Errorf("provider %s does not define operation %q", p.ID(), operationName) }
	return operation.Effect, nil
}

// RunOperation executes one configured API operation for the generic workflow engine.
// Authorization is performed by the workflow caller before this method is invoked.
func (p *Provider) RunOperation(ctx context.Context, operationName string, input json.RawMessage) (json.RawMessage, error) {
	operation, ok := p.config.Operations[operationName]
	if !ok { return nil, fmt.Errorf("provider %s does not define operation %q", p.ID(), operationName) }
	var inputValue any = map[string]any{}
	if len(input) > 0 {
		if err := json.Unmarshal(input, &inputValue); err != nil { return nil, fmt.Errorf("decode operation %s input: %w", operationName, err) }
	}
	if err := providerconfig.ValidateInput(operation.InputSchema, inputValue); err != nil {
		return nil, fmt.Errorf("validate operation %s input: %w", operationName, err)
	}
	source := map[string]any{"input": inputValue}
	query, err := queryParameters(operation, source)
	if err != nil { return nil, err }
	pathValues, err := pathParameters(operation, source)
	if err != nil { return nil, err }
	headers, err := headerParameters(operation, source)
	if err != nil { return nil, err }
	var payload any
	if operation.QueryParameter != "" || operation.BodyFile != "" || len(operation.RequestMapping) > 0 || len(operation.OptionalRequestMapping) > 0 {
		payload, err = requestPayloadWithConfig(p.config, operation, source)
		if err != nil { return nil, err }
	}
	var response providerruntime.Response
	if operation.Pagination != nil {
		response, err = p.runPaginated(ctx, operationName, operation, payload, query, pathValues, headers)
	} else {
		response, err = p.runtime.DoWithOptions(ctx, p.config, operationName, payload, providerruntime.RequestOptions{Query: query, Path: pathValues, Headers: headers})
	}
	if err != nil {
		if operation.Effect != "read" && errors.Is(err, providerruntime.ErrDefinitiveRejection) {
			return nil, fmt.Errorf("%w: %v", operations.ErrProviderRejected, err)
		}
		return nil, err
	}
	body, err := normalizeResponse(operation, response.Body, operation.Effect == "read")
	if err != nil {
		if operation.Effect != "read" { return nil, fmt.Errorf("%w: map operation %s response: %v", providerruntime.ErrResultUnknown, operationName, err) }
		return nil, fmt.Errorf("map operation %s response: %w", operationName, err)
	}
	if len(operation.ResponseEnrichments) > 0 {
  body, err = p.enrichResponse(ctx, operation, inputValue, body)
  if err != nil { return nil, fmt.Errorf("enrich operation %s: %w", operationName, err) }
 }
 return json.RawMessage(body), nil
}

// renderOperationOutput applies the operation's final YAML output expression only
// at public single-operation boundaries. Composed workflow steps keep the mapped
// intermediate response so their own output expressions can combine and reshape it.
func renderOperationOutput(operation providerconfig.Operation, input, response json.RawMessage) (json.RawMessage, error) {
	if operation.Output == nil { return response, nil }
	var inputValue any = map[string]any{}
	if len(input) > 0 && string(input) != "null" {
		if err := json.Unmarshal(input, &inputValue); err != nil { return nil, fmt.Errorf("decode operation output input: %w", err) }
	}
	var responseValue any
	if len(response) > 0 {
		if err := json.Unmarshal(response, &responseValue); err != nil { return nil, fmt.Errorf("decode mapped operation response: %w", err) }
	}
	rendered, err := workflow.RenderOutput(operation.Output, map[string]any{"input": inputValue, "response": responseValue})
	if err != nil { return nil, fmt.Errorf("render operation output: %w", err) }
	encoded, err := json.Marshal(rendered)
	if err != nil { return nil, fmt.Errorf("encode operation output: %w", err) }
	return encoded, nil
}
// ComposedWorkflowSchema returns the input contract for a named workflow.
func (p *Provider) ComposedWorkflowSchema(name string)(json.RawMessage,error) {
 d,ok:=p.config.Workflows[name];if !ok{return nil,fmt.Errorf("unknown composed workflow %q",name)}
 if d.InputSchema==nil{return json.RawMessage("null"),nil}
 return json.Marshal(d.InputSchema)
}
func validateComposedInput(d workflow.Definition,input json.RawMessage) error {
 if len(input)==0 {input=json.RawMessage("{}")}
 var value any
 if err:=json.Unmarshal(input,&value);err!=nil{return fmt.Errorf("decode workflow input: %w",err)}
 return providerconfig.ValidateInput(d.InputSchema,value)
}
func (p *Provider) CallComposedWorkflow(ctx context.Context,name string,input json.RawMessage)(json.RawMessage,error) {
 d,ok:=p.config.Workflows[name];if !ok{return nil,fmt.Errorf("unknown composed workflow %q",name)}
 if err:=validateComposedInput(d,input);err!=nil{return nil,err}
 for _, step := range d.Steps {
  if step.Join != nil { continue }
  operation, exists := p.config.Operations[step.Operation]
  if !exists { return nil, fmt.Errorf("workflow %q references unknown operation %q", name, step.Operation) }
  if operation.Effect != "read" { return nil, fmt.Errorf("provider.workflow only allows read operations; %q has effect %q", step.Operation, operation.Effect) }
 }
 result,err:=workflow.Execute(ctx,d,input,p,workflow.Options{});if err!=nil{return nil,err}
 encoded,err:=json.Marshal(result.Output);if err!=nil{return nil,err}
 return encoded,nil
}
func (p *Provider) ValidateComposedWorkflow(name string,input json.RawMessage) error {
 return p.validateComposed(name,input,false)
}
func (p *Provider) ValidateDestructiveComposedWorkflow(name string,input json.RawMessage) error {
 return p.validateComposed(name,input,true)
}
func (p *Provider) validateComposed(name string,input json.RawMessage,destructive bool) error {
 d,ok:=p.config.Workflows[name];if !ok{return fmt.Errorf("unknown composed workflow %q",name)}
 if err:=validateComposedInput(d,input);err!=nil{return err}
 if err:=d.Validate();err!=nil{return err}
 writes,destructions:=0,0
 for _,step:=range d.Steps {
  if step.Join != nil { continue }
  op,ok:=p.config.Operations[step.Operation];if !ok{return fmt.Errorf("unknown operation %q",step.Operation)}
  if op.Effect=="destructive" {destructions++;if !destructive{return fmt.Errorf("workflow %q contains destructive operation %q",name,step.Operation)}}
  if op.Effect=="write" {writes++}
  if op.Effect!="read" && (step.Retry!=nil || step.Poll!=nil || step.ForEach!="" || step.OnError=="continue") {return fmt.Errorf("workflow step %q cannot retry, poll, repeat or ignore a write",step.ID)}
 }
 if destructive && destructions==0{return fmt.Errorf("workflow %q has no destructive operation",name)}
 if !destructive && writes==0{return fmt.Errorf("workflow %q has no write operation",name)}
 return nil
}
func (p *Provider) ExecuteComposedWorkflow(ctx context.Context,name string,input json.RawMessage)(json.RawMessage,error) {
 return p.executeComposed(ctx,name,input,false)
}
func (p *Provider) ExecuteDestructiveComposedWorkflow(ctx context.Context,name string,input json.RawMessage)(json.RawMessage,error) {
 return p.executeComposed(ctx,name,input,true)
}
func (p *Provider) executeComposed(ctx context.Context,name string,input json.RawMessage,destructive bool)(json.RawMessage,error) {
 if err:=p.validateComposed(name,input,destructive);err!=nil{return nil,err}
 result,err:=workflow.Execute(ctx,p.config.Workflows[name],input,p,workflow.Options{Authorize:func(op,effect string)error{
  if effect=="read" || effect=="write" || (destructive && effect=="destructive"){return nil}
  return fmt.Errorf("operation %q with effect %q is not authorized",op,effect)
 }})
 if err!=nil{return nil,err}
 if !result.WriteStarted{return nil,&workflow.ExecutionError{Err:errors.New("workflow completed without a write")}}
 return json.Marshal(result.Output)
}

// CallWorkflow executes a configured read operation or, when a same-named
// composed workflow exists, executes that provider-defined read workflow.
// This keeps the public provider.call contract stable while allowing providers
// to expand discovery internally without teaching callers provider-specific logic.
func (p *Provider) CallWorkflow(ctx context.Context, operationName string, input json.RawMessage) (json.RawMessage,error) {
 op,ok:=p.config.Operations[operationName]
 if !ok { return nil,fmt.Errorf("provider %s does not define workflow %q",p.ID(),operationName) }
 if op.Effect!="read" { return nil,fmt.Errorf("provider.call requires a read operation: %s",operationName) }
 values:=map[string]any{}
 if len(input)>0 && string(input)!="null" { if err:=json.Unmarshal(input,&values); err!=nil {return nil,err} }
 if values==nil { values=map[string]any{} }
 mode:=operations.CacheBypass
 if raw,ok:=values["cache"];ok {
  encoded,err:=json.Marshal(raw); if err!=nil{return nil,err}
  var policy operations.CachePolicy
  if err=json.Unmarshal(encoded,&policy);err!=nil{return nil,err}
  if policy.Mode!="" {mode=policy.Mode}
  delete(values,"cache")
 }
 if mode!=operations.CachePrefer && mode!=operations.CacheRefresh && mode!=operations.CacheBypass {return nil,fmt.Errorf("unsupported cache mode %q",mode)}
 cacheNamespace := "workflow-" + operationName
 if _, composed := p.config.Workflows[operationName]; composed { cacheNamespace = "composed-" + operationName }
 key,err:=cacheKey(cacheNamespace,values);if err!=nil{return nil,err}
 if mode==operations.CachePrefer {
  var cached json.RawMessage
  if ok,err:=p.readCache(key,cacheNamespace,&cached);err!=nil{return nil,err}else if ok{return cached,nil}
 }
 encoded,err:=json.Marshal(values);if err!=nil{return nil,err}
 var result json.RawMessage
 if _, composed := p.config.Workflows[operationName]; composed {
  result,err=p.CallComposedWorkflow(ctx,operationName,encoded)
 } else {
  result,err=p.RunOperation(ctx,operationName,encoded)
  if err == nil { result,err=renderOperationOutput(op,encoded,result) }
 }
 if err!=nil{return nil,err}
 if mode!=operations.CacheBypass { if err:=p.writeCache(key,cacheNamespace,values,result);err!=nil{return nil,fmt.Errorf("save workflow cache: %w",err)} }
 return result,nil
}

// ValidateWorkflow checks a configured write operation and renders its request locally
// without sending an HTTP request. It runs before the idempotency record is submitted.
func (p *Provider) ValidateWorkflow(operationName string, input json.RawMessage) error { return p.validateEffect(operationName,input,"write") }
func (p *Provider) ValidateDestructiveWorkflow(operationName string,input json.RawMessage) error { return p.validateEffect(operationName,input,"destructive") }
func (p *Provider) validateEffect(operationName string,input json.RawMessage,effect string) error {
	operation, ok := p.config.Operations[operationName]
	if !ok { return fmt.Errorf("provider %s does not define workflow %q", p.ID(), operationName) }
	if operation.Effect != effect {
		return fmt.Errorf("generic workflow execution effect mismatch for %q: %q", operationName, operation.Effect)
	}
	var inputValue any = map[string]any{}
	if len(input) > 0 && string(input) != "null" {
		if err := json.Unmarshal(input, &inputValue); err != nil { return fmt.Errorf("decode workflow input: %w", err) }
	}
	if err := providerconfig.ValidateInput(operation.InputSchema, inputValue); err != nil {
		return fmt.Errorf("validate workflow %s input: %w", operationName, err)
	}
	source := map[string]any{"input": inputValue}
	if _, err := queryParameters(operation, source); err != nil { return err }
	if _, err := pathParameters(operation, source); err != nil { return err }
	if _, err := headerParameters(operation, source); err != nil { return err }
	if operation.BodyFile != "" || len(operation.RequestMapping) > 0 || len(operation.OptionalRequestMapping) > 0 {
		if _, err := requestPayloadWithConfig(p.config, operation, source); err != nil { return err }
	}
	return nil
}

// ExecuteWorkflow executes a configured, non-destructive write operation.
// It deliberately does not execute "destructive" workflows; those remain behind
// dedicated lifecycle tools with resource identity checks.
func (p *Provider) ExecuteWorkflow(ctx context.Context, operationName string, input json.RawMessage) (json.RawMessage,error) { return p.executeEffect(ctx,operationName,input,"write") }
func (p *Provider) ExecuteDestructiveWorkflow(ctx context.Context,operationName string,input json.RawMessage)(json.RawMessage,error) { return p.executeEffect(ctx,operationName,input,"destructive") }
func (p *Provider) executeEffect(ctx context.Context, operationName string, input json.RawMessage, effect string) (json.RawMessage,error) {
 if err:=p.validateEffect(operationName,input,effect);err!=nil{return nil,err}
 operation:=p.config.Operations[operationName]
 result,err:=p.RunOperation(ctx,operationName,input)
 if err!=nil{return nil,err}
 return renderOperationOutput(operation,input,result)
}


func (p *Provider) runPaginated(ctx context.Context, operationName string, operation providerconfig.Operation, payload any, baseQuery, pathValues, headers map[string]string) (providerruntime.Response, error) {
	policy := operation.Pagination
	var first providerruntime.Response
	var aggregate []any
	var totalResponseBytes int64
	var nextToken string
	seenTokens := map[string]bool{}
	for page := 0; page < policy.MaxPages; page++ {
		if err := ctx.Err(); err != nil { return providerruntime.Response{}, err }
		query := make(map[string]string, len(baseQuery)+2)
		for key, value := range baseQuery { query[key] = value }
		pagePayload := payload
		requestLocation := policy.RequestLocation
		if requestLocation == "" { requestLocation = "query" }
		setParameter := func(name, value string) error {
			if requestLocation == "query" { query[name] = value; return nil }
			encoded, err := json.Marshal(pagePayload); if err != nil { return err }
			object := map[string]any{}
			if pagePayload != nil { if err := json.Unmarshal(encoded, &object); err != nil { return fmt.Errorf("body pagination requires an object request payload: %w", err) } }
			if requestLocation == "body" && policy.RequestValueType == "integer" {
				integer, parseErr := strconv.Atoi(value)
				if parseErr != nil { return fmt.Errorf("pagination request value %q is not an integer", value) }
				object[name] = integer
			} else {
				object[name] = value
			}
			pagePayload = object
			return nil
		}
		if requestLocation == "body" {
			encoded, err := json.Marshal(payload); if err != nil { return providerruntime.Response{}, err }
			object := map[string]any{}
			if payload != nil { if err := json.Unmarshal(encoded, &object); err != nil { return providerruntime.Response{}, fmt.Errorf("body pagination requires an object request payload: %w", err) } }
			delete(object, policy.RequestParameter)
			if policy.PageSizeParameter != "" { object[policy.PageSizeParameter] = policy.PageSize }
			pagePayload = object
		}
		if policy.PageSizeParameter != "" && requestLocation == "query" { query[policy.PageSizeParameter] = strconv.Itoa(policy.PageSize) }
		var pageValue string
		switch policy.Strategy {
		case "next_token", "cursor", "next_link":
			if page > 0 { pageValue = nextToken }
		case "page":
			pageValue = strconv.Itoa(policy.Start + page)
		case "offset":
			pageValue = strconv.Itoa(policy.Start + page*policy.PageSize)
		}
		if pageValue != "" { if err := setParameter(policy.RequestParameter, pageValue); err != nil { return providerruntime.Response{}, err } }
		response, err := p.runtime.DoWithOptions(ctx, p.config, operationName, pagePayload, providerruntime.RequestOptions{Query: query, Path: pathValues, Headers: headers})
		if err != nil { return providerruntime.Response{}, fmt.Errorf("pagination page %d: %w", page+1, err) }
		totalResponseBytes += int64(len(response.Body))
		if totalResponseBytes > policy.MaxTotalResponseBytes { return providerruntime.Response{}, fmt.Errorf("pagination exceeded max_total_response_bytes (%d)", policy.MaxTotalResponseBytes) }
		var decoded map[string]any
		if err := json.Unmarshal(response.Body, &decoded); err != nil { return providerruntime.Response{}, fmt.Errorf("pagination page %d: response must be a JSON object: %w", page+1, err) }
		value, ok := getPath(decoded, policy.ResponseCollectionPath)
		if !ok { return providerruntime.Response{}, fmt.Errorf("pagination page %d: collection path %q is missing", page+1, policy.ResponseCollectionPath) }
		items, ok := value.([]any)
		if !ok { return providerruntime.Response{}, fmt.Errorf("pagination page %d: collection path %q is not an array", page+1, policy.ResponseCollectionPath) }
		if len(aggregate)+len(items) > policy.MaxItems { return providerruntime.Response{}, fmt.Errorf("pagination exceeded max_items (%d)", policy.MaxItems) }
		aggregate = append(aggregate, items...)
		if page == 0 { first = response }
		hasMore := false
		switch policy.Strategy {
		case "next_token", "cursor":
			tokenValue, exists := getPath(decoded, policy.NextTokenPath)
			if exists && tokenValue != nil && fmt.Sprint(tokenValue) != "" {
				switch tokenValue.(type) { case map[string]any, []any, bool: return providerruntime.Response{}, fmt.Errorf("pagination next token at %q must be a non-empty scalar", policy.NextTokenPath) }
				nextToken = fmt.Sprint(tokenValue)
				if seenTokens[nextToken] { return providerruntime.Response{}, fmt.Errorf("pagination repeated token at %q", policy.NextTokenPath) }
				seenTokens[nextToken] = true
				hasMore = true
			}
		case "next_link":
			linkValue, exists := getPath(decoded, policy.NextLinkPath)
			if exists && linkValue != nil && fmt.Sprint(linkValue) != "" {
				link, ok := linkValue.(string)
				if !ok { return providerruntime.Response{}, fmt.Errorf("pagination next link at %q must be a string", policy.NextLinkPath) }
				parsed, err := url.Parse(link)
				if err != nil { return providerruntime.Response{}, fmt.Errorf("pagination next link at %q is invalid: %w", policy.NextLinkPath, err) }
				nextToken = parsed.Query().Get(policy.RequestParameter)
				if nextToken == "" { return providerruntime.Response{}, fmt.Errorf("pagination next link at %q does not contain query parameter %q", policy.NextLinkPath, policy.RequestParameter) }
				if seenTokens[nextToken] { return providerruntime.Response{}, fmt.Errorf("pagination repeated cursor in next link at %q", policy.NextLinkPath) }
				seenTokens[nextToken] = true
				hasMore = true
			}
		case "page", "offset":
			flag, exists := getPath(decoded, policy.HasMorePath)
			if !exists { return providerruntime.Response{}, fmt.Errorf("pagination has_more_path %q is missing", policy.HasMorePath) }
			var valid bool
			hasMore, valid = flag.(bool)
			if !valid { return providerruntime.Response{}, fmt.Errorf("pagination has_more_path %q must be boolean", policy.HasMorePath) }
		}
		if !hasMore {
			if err := setPath(decoded, policy.ResponseCollectionPath, aggregate); err != nil { return providerruntime.Response{}, err }
			encoded, err := json.Marshal(decoded); if err != nil { return providerruntime.Response{}, err }
			first.Body = encoded
			return first, nil
		}
		if page+1 == policy.MaxPages { return providerruntime.Response{}, fmt.Errorf("pagination reached max_pages (%d) while more results remain", policy.MaxPages) }
	}
	return providerruntime.Response{}, errors.New("pagination terminated unexpectedly")
}
