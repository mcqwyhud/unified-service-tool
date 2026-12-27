package operations

import (
 "context"
 "crypto/sha256"
 "encoding/hex"
 "encoding/json"
 "errors"
 "fmt"
 "strings"
 "time"
 "github.com/mcqwyhud/unified-service-tool/internal/workflow"
)

var (
 ErrDuplicateProvider = errors.New("duplicate provider id")
 ErrIdempotencyConflict = errors.New("idempotency key reused with a different request")
)

// Service is the shared application service behind CLI and future tool adapters.
type Service struct {
	providers []Provider
	store IdempotencyStore
}

// NewService uses an in-memory store and is intended for tests and ephemeral development.
// Production callers must use NewServiceWithStore with a shared SQLiteStore.
func NewService(providers ...Provider) (*Service, error) {
	return NewServiceWithStore(newMemoryStore(), providers...)
}

func NewServiceWithStore(store IdempotencyStore, providers ...Provider) (*Service, error) {
	if store == nil { return nil, errors.New("idempotency store is required") }
	seen := make(map[string]struct{}, len(providers))
	for _, provider := range providers {
		if provider == nil || strings.TrimSpace(provider.ID()) == "" {
			return nil, errors.New("provider and provider id are required")
		}
		if _, exists := seen[provider.ID()]; exists {
			return nil, fmt.Errorf("%w: %s", ErrDuplicateProvider, provider.ID())
		}
		seen[provider.ID()] = struct{}{}
	}
	return &Service{providers:append([]Provider(nil),providers...),store:store},nil
}

// CallWorkflow invokes a provider-declared read operation.
// WorkflowSchema returns the declared input schema for one provider operation.
func (s *Service) WorkflowSchema(providerID, operationName string) (json.RawMessage, error) {
	if strings.TrimSpace(providerID) == "" || strings.TrimSpace(operationName) == "" {
		return nil, errors.New("provider_id and operation are required")
	}
	for _, candidate := range s.providers {
		if candidate.ID() != providerID { continue }
		provider, ok := candidate.(WorkflowSchemaProvider)
		if !ok { return nil, fmt.Errorf("provider %q does not expose workflow schemas", providerID) }
		return provider.WorkflowSchema(operationName)
	}
	return nil, fmt.Errorf("provider %q is not configured", providerID)
}

func (s *Service) CallWorkflow(ctx context.Context, providerID, operationName string, input json.RawMessage) (json.RawMessage, error) {
	if strings.TrimSpace(providerID) == "" || strings.TrimSpace(operationName) == "" {
		return nil, errors.New("provider_id and operation are required")
	}
	for _, candidate := range s.providers {
		if candidate.ID() != providerID { continue }
		caller, ok := candidate.(WorkflowCaller)
		if !ok { return nil, fmt.Errorf("provider %q does not support generic workflow calls", providerID) }
		return caller.CallWorkflow(ctx, operationName, input)
	}
	return nil, fmt.Errorf("provider %q is not configured", providerID)
}

// CallComposedWorkflow executes a provider-declared multi-step workflow through the
// generic read-only entry point. Write workflows are rejected by the engine unless a
// the caller supplies an authorization policy.
func (s *Service) CallComposedWorkflow(ctx context.Context, providerID, workflowName string, input json.RawMessage) (json.RawMessage, error) {
	if strings.TrimSpace(providerID) == "" || strings.TrimSpace(workflowName) == "" {
		return nil, errors.New("provider_id and workflow are required")
	}
	for _, candidate := range s.providers {
		if candidate.ID() != providerID { continue }
		caller, ok := candidate.(ComposedWorkflowCaller)
		if !ok { return nil, fmt.Errorf("provider %q does not support composed workflows", providerID) }
		return caller.CallComposedWorkflow(ctx, workflowName, input)
	}
	return nil, fmt.Errorf("provider %q is not configured", providerID)
}

type ComposedWorkflowStatus struct {
	ProviderID string          `json:"provider_id"`
	Workflow string             `json:"workflow"`
	IdempotencyKey string      `json:"idempotency_key"`
	Status string               `json:"status"`
	Result json.RawMessage     `json:"result,omitempty"`
	UpdatedAt time.Time         `json:"updated_at"`
}

