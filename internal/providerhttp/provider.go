package providerhttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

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
	response, err := p.runtime.DoWithOptions(ctx, p.config, operationName, payload, providerruntime.RequestOptions{Query: query, Path: pathValues, Headers: headers})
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
  operation, exists := p.config.Operations[step.Operation]
  if !exists { return nil, fmt.Errorf("workflow %q references unknown operation %q", name, step.Operation) }
  if operation.Effect != "read" { return nil, fmt.Errorf("provider.workflow only allows read operations; %q has effect %q", step.Operation, operation.Effect) }
 }
 result,err:=workflow.Execute(ctx,d,input,p,workflow.Options{});if err!=nil{return nil,err}
 return json.Marshal(result.Output)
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
 return p.RunOperation(ctx,operationName,input)
}
