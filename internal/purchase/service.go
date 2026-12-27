package purchase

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

type Result struct {
	PurchaseID    string `json:"purchase_id"`
	SelectedOffer Offer  `json:"selected_offer"`
	Order         Order  `json:"order"`
}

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

func (s *Service) Purchase(ctx context.Context, req Request) (Result, error) {
	if err := req.Validate(); err != nil { return Result{}, err }
	encoded, err := json.Marshal(req)
	if err != nil { return Result{}, fmt.Errorf("encode purchase request: %w", err) }
	sum := sha256.Sum256(encoded)
	hash := hex.EncodeToString(sum[:])
	record, claimed, err := s.store.Claim(ctx, req.IdempotencyKey, hash)
	if err != nil { return Result{}, err }
	if !claimed {
		switch record.Status {
		case "reserved","submitting": return Result{}, ErrPurchaseInProgress
		default:
			if record.CachedError != nil { return Result{}, record.CachedError }
			return decodeStoredResult(record)
		}
	}
	release := true
	defer func(){ if release { _ = s.store.Release(context.Background(), req.IdempotencyKey, record.OwnerToken) } }()
	if err := ctx.Err(); err != nil { return Result{}, err }

	allowed := make(map[string]struct{},len(req.Constraints.Providers))
	excluded := make(map[string]struct{},len(req.Constraints.ExcludedProviders))
	for _,id := range req.Constraints.Providers { allowed[id]=struct{}{} }
	for _,id := range req.Constraints.ExcludedProviders { excluded[id]=struct{}{} }
	var offers []Offer
	var discoveryErrors []error
	eligibleProviders := make(map[string]Provider)
	for _,provider := range s.providers {
		id:=provider.ID()
		if len(allowed)>0 { if _,ok:=allowed[id]; !ok { continue } }
		if _,ok:=excluded[id]; ok { continue }
		if err:=ctx.Err(); err!=nil { return Result{},err }
		found,discoverErr:=provider.Discover(ctx,req)
		if discoverErr!=nil { discoveryErrors=append(discoveryErrors,fmt.Errorf("discover provider %s: %w",id,discoverErr)); continue }
		eligibleProviders[id]=provider
		offers=append(offers,found...)
	}
	if len(offers)==0 && len(discoveryErrors)>0 { return Result{},errors.Join(discoveryErrors...) }
	selected,err:=SelectOffer(req,offers)
	if err!=nil {
		if len(discoveryErrors)>0 { return Result{},errors.Join(append(discoveryErrors,err)...)}
		return Result{},err
	}
	provider,ok:=eligibleProviders[selected.ProviderID]
	if !ok { return Result{},fmt.Errorf("selected offer references undiscovered provider %q",selected.ProviderID) }
	if err:=ctx.Err(); err!=nil { return Result{},err }

	// Persist submitting before the external side effect. A crash from this point
	// onward is treated as uncertain and can never trigger an automatic replay.
	if err:=s.store.MarkSubmitting(ctx,req.IdempotencyKey,record.OwnerToken); err!=nil { return Result{},err }
	release=false
	order,err:=provider.Purchase(ctx,req,selected)
	if err!=nil {
		var workflowErr *workflow.ExecutionError
		if errors.As(err, &workflowErr) && !workflowErr.WriteStarted {
			wrapped := fmt.Errorf("provider %s purchase workflow failed before purchase submission: %w", provider.ID(), err)
			_ = s.store.Complete(context.Background(), req.IdempotencyKey, record.OwnerToken, "rejected", nil, wrapped.Error())
			return Result{}, wrapped
		}
		if errors.Is(err,ErrProviderRejected) {
			wrapped:=fmt.Errorf("provider %s rejected purchase: %w",provider.ID(),err)
			_ = s.store.Complete(context.Background(),req.IdempotencyKey,record.OwnerToken,"rejected",nil,wrapped.Error())
			return Result{},wrapped
		}
		wrapped:=fmt.Errorf("%w: provider %s: %w",ErrPurchaseOutcomeUnknown,provider.ID(),err)
		if c,ok:=s.store.(interface{ CompleteError(context.Context,string,string,string,error) error }); ok {
			_ = c.CompleteError(context.Background(),req.IdempotencyKey,record.OwnerToken,"result_unknown",wrapped)
		} else {
			_ = s.store.Complete(context.Background(),req.IdempotencyKey,record.OwnerToken,"result_unknown",nil,wrapped.Error())
		}
		return Result{},wrapped
	}
	if order.ProviderID!="" && order.ProviderID!=provider.ID() {
		message:="provider returned an order for a different provider"
		_ = s.store.Complete(context.Background(),req.IdempotencyKey,record.OwnerToken,"result_unknown",nil,message)
		return Result{},fmt.Errorf("%w: %s",ErrPurchaseOutcomeUnknown,message)
	}
	if order.ProviderID=="" { order.ProviderID=provider.ID() }
	if order.Status=="" { order.Status=OrderResultUnknown }
	result:=Result{PurchaseID:req.IdempotencyKey,SelectedOffer:selected,Order:order}
	payload,err:=json.Marshal(result)
	if err!=nil {
		_ = s.store.Complete(context.Background(),req.IdempotencyKey,record.OwnerToken,"result_unknown",nil,"provider returned an order that could not be persisted")
		return Result{},fmt.Errorf("%w: unable to persist provider result",ErrPurchaseOutcomeUnknown)
	}
	status:=string(order.Status)
	switch status {
	case "accepted","provisioning","fulfilled","rejected","result_unknown":
	default: status="result_unknown"
	}
	if status!="result_unknown" && order.ID=="" && order.ProviderOrderID=="" {
		status="result_unknown"
		order.Status=OrderResultUnknown
	}
	if err:=s.store.Complete(context.Background(),req.IdempotencyKey,record.OwnerToken,status,payload,""); err!=nil {
		return Result{},fmt.Errorf("%w: persist purchase result: %v",ErrPurchaseOutcomeUnknown,err)
	}
	return result,nil
}