// GetComposedWorkflow returns the durable status of a generic composed workflow
// without exposing its internal error text or credentials.
func (s *Service) GetComposedWorkflow(ctx context.Context, providerID, workflowName, idempotencyKey string) (ComposedWorkflowStatus, error) {
	if strings.TrimSpace(providerID) == "" || strings.TrimSpace(workflowName) == "" || strings.TrimSpace(idempotencyKey) == "" {
		return ComposedWorkflowStatus{}, errors.New("provider_id, workflow, and idempotency_key are required")
	}
	storeKey := "composed-workflow:" + providerID + ":" + workflowName + ":" + idempotencyKey
	record, err := s.store.Get(ctx, storeKey)
	if err != nil { return ComposedWorkflowStatus{}, err }
	return ComposedWorkflowStatus{
		ProviderID: providerID,
		Workflow: workflowName,
		IdempotencyKey: idempotencyKey,
		Status: record.Status,
		Result: append(json.RawMessage(nil), record.ResultJSON...),
		UpdatedAt: record.UpdatedAt,
	}, nil
}

// ExecuteComposedWorkflow executes a provider-declared multi-step composed workflow
// with a durable idempotency record. Write steps are never automatically retried.
func (s *Service) ExecuteComposedWorkflow(ctx context.Context, providerID, workflowName, idempotencyKey string, input json.RawMessage) (json.RawMessage, error) {
 return s.executeComposedWorkflow(ctx,providerID,workflowName,idempotencyKey,input,false)
}
func (s *Service) DestroyComposedWorkflow(ctx context.Context, providerID, workflowName, idempotencyKey string, input json.RawMessage) (json.RawMessage, error) {
 return s.executeComposedWorkflow(ctx,providerID,workflowName,idempotencyKey,input,true)
}
func (s *Service) executeComposedWorkflow(ctx context.Context, providerID, workflowName, idempotencyKey string, input json.RawMessage, destructive bool) (json.RawMessage, error) {
	if strings.TrimSpace(providerID) == "" || strings.TrimSpace(workflowName) == "" || strings.TrimSpace(idempotencyKey) == "" {
		return nil, errors.New("provider_id, workflow, and idempotency_key are required")
	}
	if len(input) == 0 { input = json.RawMessage("{}") }
	if !json.Valid(input) { return nil, errors.New("composed workflow input must be valid JSON") }
	var executor ComposedWorkflowExecutor
	for _, candidate := range s.providers {
		if candidate.ID() == providerID {
			var ok bool
			executor, ok = candidate.(ComposedWorkflowExecutor)
			if !ok { return nil, fmt.Errorf("provider %q does not support executable composed workflows", providerID) }
			break
		}
	}
	if executor == nil { return nil, fmt.Errorf("provider %q is not configured", providerID) }
	var destructiveExecutor DestructiveComposedWorkflowExecutor
 if destructive {
  var ok bool
  destructiveExecutor,ok=executor.(DestructiveComposedWorkflowExecutor);if !ok{return nil,errors.New("provider does not support destructive composed workflows")}
  if err:=destructiveExecutor.ValidateDestructiveComposedWorkflow(workflowName,input);err!=nil{return nil,err}
 } else if err:=executor.ValidateComposedWorkflow(workflowName,input);err!=nil{return nil,err}

	request := struct {
		ProviderID string          `json:"provider_id"`
		Workflow string             `json:"workflow"`
		Input json.RawMessage      `json:"input"`
 Destructive bool `json:"destructive"`
 }{providerID, workflowName, input,destructive}
	encoded, err := json.Marshal(request)
	if err != nil { return nil, fmt.Errorf("encode composed workflow request: %w", err) }
	sum := sha256.Sum256(encoded)
	hash := hex.EncodeToString(sum[:])
	storeKey := "composed-workflow:" + providerID + ":" + workflowName + ":" + idempotencyKey
	record, claimed, err := s.store.Claim(ctx, storeKey, hash)
	if err != nil { return nil, err }
	if !claimed {
		switch record.Status {
		case "reserved", "submitting":
			return nil, ErrOperationInProgress
		case "result_unknown":
			return nil, fmt.Errorf("%w: %s", ErrOperationOutcomeUnknown, record.ErrorMessage)
		case "rejected":
			if record.ErrorMessage != "" { return nil, errors.New(record.ErrorMessage) }
			return nil, ErrProviderRejected
		default:
			if len(record.ResultJSON) == 0 { return nil, ErrOperationOutcomeUnknown }
			return append(json.RawMessage(nil), record.ResultJSON...), nil
		}
	}
	release := true
	defer func() { if release { _ = s.store.Release(context.Background(), storeKey, record.OwnerToken) } }()
	if err := ctx.Err(); err != nil { return nil, err }
	if err := s.store.MarkSubmitting(ctx, storeKey, record.OwnerToken); err != nil { return nil, err }
	release = false

	var result json.RawMessage
 if destructive {result,err=destructiveExecutor.ExecuteDestructiveComposedWorkflow(ctx,workflowName,input)} else {result,err=executor.ExecuteComposedWorkflow(ctx,workflowName,input)}
	if err != nil {
		var executionErr *workflow.ExecutionError
		if errors.Is(err, ErrProviderRejected) && !workflowWriteStarted(err) {
			wrapped := fmt.Errorf("provider %s composed workflow %s rejected: %w", providerID, workflowName, err)
			_ = s.store.Complete(context.Background(), storeKey, record.OwnerToken, "rejected", nil, wrapped.Error())
			return nil, wrapped
		}
		if errors.As(err, &executionErr) && !executionErr.WriteStarted {
			wrapped := fmt.Errorf("provider %s composed workflow %s failed before its write step: %w", providerID, workflowName, err)
			_ = s.store.Complete(context.Background(), storeKey, record.OwnerToken, "rejected", nil, wrapped.Error())
			return nil, wrapped
		}
		wrapped := fmt.Errorf("%w: provider %s composed workflow %s: %w", ErrOperationOutcomeUnknown, providerID, workflowName, err)
		_ = s.store.Complete(context.Background(), storeKey, record.OwnerToken, "result_unknown", nil, wrapped.Error())
		return nil, wrapped
	}
	if !json.Valid(result) {
		message := "provider composed workflow returned invalid JSON"
		_ = s.store.Complete(context.Background(), storeKey, record.OwnerToken, "result_unknown", nil, message)
		return nil, fmt.Errorf("%w: %s", ErrOperationOutcomeUnknown, message)
	}
	if err := s.store.Complete(context.Background(), storeKey, record.OwnerToken, "fulfilled", result, ""); err != nil {
		return nil, fmt.Errorf("%w: persist composed workflow result: %v", ErrOperationOutcomeUnknown, err)
	}
	return result, nil
}

