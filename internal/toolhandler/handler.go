package toolhandler

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"

	"github.com/mcqwyhud/unified-service-tool/internal/operations"
)

type Handler struct { operationsService *operations.Service }

func New(operationsService *operations.Service) (*Handler,error) {
 if operationsService==nil { return nil,errors.New("workflow service is required") }
 return &Handler{operationsService:operationsService},nil
}


// ToolIDs returns the stable tool identifiers supported by this handler.
func (h *Handler) ToolIDs() []string { return RegisteredToolIDs() }

// Call is the protocol-neutral entry point used by CLI and future MCP adapters.
func (h *Handler) Call(ctx context.Context,name string,input json.RawMessage)(any,error) {
	switch name {
	case ToolProviderSchema:
		var request struct {
			ProviderID string `json:"provider_id"`
			Operation string `json:"operation"`
		}
		if err := decode(input, &request); err != nil { return nil, err }
		schema, err := h.operationsService.WorkflowSchema(request.ProviderID, request.Operation)
		if err != nil { return nil, err }
		available := len(schema) > 0 && string(schema) != "null"
		return map[string]any{
			"provider_id": request.ProviderID,
			"operation": request.Operation,
			"schema_version": "1.0",
			"schema_available": available,
			"input_schema": schema,
		}, nil
	case ToolProviderCall:
		var request struct {
			ProviderID string          `json:"provider_id"`
			Operation  string          `json:"operation"`
			Cache operations.CachePolicy `json:"cache,omitempty"`
			Input      json.RawMessage `json:"input,omitempty"`
		}
		if err := decode(input, &request); err != nil { return nil, err }
		if request.Cache.Mode != "" {
			var values map[string]json.RawMessage
			if len(request.Input) > 0 { if err := json.Unmarshal(request.Input, &values); err != nil { return nil, err } }
			if values == nil { values = map[string]json.RawMessage{} }
			encoded, _ := json.Marshal(request.Cache); values["cache"] = encoded
			request.Input, _ = json.Marshal(values)
		}
		return h.operationsService.CallWorkflow(ctx, request.ProviderID, request.Operation, request.Input)
	case ToolProviderWorkflow:
		var request struct {
			ProviderID string          `json:"provider_id"`
			Workflow   string          `json:"workflow"`
			Input      json.RawMessage `json:"input,omitempty"`
		}
		if err := decode(input, &request); err != nil { return nil, err }
		return h.operationsService.CallComposedWorkflow(ctx, request.ProviderID, request.Workflow, request.Input)
	case ToolProviderWorkflowGet:
		var request struct {
			ProviderID string `json:"provider_id"`
			Workflow string `json:"workflow"`
			IdempotencyKey string `json:"idempotency_key"`
		}
		if err := decode(input, &request); err != nil { return nil, err }
		return h.operationsService.GetComposedWorkflow(ctx, request.ProviderID, request.Workflow, request.IdempotencyKey)
	case ToolProviderWorkflowSchema:
  var request struct { ProviderID string `json:"provider_id"`; Workflow string `json:"workflow"` }
  if err:=decode(input,&request);err!=nil{return nil,err}
  schema,err:=h.operationsService.ComposedWorkflowSchema(request.ProviderID,request.Workflow);if err!=nil{return nil,err}
  return map[string]any{"provider_id":request.ProviderID,"workflow":request.Workflow,"input_schema":schema,"schema_available":len(schema)>0 && string(schema)!="null"},nil
 case ToolProviderWorkflowDestroy:
  var request struct { ProviderID string `json:"provider_id"`; Workflow string `json:"workflow"`; IdempotencyKey string `json:"idempotency_key"`; Input json.RawMessage `json:"input,omitempty"` }
  if err:=decode(input,&request);err!=nil{return nil,err}
  return h.operationsService.DestroyComposedWorkflow(ctx,request.ProviderID,request.Workflow,request.IdempotencyKey,request.Input)
 case ToolProviderWorkflowExecute:
		var request struct {
			ProviderID string          `json:"provider_id"`
			Workflow   string          `json:"workflow"`
			IdempotencyKey string      `json:"idempotency_key"`
			Input      json.RawMessage `json:"input,omitempty"`
		}
		if err := decode(input, &request); err != nil { return nil, err }
		return h.operationsService.ExecuteComposedWorkflow(ctx, request.ProviderID, request.Workflow, request.IdempotencyKey, request.Input)
	case ToolProviderDestroy:
        var request struct {
            ProviderID string `json:"provider_id"`
            Operation string `json:"operation"`
            IdempotencyKey string `json:"idempotency_key"`
            Input json.RawMessage `json:"input,omitempty"`
        }
        if err := decode(input, &request); err != nil { return nil, err }
        return h.operationsService.DestroyWorkflow(ctx, request.ProviderID, request.Operation, request.IdempotencyKey, request.Input)
    case ToolProviderExecuteGet:
        var request struct {
            ProviderID string `json:"provider_id"`
            Operation string `json:"operation"`
            IdempotencyKey string `json:"idempotency_key"`
        }
        if err := decode(input, &request); err != nil { return nil, err }
        return h.operationsService.GetWorkflow(ctx, request.ProviderID, request.Operation, request.IdempotencyKey)
    case ToolProviderExecute:
		var request struct {
			ProviderID string          `json:"provider_id"`
			Operation string           `json:"operation"`
			IdempotencyKey string      `json:"idempotency_key"`
			Input json.RawMessage      `json:"input,omitempty"`
		}
		if err := decode(input, &request); err != nil { return nil, err }
		return h.operationsService.ExecuteWorkflow(ctx, request.ProviderID, request.Operation, request.IdempotencyKey, request.Input)
	default:
		return nil,fmt.Errorf("unknown tool %q",name)
	}
}

func decode(input []byte,target any) error {
	if len(input)==0 { return errors.New("tool input is required") }
	decoder:=json.NewDecoder(bytes.NewReader(input))
	decoder.DisallowUnknownFields()
	if err:=decoder.Decode(target); err!=nil { return fmt.Errorf("decode tool input: %w",err) }
	var extra any
	if err:=decoder.Decode(&extra); err!=io.EOF { if err==nil { return errors.New("tool input must contain one JSON value") }; return fmt.Errorf("decode trailing tool input: %w",err) }
	return nil
}