type RenewalResult struct {
	RenewalID string `json:"renewal_id"`
	Renewal Renewal `json:"renewal"`
}

func (s *Service) Renew(ctx context.Context, req RenewalRequest) (RenewalResult, error) {
	if err:=req.Validate(); err!=nil { return RenewalResult{},err }
	var provider ResourceLifecycleProvider
	for _, candidate:=range s.providers {
		if candidate.ID()==req.ProviderID {
			var ok bool
			provider,ok=candidate.(ResourceLifecycleProvider)
			if !ok { return RenewalResult{},fmt.Errorf("provider %q does not support resource renewal",req.ProviderID) }
			break
		}
	}
	if provider==nil { return RenewalResult{},fmt.Errorf("provider %q is not configured",req.ProviderID) }
	encoded,err:=json.Marshal(req); if err!=nil { return RenewalResult{},err }
	sum:=sha256.Sum256(encoded); hash:=hex.EncodeToString(sum[:])
	storeKey:="renew:"+req.IdempotencyKey
	record,claimed,err:=s.store.Claim(ctx,storeKey,hash); if err!=nil { return RenewalResult{},err }
	if !claimed {
		switch record.Status {
		case "reserved","submitting": return RenewalResult{},ErrPurchaseInProgress
		default:
			if len(record.ResultJSON)>0 { var result RenewalResult; if err:=json.Unmarshal(record.ResultJSON,&result); err!=nil { return RenewalResult{},err }; return result,nil }
			if record.Status=="result_unknown" { return RenewalResult{},fmt.Errorf("%w: %s",ErrPurchaseOutcomeUnknown,record.ErrorMessage) }
			if record.ErrorMessage!="" { return RenewalResult{},errors.New(record.ErrorMessage) }
			return RenewalResult{},ErrPurchaseInProgress
		}
	}
	release:=true
	defer func(){ if release { _=s.store.Release(context.Background(),storeKey,record.OwnerToken) } }()
	resource,err:=provider.GetResource(ctx,req.ResourceID)
	if err!=nil { return RenewalResult{},fmt.Errorf("get resource before renewal: %w",err) }
	if resource.ID!=req.ResourceID || (resource.ProviderID!="" && resource.ProviderID!=req.ProviderID) { return RenewalResult{},errors.New("provider returned a mismatched resource identity") }
	if !resource.Renewable { return RenewalResult{},errors.New("resource is not renewable") }
	status:=strings.ToLower(strings.TrimSpace(resource.Status))
	if status=="" { return RenewalResult{},errors.New("resource has no normalized lifecycle status") }
	if status=="cancelled" || status=="canceled" || status=="deleted" || status=="terminated" || status=="inactive" || status=="disabled" || status=="suspended" || status=="expired" || status=="stopped" || status=="offline" || status=="blocked" || status=="banned" || status=="failed" || status=="error" { return RenewalResult{},errors.New("resource is not active") }
	if err:=ctx.Err(); err!=nil { return RenewalResult{},err }
	if err:=s.store.MarkSubmitting(ctx,storeKey,record.OwnerToken); err!=nil { return RenewalResult{},err }
	release=false
	renewal,err:=provider.Renew(ctx,req,resource)
	if err!=nil {
		if errors.Is(err,ErrProviderRejected) {
			wrapped:=fmt.Errorf("provider %s rejected renewal: %w",req.ProviderID,err)
			_ = s.store.Complete(context.Background(),storeKey,record.OwnerToken,"rejected",nil,wrapped.Error())
			return RenewalResult{},wrapped
		}
		wrapped:=fmt.Errorf("%w: provider %s renewal: %w",ErrPurchaseOutcomeUnknown,req.ProviderID,err)
		_ = s.store.Complete(context.Background(),storeKey,record.OwnerToken,"result_unknown",nil,wrapped.Error())
		return RenewalResult{},wrapped
	}
	if renewal.ProviderID!="" && renewal.ProviderID!=req.ProviderID {
		message:="provider returned a renewal for a different provider"
		_ = s.store.Complete(context.Background(),storeKey,record.OwnerToken,"result_unknown",nil,message)
		return RenewalResult{},fmt.Errorf("%w: %s",ErrPurchaseOutcomeUnknown,message)
	}
	if renewal.ProviderID=="" { renewal.ProviderID=req.ProviderID }
	if renewal.Resource.ID!="" && renewal.Resource.ID!=req.ResourceID {
		message:="provider returned a renewal for a different resource"
		_ = s.store.Complete(context.Background(),storeKey,record.OwnerToken,"result_unknown",nil,message)
		return RenewalResult{},fmt.Errorf("%w: %s",ErrPurchaseOutcomeUnknown,message)
	}
	if renewal.Resource.ID=="" { renewal.Resource=resource }
	if renewal.Resource.ProviderID=="" { renewal.Resource.ProviderID=req.ProviderID }
	if renewal.Resource.ProviderID!="" && renewal.Resource.ProviderID!=req.ProviderID {
		message:="provider returned a renewal resource from a different provider"
		_ = s.store.Complete(context.Background(),storeKey,record.OwnerToken,"result_unknown",nil,message)
		return RenewalResult{},fmt.Errorf("%w: %s",ErrPurchaseOutcomeUnknown,message)
	}
	if renewal.ID=="" && renewal.ProviderOrderID=="" {
		message:="provider response did not include a renewal identifier"
		_ = s.store.Complete(context.Background(),storeKey,record.OwnerToken,"result_unknown",nil,message)
		return RenewalResult{},fmt.Errorf("%w: %s",ErrPurchaseOutcomeUnknown,message)
	}
	if renewal.PreviousExpiresAt=="" { renewal.PreviousExpiresAt=resource.ExpiresAt }
	if renewal.ExpiresAt=="" { renewal.ExpiresAt=renewal.Resource.ExpiresAt }
	if renewal.Resource.ExpiresAt=="" { renewal.Resource.ExpiresAt=renewal.ExpiresAt }
	if renewal.Status=="" { renewal.Status=OrderResultUnknown }
	if renewal.Status==OrderFulfilled {
		nextExpiry,nextErr:=time.Parse(time.RFC3339Nano,renewal.ExpiresAt)
		oldExpiry,oldErr:=time.Parse(time.RFC3339Nano,resource.ExpiresAt)
		if renewal.ExpiresAt=="" || nextErr!=nil || (resource.ExpiresAt!="" && (oldErr!=nil || !nextExpiry.After(oldExpiry))) {
			renewal.Status=OrderResultUnknown
		}
	}
	result:=RenewalResult{RenewalID:req.IdempotencyKey,Renewal:renewal}
	payload,err:=json.Marshal(result)
	if err!=nil { _=s.store.Complete(context.Background(),storeKey,record.OwnerToken,"result_unknown",nil,"unable to persist renewal result"); return RenewalResult{},fmt.Errorf("%w: unable to persist renewal result",ErrPurchaseOutcomeUnknown) }
	resultStatus:=string(renewal.Status)
	switch resultStatus { case "accepted","provisioning","fulfilled","rejected","result_unknown": default: resultStatus="result_unknown" }
	if err:=s.store.Complete(context.Background(),storeKey,record.OwnerToken,resultStatus,payload,""); err!=nil { return RenewalResult{},fmt.Errorf("%w: persist renewal result: %v",ErrPurchaseOutcomeUnknown,err) }
	return result,nil
}


