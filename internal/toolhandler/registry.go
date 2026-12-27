package toolhandler

import "encoding/json"

// Stable identifiers used by the dispatch implementation.
const (
 ToolProviderWorkflowSchema = "provider.workflow.schema"
 ToolProviderWorkflowDestroy = "provider.workflow.destroy"
 ToolProviderCall = "provider.call"
 ToolProviderWorkflow = "provider.workflow"
 ToolProviderWorkflowExecute = "provider.workflow.execute"
 ToolProviderWorkflowGet = "provider.workflow.get"
 ToolProviderSchema = "provider.schema"
 ToolProviderExecute = "provider.execute"
 ToolProviderDestroy = "provider.destroy"
 ToolProviderExecuteGet = "provider.execute.get"
)

// RegisteredToolIDs derives the public tool list from the manifest so discovery
// has one catalog source. The contract test verifies every manifest ID is routed
// by Handler.Call and that no duplicate IDs are published.
func RegisteredToolIDs() []string {
	var manifest struct {
			Tools []struct {
			ID string `json:"id"`
		} `json:"tools"`
	}
	if err := json.Unmarshal(Manifest(), &manifest); err != nil {
		return nil
	}
	ids := make([]string, 0, len(manifest.Tools))
	for _, tool := range manifest.Tools {
		ids = append(ids, tool.ID)
	}
	return ids
}