// ExecuteWorkflow runs a provider-declared write workflow with durable idempotency.
// The key is namespaced by provider and operation so unrelated workflows cannot collide.
func (s *Service) ExecuteWorkflow(ctx context.Context, providerID, operationName, idempotencyKey string, input json.RawMessage) (json.RawMessage, error) {
	return s.executeWorkflow(ctx, providerID, operationName, idempotencyKey, input, false)
}

func (s *Service) executeWorkflow(ctx context.Context, providerID, operationName, idempotencyKey string,
	input json.RawMessage, destructive bool) (json.RawMessage, error) {
	if strings.TrimSpace(providerID) == "" || strings.TrimSpace(operationName) == "" || strings.TrimSpace(idempotencyKey) == "" {
		return nil, errors.New("provider_id, operation, and idempotency_key are required")
	}
	var executor WorkflowExecutor
	for _, candidate := range s.providers {
		if candidate.ID() == providerID {
			var ok bool
			if destructive { executor, ok = candidate.(DestructiveWorkflowExecutor) } else { executor, ok = candidate.(WorkflowExecutor) }
			if !ok { return nil, fmt.Errorf("provider %q does not support generic write workflows", providerID) }
			break
		}
	}
	if executor == nil { return nil, fmt.Errorf("provider %q is not configured", providerID) }
	if len(input) == 0 { input = json.RawMessage("{}") }
	if !json.Valid(input) { return nil, errors.New("workflow input must be valid JSON") }
	// Validate configuration, template inputs and mapped parameters before reserving
	// the idempotency key or crossing the external side-effect boundary.
	var validateErr error
 if destructive { validateErr = executor.(DestructiveWorkflowExecutor).ValidateDestructiveWorkflow(operationName,input) } else { validateErr = executor.ValidateWorkflow(operationName,input) }
 if validateErr != nil { return nil,validateErr }

	request := struct {
		ProviderID string          `json:"provider_id"`
		Operation string           `json:"operation"`
		Input json.RawMessage      `json:"input"`
	}{providerID, operationName, input}
	encoded, err := json.Marshal(request)
	if err != nil { return nil, fmt.Errorf("encode workflow request: %w", err) }
	sum := sha256.Sum256(encoded)
	hash := hex.EncodeToString(sum[:])
	storeKey := "workflow:" + providerID + ":" + operationName + ":" + idempotencyKey
	record, claimed, err := s.store.Claim(ctx, storeKey, hash)
	if err != nil { return nil, err }
	if !claimed {
		switch record.Status {
		case "reserved", "submitting":
			return nil, ErrOperationInProgress
		case "result_unknown":
			return nil, fmt.Errorf("%w: %s", ErrOperationOutcomeUnknown, record.ErrorMessage)
		case "rejected":
			if record.ErrorMessage != "" { return nil, errors.New(record.ErrorMessage) }
			return nil, ErrProviderRejected
		default:
			if len(record.ResultJSON) == 0 { return nil, ErrOperationOutcomeUnknown }
			return append(json.RawMessage(nil), record.ResultJSON...), nil
		}
	}
	release := true
	defer func() { if release { _ = s.store.Release(context.Background(), storeKey, record.OwnerToken) } }()
	if err := ctx.Err(); err != nil { return nil, err }
	if err := s.store.MarkSubmitting(ctx, storeKey, record.OwnerToken); err != nil { return nil, err }
	release = false

	var result json.RawMessage
 if destructive { result, err = executor.(DestructiveWorkflowExecutor).ExecuteDestructiveWorkflow(ctx,operationName,input) } else { result, err = executor.ExecuteWorkflow(ctx,operationName,input) }
	if err != nil {
		if errors.Is(err, ErrProviderRejected) {
			wrapped := fmt.Errorf("provider %s workflow %s rejected: %w", providerID, operationName, err)
			_ = s.store.Complete(context.Background(), storeKey, record.OwnerToken, "rejected", nil, wrapped.Error())
			return nil, wrapped
		}
		wrapped := fmt.Errorf("%w: provider %s workflow %s: %w", ErrOperationOutcomeUnknown, providerID, operationName, err)
		_ = s.store.Complete(context.Background(), storeKey, record.OwnerToken, "result_unknown", nil, wrapped.Error())
		return nil, wrapped
	}
	if !json.Valid(result) {
		message := "provider write workflow returned invalid JSON"
		_ = s.store.Complete(context.Background(), storeKey, record.OwnerToken, "result_unknown", nil, message)
		return nil, fmt.Errorf("%w: %s", ErrOperationOutcomeUnknown, message)
	}
	if err := s.store.Complete(context.Background(), storeKey, record.OwnerToken, "fulfilled", result, ""); err != nil {
		return nil, fmt.Errorf("%w: persist workflow result: %v", ErrOperationOutcomeUnknown, err)
	}
	return result, nil
}