type PurchaseStatus struct {
	IdempotencyKey string `json:"idempotency_key"`
	Status string `json:"status"`
	Result *Result `json:"result,omitempty"`
	ErrorMessage string `json:"error_message,omitempty"`
}

type RenewalStatus struct {
	IdempotencyKey string `json:"idempotency_key"`
	Status string `json:"status"`
	Result *RenewalResult `json:"result,omitempty"`
	ErrorMessage string `json:"error_message,omitempty"`
}

func (s *Service) GetPurchase(ctx context.Context,key string)(PurchaseStatus,error) {
	if strings.TrimSpace(key)=="" { return PurchaseStatus{},errors.New("idempotency_key is required") }
	record,err:=s.store.Get(ctx,key); if err!=nil{return PurchaseStatus{},err}
	status:=PurchaseStatus{IdempotencyKey:key,Status:record.Status,ErrorMessage:record.ErrorMessage}
	if len(record.ResultJSON)>0 { var result Result; if err:=json.Unmarshal(record.ResultJSON,&result); err!=nil{return PurchaseStatus{},err}; status.Result=&result }
	return status,nil
}

func (s *Service) GetRenewal(ctx context.Context,key string)(RenewalStatus,error) {
	if strings.TrimSpace(key)=="" { return RenewalStatus{},errors.New("idempotency_key is required") }
	record,err:=s.store.Get(ctx,"renew:"+key); if err!=nil{return RenewalStatus{},err}
	status:=RenewalStatus{IdempotencyKey:key,Status:record.Status,ErrorMessage:record.ErrorMessage}
	if len(record.ResultJSON)>0 { var result RenewalResult; if err:=json.Unmarshal(record.ResultJSON,&result); err!=nil{return RenewalStatus{},err}; status.Result=&result }
	return status,nil
}

