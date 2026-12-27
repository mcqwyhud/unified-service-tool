package operations

import (
 "errors"
 "context"
 "encoding/json"
)

// Provider identifies a configured HTTP provider. Capabilities are discovered
// through the generic operation and workflow interfaces below.
type Provider interface { ID() string }
type WorkflowCaller interface {
 CallWorkflow(context.Context,string,json.RawMessage)(json.RawMessage,error)
}
type WorkflowSchemaProvider interface {
 WorkflowSchema(string)(json.RawMessage,error)
}
type ComposedWorkflowCaller interface {
 CallComposedWorkflow(context.Context,string,json.RawMessage)(json.RawMessage,error)
}
type ComposedWorkflowExecutor interface {
 ValidateComposedWorkflow(string,json.RawMessage) error
 ExecuteComposedWorkflow(context.Context,string,json.RawMessage)(json.RawMessage,error)
}
type WorkflowExecutor interface {
 ValidateWorkflow(string,json.RawMessage) error
 ExecuteWorkflow(context.Context,string,json.RawMessage)(json.RawMessage,error)
}
type DestructiveWorkflowExecutor interface {
 WorkflowExecutor
 ValidateDestructiveWorkflow(string,json.RawMessage) error
 ExecuteDestructiveWorkflow(context.Context,string,json.RawMessage)(json.RawMessage,error)
}
var ErrProviderRejected = errors.New("provider definitively rejected the operation")

type ComposedWorkflowSchemaProvider interface { ComposedWorkflowSchema(string)(json.RawMessage,error) }
type DestructiveComposedWorkflowExecutor interface {
 ValidateDestructiveComposedWorkflow(string,json.RawMessage) error
 ExecuteDestructiveComposedWorkflow(context.Context,string,json.RawMessage)(json.RawMessage,error)
}