func (s *Service) DestroyWorkflow(ctx context.Context, providerID, operation, key string, input json.RawMessage) (json.RawMessage,error) {
 return s.executeWorkflow(ctx,providerID,operation,key,input,true)
}
type OperationStatus struct {
 ProviderID string `json:"provider_id"`
 Operation string `json:"operation"`
 IdempotencyKey string `json:"idempotency_key"`
 Status string `json:"status"`
 Result json.RawMessage `json:"result,omitempty"`
 UpdatedAt time.Time `json:"updated_at"`
}
func (s *Service) GetWorkflow(ctx context.Context, providerID, operation, key string) (OperationStatus,error) {
 if strings.TrimSpace(providerID)=="" || strings.TrimSpace(operation)=="" || strings.TrimSpace(key)=="" {return OperationStatus{},errors.New("provider_id, operation and idempotency_key are required")}
 r,err:=s.store.Get(ctx,"workflow:"+providerID+":"+operation+":"+key)
 if err!=nil{return OperationStatus{},err}
 return OperationStatus{ProviderID:providerID,Operation:operation,IdempotencyKey:key,Status:r.Status,Result:append(json.RawMessage(nil),r.ResultJSON...),UpdatedAt:r.UpdatedAt},nil
}

func workflowWriteStarted(err error) bool {
 var e *workflow.ExecutionError
 return errors.As(err,&e) && e.WriteStarted
}

func (s *Service) ComposedWorkflowSchema(providerID,name string)(json.RawMessage,error) {
 if strings.TrimSpace(providerID)=="" || strings.TrimSpace(name)=="" {return nil,errors.New("provider_id and workflow are required")}
 for _,p:=range s.providers {if p.ID()==providerID {
  v,ok:=p.(ComposedWorkflowSchemaProvider);if !ok{return nil,errors.New("provider does not expose composed workflow schemas")}
  return v.ComposedWorkflowSchema(name)
 }}
 return nil,fmt.Errorf("provider %q is not configured",providerID)
}