// CallWorkflow invokes a provider-declared read workflow by name.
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

// CallBusinessWorkflow executes a provider-declared multi-step workflow through the
// generic read-only entry point. Write workflows are rejected by the engine unless a
// dedicated business service supplies an authorization policy.
func (s *Service) CallBusinessWorkflow(ctx context.Context, providerID, workflowName string, input json.RawMessage) (json.RawMessage, error) {
	if strings.TrimSpace(providerID) == "" || strings.TrimSpace(workflowName) == "" {
		return nil, errors.New("provider_id and workflow are required")
	}
	for _, candidate := range s.providers {
		if candidate.ID() != providerID { continue }
		caller, ok := candidate.(BusinessWorkflowCaller)
		if !ok { return nil, fmt.Errorf("provider %q does not support business workflows", providerID) }
		return caller.CallBusinessWorkflow(ctx, workflowName, input)
	}
	return nil, fmt.Errorf("provider %q is not configured", providerID)
}

type BusinessWorkflowStatus struct {
	ProviderID string          `json:"provider_id"`
	Workflow string             `json:"workflow"`
	IdempotencyKey string      `json:"idempotency_key"`
	Status string               `json:"status"`
	Result json.RawMessage     `json:"result,omitempty"`
	UpdatedAt time.Time         `json:"updated_at"`
}

