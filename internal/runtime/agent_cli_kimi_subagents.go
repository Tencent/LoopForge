package runtime

import "encoding/json"

// Kimi's print transport can buffer the assistant tool call until the child
// finishes. The approval request carries the same native call ID at launch.
func kimiApprovedSubagent(request, response json.RawMessage) string {
	var call struct {
		Method string `json:"method"`
		Params struct {
			Name string          `json:"name"`
			ID   string          `json:"toolCallId"`
			Args json.RawMessage `json:"input"`
		} `json:"params"`
	}
	if json.Unmarshal(request, &call) != nil || call.Method != "agentflow/nativeApproval" ||
		call.Params.Name != "Agent" || call.Params.ID == "" {
		return ""
	}
	var approval struct {
		Result struct {
			Allow   bool `json:"allow"`
			Pending bool `json:"pending"`
		} `json:"result"`
	}
	if json.Unmarshal(response, &approval) != nil || !approval.Result.Allow || approval.Result.Pending {
		return ""
	}
	line, _ := json.Marshal(map[string]any{
		"role": "assistant",
		"tool_calls": []map[string]any{{
			"id":       call.Params.ID,
			"function": map[string]string{"name": "Agent", "arguments": string(call.Params.Args)},
		}},
	})
	return string(line)
}
