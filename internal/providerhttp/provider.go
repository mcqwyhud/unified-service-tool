package providerhttp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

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

// WorkflowSchema returns the declared input contract for a configured operation.
// A JSON null result means the provider has no declared schema (legacy workflow).
func (p *Provider) WorkflowSchema(operationName string) (json.RawMessage, error) {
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

// CallComposedWorkflow runs a named declarative workflow. This generic public path
// is read-only; writes require a dedicated business service with its own validation.
func (p *Provider) CallComposedWorkflow(ctx context.Context, name string, input json.RawMessage) (json.RawMessage, error) {
	definition, ok := p.config.Workflows[name]
	if !ok { return nil, fmt.Errorf("provider %s does not define composed workflow %q", p.ID(), name) }
	result, err := workflow.Execute(ctx, definition, input, p, workflow.Options{})
	if err != nil { return nil, err }
	encoded, err := json.Marshal(result.Output)
	if err != nil { return nil, fmt.Errorf("encode composed workflow output: %w", err) }
	return encoded, nil
}

// ValidateComposedWorkflow checks that a generic write workflow has exactly one
// non-destructive write step. Operation names have no special meaning.
func (p *Provider) ValidateComposedWorkflow(name string, input json.RawMessage) error {
	definition, ok := p.config.Workflows[name]
	if !ok { return fmt.Errorf("provider %s does not define composed workflow %q", p.ID(), name) }
	if len(input) > 0 && !json.Valid(input) { return errors.New("composed workflow input must be valid JSON") }
	if err := definition.Validate(); err != nil { return err }
	writeSteps := 0
	for _, step := range definition.Steps {
		operation, exists := p.config.Operations[step.Operation]
		if !exists { return fmt.Errorf("composed workflow %s references unknown operation %q", name, step.Operation) }
		if operation.Effect == "destructive" { return fmt.Errorf("composed workflow %s cannot invoke destructive operation %q", name, step.Operation) }
		if operation.Effect == "write" {
			writeSteps++
			if step.Retry != nil || step.Poll != nil { return fmt.Errorf("composed workflow step %s cannot retry or poll a write operation", step.ID) }
		}
	}
	if writeSteps != 1 { return fmt.Errorf("composed workflow %s must contain exactly one write operation", name) }
	return nil
}

// ExecuteComposedWorkflow runs one generic non-destructive write under
// durable idempotency in the application service.
func (p *Provider) ExecuteComposedWorkflow(ctx context.Context, name string, input json.RawMessage) (json.RawMessage, error) {
	if err := p.ValidateComposedWorkflow(name, input); err != nil { return nil, err }
	definition := p.config.Workflows[name]
	result, err := workflow.Execute(ctx, definition, input, p, workflow.Options{Authorize: func(operation, effect string) error {
		if effect == "read" { return nil }
		if effect == "write" { return nil }
		return fmt.Errorf("composed workflow cannot execute operation %q with effect %q", operation, effect)
	}})
	if err != nil { return nil, err }
	if !result.WriteStarted {
		return nil, &workflow.ExecutionError{Err: errors.New("composed workflow completed without executing its write operation")}
	}
	encoded, err := json.Marshal(result.Output)
	if err != nil { return nil, fmt.Errorf("encode composed workflow output: %w", err) }
	return encoded, nil
}

// CallWorkflow executes a read operation, optionally using the persistent cache.
func (p *Provider) CallWorkflow(ctx context.Context, operationName string, input json.RawMessage) (json.RawMessage,error) {
 op,ok:=p.config.Operations[operationName]
 if !ok { return nil,fmt.Errorf("provider %s does not define operation %q",p.ID(),operationName) }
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
 key,err:=cacheKey("workflow-"+operationName,values);if err!=nil{return nil,err}
 if mode==operations.CachePrefer {
  var cached json.RawMessage
  if ok,err:=p.readCache(key,"workflow-"+operationName,&cached);err!=nil{return nil,err}else if ok{return cached,nil}
 }
 encoded,err:=json.Marshal(values);if err!=nil{return nil,err}
 result,err:=p.RunOperation(ctx,operationName,encoded);if err!=nil{return nil,err}
 if mode!=operations.CacheBypass { if err:=p.writeCache(key,"workflow-"+operationName,values,result);err!=nil{return nil,fmt.Errorf("save workflow cache: %w",err)} }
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
func (p *Provider) executeEffect(ctx context.Context,operationName string,input json.RawMessage,effect string)(json.RawMessage,error) {
	operation, ok := p.config.Operations[operationName]
	if !ok { return nil, fmt.Errorf("provider %s does not define workflow %q", p.ID(), operationName) }
	if operation.Effect != effect {
		return nil, fmt.Errorf("generic workflow execution effect mismatch for %q: %q", operationName, operation.Effect)
	}
	var inputValue any = map[string]any{}
	if len(input) > 0 && string(input) != "null" {
		if err := json.Unmarshal(input, &inputValue); err != nil { return nil, fmt.Errorf("decode workflow input: %w", err) }
	}
	if err := providerconfig.ValidateInput(operation.InputSchema, inputValue); err != nil {
		return nil, fmt.Errorf("validate workflow %s input: %w", operationName, err)
	}
	source := map[string]any{"input": inputValue}
	query, err := queryParameters(operation, source)
	if err != nil { return nil, err }
	pathValues, err := pathParameters(operation, source)
	if err != nil { return nil, err }
	headers, err := headerParameters(operation, source)
	if err != nil { return nil, err }
	var payload any
	if operation.BodyFile != "" || len(operation.RequestMapping) > 0 || len(operation.OptionalRequestMapping) > 0 {
		payload, err = requestPayloadWithConfig(p.config, operation, source)
		if err != nil { return nil, err }
	}
	response, err := p.runtime.DoWithOptions(ctx, p.config, operationName, payload, providerruntime.RequestOptions{Query: query, Path: pathValues, Headers: headers})
	if err != nil {
		if errors.Is(err, providerruntime.ErrDefinitiveRejection) {
			return nil, fmt.Errorf("%w: %v", operations.ErrProviderRejected, err)
		}
		return nil, err
	}
	body, err := normalizeResponse(operation, response.Body, false)
	if err != nil { return nil, fmt.Errorf("%w: map workflow %s response: %v", providerruntime.ErrResultUnknown, operationName, err) }
	return json.RawMessage(body), nil
}