// GetBusinessWorkflow returns the durable status of a generic business workflow
// without exposing its internal error text or credentials.
func (s *Service) GetBusinessWorkflow(ctx context.Context, providerID, workflowName, idempotencyKey string) (BusinessWorkflowStatus, error) {
	if strings.TrimSpace(providerID) == "" || strings.TrimSpace(workflowName) == "" || strings.TrimSpace(idempotencyKey) == "" {
		return BusinessWorkflowStatus{}, errors.New("provider_id, workflow, and idempotency_key are required")
	}
	storeKey := "business-workflow:" + providerID + ":" + workflowName + ":" + idempotencyKey
	record, err := s.store.Get(ctx, storeKey)
	if err != nil { return BusinessWorkflowStatus{}, err }
	return BusinessWorkflowStatus{
		ProviderID: providerID,
		Workflow: workflowName,
		IdempotencyKey: idempotencyKey,
		Status: record.Status,
		Result: append(json.RawMessage(nil), record.ResultJSON...),
		UpdatedAt: record.UpdatedAt,
	}, nil
}

// ExecuteBusinessWorkflow executes a provider-declared multi-step business workflow
// with a durable idempotency record. The provider validates that exactly one
// non-destructive write operation is present; all other steps are read-only.
func (s *Service) ExecuteBusinessWorkflow(ctx context.Context, providerID, workflowName, idempotencyKey string, input json.RawMessage) (json.RawMessage, error) {
	if strings.TrimSpace(providerID) == "" || strings.TrimSpace(workflowName) == "" || strings.TrimSpace(idempotencyKey) == "" {
		return nil, errors.New("provider_id, workflow, and idempotency_key are required")
	}
	if len(input) == 0 { input = json.RawMessage("{}") }
	if !json.Valid(input) { return nil, errors.New("business workflow input must be valid JSON") }
	var executor BusinessWorkflowExecutor
	for _, candidate := range s.providers {
		if candidate.ID() == providerID {
			var ok bool
			executor, ok = candidate.(BusinessWorkflowExecutor)
			if !ok { return nil, fmt.Errorf("provider %q does not support executable business workflows", providerID) }
			break
		}
	}
	if executor == nil { return nil, fmt.Errorf("provider %q is not configured", providerID) }
	if err := executor.ValidateBusinessWorkflow(workflowName, input); err != nil { return nil, err }

	request := struct {
		ProviderID string          `json:"provider_id"`
		Workflow string             `json:"workflow"`
		Input json.RawMessage      `json:"input"`
	}{providerID, workflowName, input}
	encoded, err := json.Marshal(request)
	if err != nil { return nil, fmt.Errorf("encode business workflow request: %w", err) }
	sum := sha256.Sum256(encoded)
	hash := hex.EncodeToString(sum[:])
	storeKey := "business-workflow:" + providerID + ":" + workflowName + ":" + idempotencyKey
	record, claimed, err := s.store.Claim(ctx, storeKey, hash)
	if err != nil { return nil, err }
	if !claimed {
		switch record.Status {
		case "reserved", "submitting":
			return nil, ErrPurchaseInProgress
		case "result_unknown":
			return nil, fmt.Errorf("%w: %s", ErrPurchaseOutcomeUnknown, record.ErrorMessage)
		case "rejected":
			if record.ErrorMessage != "" { return nil, errors.New(record.ErrorMessage) }
			return nil, ErrProviderRejected
		default:
			if len(record.ResultJSON) == 0 { return nil, ErrPurchaseOutcomeUnknown }
			return append(json.RawMessage(nil), record.ResultJSON...), nil
		}
	}
	release := true
	defer func() { if release { _ = s.store.Release(context.Background(), storeKey, record.OwnerToken) } }()
	if err := ctx.Err(); err != nil { return nil, err }
	if err := s.store.MarkSubmitting(ctx, storeKey, record.OwnerToken); err != nil { return nil, err }
	release = false

	result, err := executor.ExecuteBusinessWorkflow(ctx, workflowName, input)
	if err != nil {
		var executionErr *workflow.ExecutionError
		if errors.Is(err, ErrProviderRejected) {
			wrapped := fmt.Errorf("provider %s business workflow %s rejected: %w", providerID, workflowName, err)
			_ = s.store.Complete(context.Background(), storeKey, record.OwnerToken, "rejected", nil, wrapped.Error())
			return nil, wrapped
		}
		if errors.As(err, &executionErr) && !executionErr.WriteStarted {
			wrapped := fmt.Errorf("provider %s business workflow %s failed before its write step: %w", providerID, workflowName, err)
			_ = s.store.Complete(context.Background(), storeKey, record.OwnerToken, "rejected", nil, wrapped.Error())
			return nil, wrapped
		}
		wrapped := fmt.Errorf("%w: provider %s business workflow %s: %w", ErrPurchaseOutcomeUnknown, providerID, workflowName, err)
		_ = s.store.Complete(context.Background(), storeKey, record.OwnerToken, "result_unknown", nil, wrapped.Error())
		return nil, wrapped
	}
	if !json.Valid(result) {
		message := "provider business workflow returned invalid JSON"
		_ = s.store.Complete(context.Background(), storeKey, record.OwnerToken, "result_unknown", nil, message)
		return nil, fmt.Errorf("%w: %s", ErrPurchaseOutcomeUnknown, message)
	}
	if err := s.store.Complete(context.Background(), storeKey, record.OwnerToken, "fulfilled", result, ""); err != nil {
		return nil, fmt.Errorf("%w: persist business workflow result: %v", ErrPurchaseOutcomeUnknown, err)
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
			return nil, ErrPurchaseInProgress
		case "result_unknown":
			return nil, fmt.Errorf("%w: %s", ErrPurchaseOutcomeUnknown, record.ErrorMessage)
		case "rejected":
			if record.ErrorMessage != "" { return nil, errors.New(record.ErrorMessage) }
			return nil, ErrProviderRejected
		default:
			if len(record.ResultJSON) == 0 { return nil, ErrPurchaseOutcomeUnknown }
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
		wrapped := fmt.Errorf("%w: provider %s workflow %s: %w", ErrPurchaseOutcomeUnknown, providerID, operationName, err)
		_ = s.store.Complete(context.Background(), storeKey, record.OwnerToken, "result_unknown", nil, wrapped.Error())
		return nil, wrapped
	}
	if !json.Valid(result) {
		message := "provider write workflow returned invalid JSON"
		_ = s.store.Complete(context.Background(), storeKey, record.OwnerToken, "result_unknown", nil, message)
		return nil, fmt.Errorf("%w: %s", ErrPurchaseOutcomeUnknown, message)
	}
	if err := s.store.Complete(context.Background(), storeKey, record.OwnerToken, "fulfilled", result, ""); err != nil {
		return nil, fmt.Errorf("%w: persist workflow result: %v", ErrPurchaseOutcomeUnknown, err)
	}
	return result, nil
}


