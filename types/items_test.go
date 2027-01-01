package types

import (
	"encoding/json"
	"reflect"
	"testing"
)

// TestParseThreadItemFields checks the decoded value of fields added for
// codex CLI 0.180.
func TestParseThreadItemFields(t *testing.T) {
	for _, tc := range []struct {
		line string
		want ThreadItem
	}{
		{
			`{"id":"1","type":"agent_message","text":"hi","phase":"final_answer"}`,
			&AgentMessageItem{ID: "1", Type: "agent_message", Text: "hi", Phase: MessagePhaseFinalAnswer},
		},
		{
			`{"id":"1","type":"command_execution","command":"rm x","aggregated_output":"","exit_code":null,"status":"declined"}`,
			&CommandExecutionItem{ID: "1", Type: "command_execution", Command: "rm x", Status: CommandExecutionDeclined},
		},
		{
			`{"id":"1","type":"file_change","changes":[{"path":"a","path_uri":"file:///a","move_path_uri":"file:///b","kind":"update"}],"status":"in_progress"}`,
			&FileChangeItem{ID: "1", Type: "file_change", Status: PatchApplyInProgress, Changes: []FileUpdateChange{
				{Path: "a", PathURI: "file:///a", MovePathURI: "file:///b", Kind: PatchChangeUpdate},
			}},
		},
		{
			`{"id":"1","type":"mcp_tool_call","server":"s","tool":"t","progress":"half way","result":null,"error":null,"status":"in_progress"}`,
			&McpToolCallItem{ID: "1", Type: "mcp_tool_call", Server: "s", Tool: "t", Progress: "half way", Status: McpToolCallInProgress},
		},
		{
			`{"id":"1","type":"collab_tool_call","tool":"interrupt_agent","sender_thread_id":"a","receiver_thread_ids":[],"prompt":null,"agents_states":{},"status":"interrupted"}`,
			&CollabToolCallItem{ID: "1", Type: "collab_tool_call", Tool: CollabToolInterruptAgent, SenderThreadID: "a",
				ReceiverThreadIDs: []string{}, AgentsStates: map[string]CollabAgentState{}, Status: CollabToolCallInterrupted},
		},
		{
			`{"id":"1","type":"web_search","call_id":"ws_1","query":"go","action":{"type":"search","query":"go","queries":["go","golang"]}}`,
			&WebSearchItem{ID: "1", Type: "web_search", CallID: "ws_1", Query: "go",
				Action: &WebSearchAction{Type: WebSearchActionSearch, Query: "go", Queries: []string{"go", "golang"}}},
		},
		{
			`{"id":"1","type":"web_search","query":"","action":{"type":"find_in_page","url":"https://go.dev","pattern":"x"},"results":[{"a":1}]}`,
			&WebSearchItem{ID: "1", Type: "web_search", Results: []json.RawMessage{json.RawMessage(`{"a":1}`)},
				Action: &WebSearchAction{Type: WebSearchActionFindInPage, URL: "https://go.dev", Pattern: "x"}},
		},
		{
			`{"id":"1","type":"error","message":"m","severity":"warning"}`,
			&ErrorItem{ID: "1", Type: "error", Message: "m", Severity: ErrorSeverityWarning},
		},
		{`{"id":"1","type":"tool_call","tool":"view_image"}`, &ToolCallItem{ID: "1", Type: "tool_call", Tool: "view_image"}},
		{`{"id":"1","type":"function_call_output","name":"f"}`, &FunctionCallOutputItem{ID: "1", Type: "function_call_output", Name: "f"}},
		{`{"id":"1","type":"sub_agent_activity","kind":"interacted"}`, &SubAgentActivityItem{ID: "1", Type: "sub_agent_activity", Kind: SubAgentInteracted}},
	} {
		got, err := ParseThreadItem([]byte(tc.line))
		if err != nil {
			t.Errorf("%s: %v", tc.line, err)
			continue
		}
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("%s:\ngot  %+v\nwant %+v", tc.line, got, tc.want)
		}
	}
}