// RenewBatch is the dedicated, resource-validated entry point for providers whose
// batch renewal API is declared as a write workflow. It is intentionally not exposed
// through the generic provider.execute tool.
func (s *Service) RenewBatch(ctx context.Context, req BatchRenewalRequest) (BatchRenewalResult, error) {
	if err := req.Validate(); err != nil {
		return BatchRenewalResult{}, err
	}
	var lifecycle ResourceLifecycleProvider
	for _, candidate := range s.providers {
		if candidate.ID() == req.ProviderID {
			var ok bool
			lifecycle, ok = candidate.(ResourceLifecycleProvider)
			if !ok {
				return BatchRenewalResult{}, fmt.Errorf("provider %q does not support resource lifecycle operations", req.ProviderID)
			}
			break
		}
	}
	if lifecycle == nil {
		return BatchRenewalResult{}, fmt.Errorf("provider %q is not configured", req.ProviderID)
	}
	for _, resourceID := range req.ResourceIDs {
		resource, err := lifecycle.GetResource(ctx, resourceID)
		if err != nil {
			return BatchRenewalResult{}, fmt.Errorf("validate resource %s before batch renewal: %w", resourceID, err)
		}
		if resource.ID != resourceID || (resource.ProviderID != "" && resource.ProviderID != req.ProviderID) {
			return BatchRenewalResult{}, errors.New("provider returned a mismatched resource identity")
		}
		if !resource.Renewable {
			return BatchRenewalResult{}, fmt.Errorf("resource %s is not renewable", resourceID)
		}
		status := strings.ToLower(strings.TrimSpace(resource.Status))
		if status == "" {
			return BatchRenewalResult{}, fmt.Errorf("resource %s has no normalized lifecycle status", resourceID)
		}
		if status == "cancelled" || status == "canceled" || status == "deleted" || status == "terminated" ||
			status == "inactive" || status == "disabled" || status == "suspended" ||
			status == "expired" || status == "stopped" || status == "offline" ||
			status == "blocked" || status == "banned" || status == "failed" || status == "error" {
			return BatchRenewalResult{}, fmt.Errorf("resource %s is not active", resourceID)
		}
	}
	input, err := json.Marshal(map[string]any{
		"parameters": map[string]any{
			"days": req.Period.Count,
			"proxy_ids": req.ResourceIDs,
		},
	})
	if err != nil {
		return BatchRenewalResult{}, err
	}
	raw, err := s.executeWorkflow(ctx, req.ProviderID, "renew_batch", req.IdempotencyKey,
		json.RawMessage(input), true)
	if err != nil {
		return BatchRenewalResult{}, err
	}
	var result BatchRenewalResult
	if err := json.Unmarshal(raw, &result); err != nil {
		return BatchRenewalResult{}, fmt.Errorf("%w: decode batch renewal result: %v", ErrPurchaseOutcomeUnknown, err)
	}
	result.RenewalID = req.IdempotencyKey
	if result.ProviderOrderID == "" {
		return BatchRenewalResult{}, fmt.Errorf("%w: provider batch renewal response omitted order number", ErrPurchaseOutcomeUnknown)
	}
	return result, nil
}

func (s *Service) GetResource(ctx context.Context,providerID,resourceID string)(Resource,error) {
	if strings.TrimSpace(providerID)=="" || strings.TrimSpace(resourceID)=="" { return Resource{},errors.New("provider_id and resource_id are required") }
	for _,candidate:=range s.providers {
		if candidate.ID()!=providerID { continue }
		provider,ok:=candidate.(ResourceLifecycleProvider)
		if !ok { return Resource{},fmt.Errorf("provider %q does not support resource queries",providerID) }
		resource,err:=provider.GetResource(ctx,resourceID); if err!=nil{return Resource{},err}
		if resource.ID!=resourceID || (resource.ProviderID!="" && resource.ProviderID!=providerID) { return Resource{},errors.New("provider returned a mismatched resource identity") }
		return resource,nil
	}
	return Resource{},fmt.Errorf("provider %q is not configured",providerID)
}

func (s *Service) DestroyWorkflow(ctx context.Context, providerID, operation, key string, input json.RawMessage) (json.RawMessage,error) {
 return s.executeWorkflow(ctx,providerID,operation,key,input,true)
}
func (s *Service) GetWorkflow(ctx context.Context, providerID, operation, key string) (BusinessWorkflowStatus,error) {
 if strings.TrimSpace(providerID)=="" || strings.TrimSpace(operation)=="" || strings.TrimSpace(key)=="" { return BusinessWorkflowStatus{},errors.New("provider_id, operation and idempotency_key are required") }
 r,err:=s.store.Get(ctx,"workflow:"+providerID+":"+operation+":"+key)
 if err!=nil { return BusinessWorkflowStatus{},err }
 return BusinessWorkflowStatus{ProviderID:providerID,Workflow:operation,IdempotencyKey:key,Status:r.Status,Result:append(json.RawMessage(nil),r.ResultJSON...),UpdatedAt:r.UpdatedAt},nil
}
