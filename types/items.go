package types

import (
	"encoding/json"
	"fmt"
)

// Item type discriminators as emitted by codex exec.
const (
	ItemTypeAgentMessage     = "agent_message"
	ItemTypeReasoning        = "reasoning"
	ItemTypeCommandExecution = "command_execution"
	ItemTypeFileChange       = "file_change"
	ItemTypeMcpToolCall      = "mcp_tool_call"
	ItemTypeCollabToolCall   = "collab_tool_call"
	ItemTypeWebSearch        = "web_search"
	ItemTypeTodoList         = "todo_list"
	ItemTypeError            = "error"

	ItemTypeToolCall           = "tool_call"
	ItemTypeFunctionCallOutput = "function_call_output"
	ItemTypeHookPrompt         = "hook_prompt"
	ItemTypeSubAgentActivity   = "sub_agent_activity"
)

// CommandExecutionStatus is the status of a command execution.
type CommandExecutionStatus string

const (
	CommandExecutionInProgress CommandExecutionStatus = "in_progress"
	CommandExecutionCompleted  CommandExecutionStatus = "completed"
	CommandExecutionFailed     CommandExecutionStatus = "failed"
	// CommandExecutionDeclined means the command was refused and never ran.
	CommandExecutionDeclined CommandExecutionStatus = "declined"
)

// PatchChangeKind indicates the type of a file change.
type PatchChangeKind string

const (
	PatchChangeAdd    PatchChangeKind = "add"
	PatchChangeDelete PatchChangeKind = "delete"
	PatchChangeUpdate PatchChangeKind = "update"
)

// PatchApplyStatus is the status of a file change.
type PatchApplyStatus string

const (
	PatchApplyInProgress PatchApplyStatus = "in_progress"
	PatchApplyCompleted  PatchApplyStatus = "completed"
	PatchApplyFailed     PatchApplyStatus = "failed"
)

// McpToolCallStatus is the status of an MCP tool call.
type McpToolCallStatus string

const (
	McpToolCallInProgress McpToolCallStatus = "in_progress"
	McpToolCallCompleted  McpToolCallStatus = "completed"
	McpToolCallFailed     McpToolCallStatus = "failed"
)

// MessagePhase classifies an agent message. Providers do not report it
// consistently, so an empty phase means "unknown".
type MessagePhase string

const (
	// MessagePhaseCommentary is mid-turn narration, such as progress updates.
	MessagePhaseCommentary MessagePhase = "commentary"
	// MessagePhasePartialAnswer is answer text that more output may follow.
	MessagePhasePartialAnswer MessagePhase = "partial_answer"
	// MessagePhaseFinalAnswer is the agent's final answer for the turn.
	MessagePhaseFinalAnswer MessagePhase = "final_answer"
)

// CollabToolCallStatus is the status of a collab tool call.
type CollabToolCallStatus string

const (
	CollabToolCallInProgress  CollabToolCallStatus = "in_progress"
	CollabToolCallCompleted   CollabToolCallStatus = "completed"
	CollabToolCallFailed      CollabToolCallStatus = "failed"
	CollabToolCallInterrupted CollabToolCallStatus = "interrupted"
)

// CollabTool identifies a collab tool.
type CollabTool string

const (
	CollabToolSpawnAgent     CollabTool = "spawn_agent"
	CollabToolSendInput      CollabTool = "send_input"
	CollabToolWait           CollabTool = "wait"
	CollabToolCloseAgent     CollabTool = "close_agent"
	CollabToolSendMessage    CollabTool = "send_message"
	CollabToolFollowupTask   CollabTool = "followup_task"
	CollabToolInterruptAgent CollabTool = "interrupt_agent"
	CollabToolListAgents     CollabTool = "list_agents"
)

// CollabAgentStatus is the status of a collab agent.
type CollabAgentStatus string

const (
	CollabAgentPendingInit CollabAgentStatus = "pending_init"
	CollabAgentRunning     CollabAgentStatus = "running"
	CollabAgentInterrupted CollabAgentStatus = "interrupted"
	CollabAgentCompleted   CollabAgentStatus = "completed"
	CollabAgentErrored     CollabAgentStatus = "errored"
	CollabAgentShutdown    CollabAgentStatus = "shutdown"
	CollabAgentNotFound    CollabAgentStatus = "not_found"
)

// SubAgentActivityKind is what happened to a sub-agent.
type SubAgentActivityKind string

const (
	SubAgentInteracted  SubAgentActivityKind = "interacted"
	SubAgentInterrupted SubAgentActivityKind = "interrupted"
	SubAgentCompleted   SubAgentActivityKind = "completed"
)

// WebSearchActionType is the operation a web search performed.
type WebSearchActionType string

const (
	WebSearchActionSearch     WebSearchActionType = "search"
	WebSearchActionOpenPage   WebSearchActionType = "open_page"
	WebSearchActionFindInPage WebSearchActionType = "find_in_page"
	WebSearchActionOther      WebSearchActionType = "other"
)

// ErrorSeverity qualifies an ErrorItem.
type ErrorSeverity string

// ErrorSeverityWarning marks an ErrorItem that is only a warning.
const ErrorSeverityWarning ErrorSeverity = "warning"

// ThreadItem is implemented by every item that can appear in a thread.
//
// Use a type switch to access the concrete payload:
//
//	switch it := item.(type) {
//	case *types.AgentMessageItem:
//	    fmt.Println(it.Text)
//	case *types.CommandExecutionItem:
//	    fmt.Println(it.Command, it.Status)
//	}
type ThreadItem interface {
	// ItemType returns the type discriminator (e.g. "agent_message").
	ItemType() string
	// ItemID returns the unique id of the item within the thread.
	ItemID() string
}

// AgentMessageItem is a response from the agent. Either natural-language text
// or JSON when structured output is requested.
type AgentMessageItem struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Text string `json:"text"`
	// Phase is the message phase; empty when the model does not report one.
	Phase MessagePhase `json:"phase,omitempty"`
}

func (i *AgentMessageItem) ItemType() string { return ItemTypeAgentMessage }
func (i *AgentMessageItem) ItemID() string   { return i.ID }

// ReasoningItem is the agent's reasoning summary.
type ReasoningItem struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Text string `json:"text"`
}

func (i *ReasoningItem) ItemType() string { return ItemTypeReasoning }
func (i *ReasoningItem) ItemID() string   { return i.ID }

// CommandExecutionItem is a command executed by the agent.
type CommandExecutionItem struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	// Command is the command line executed by the agent.
	Command string `json:"command"`
	// AggregatedOutput is the stdout and stderr captured while the command ran.
	AggregatedOutput string `json:"aggregated_output"`
	// ExitCode is set when the command exits; nil while still running.
	ExitCode *int `json:"exit_code,omitempty"`
	// Status is the current status of the command execution.
	Status CommandExecutionStatus `json:"status"`
}

func (i *CommandExecutionItem) ItemType() string { return ItemTypeCommandExecution }
func (i *CommandExecutionItem) ItemID() string   { return i.ID }

// FileUpdateChange is a single file change within a patch.
type FileUpdateChange struct {
	Path string `json:"path"`
	// PathURI is the environment-qualified source path, when known.
	PathURI string `json:"path_uri,omitempty"`
	// MovePathURI is the environment-qualified rename destination, when known.
	MovePathURI string          `json:"move_path_uri,omitempty"`
	Kind        PatchChangeKind `json:"kind"`
}

// FileChangeItem is a set of file changes by the agent. Emitted once the
// patch succeeds or fails.
type FileChangeItem struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	// Changes are the individual file changes that comprise the patch.
	Changes []FileUpdateChange `json:"changes"`
	// Status reports whether the patch ultimately succeeded or failed.
	Status PatchApplyStatus `json:"status"`
}

func (i *FileChangeItem) ItemType() string { return ItemTypeFileChange }
func (i *FileChangeItem) ItemID() string   { return i.ID }

// McpToolCallResult is the result payload returned by an MCP server. It can
// accompany a failed call when the tool itself reported the error.
type McpToolCallResult struct {
	Content           []json.RawMessage `json:"content"`
	Meta              json.RawMessage   `json:"_meta,omitempty"`
	StructuredContent json.RawMessage   `json:"structured_content,omitempty"`
}

// McpToolCallError is the error reported for a failed MCP tool call.
type McpToolCallError struct {
	Message string `json:"message"`
}

// McpToolCallItem represents a call to an MCP tool. The item starts when the
// invocation is dispatched and completes when the MCP server reports success
// or failure.
type McpToolCallItem struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	// Server is the name of the MCP server handling the request.
	Server string `json:"server"`
	// Tool is the tool invoked on the MCP server.
	Tool string `json:"tool"`
	// Arguments are the arguments forwarded to the tool invocation.
	Arguments json.RawMessage `json:"arguments,omitempty"`
	// Progress is the latest task status message, set on item.updated events.
	Progress string `json:"progress,omitempty"`
	// Result is the result payload when the server returned one, including
	// tool errors.
	Result *McpToolCallResult `json:"result,omitempty"`
	// Error is the error reported for failed calls.
	Error *McpToolCallError `json:"error,omitempty"`
	// Status is the current status of the tool invocation.
	Status McpToolCallStatus `json:"status"`
}

func (i *McpToolCallItem) ItemType() string { return ItemTypeMcpToolCall }
func (i *McpToolCallItem) ItemID() string   { return i.ID }

// CollabAgentState is the last known state of a collab agent.
type CollabAgentState struct {
	Status  CollabAgentStatus `json:"status"`
	Message *string           `json:"message,omitempty"`
}

// CollabToolCallItem is a call to a collab tool. It starts when the tool is
// invoked and completes when the tool reports success or failure.
type CollabToolCallItem struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	// Tool is the collab tool invoked.
	Tool CollabTool `json:"tool"`
	// SenderThreadID is the thread that issued the call.
	SenderThreadID string `json:"sender_thread_id"`
	// ReceiverThreadIDs are the threads targeted by the call.
	ReceiverThreadIDs []string `json:"receiver_thread_ids"`
	// Prompt is the prompt sent to the agent, if any.
	Prompt *string `json:"prompt,omitempty"`
	// AgentsStates maps receiver thread ids to their last known state.
	AgentsStates map[string]CollabAgentState `json:"agents_states"`
	// Status is the current status of the call.
	Status CollabToolCallStatus `json:"status"`
}

func (i *CollabToolCallItem) ItemType() string { return ItemTypeCollabToolCall }
func (i *CollabToolCallItem) ItemID() string   { return i.ID }

// WebSearchAction is the operation performed by a web search. Which fields are
// set depends on Type.
type WebSearchAction struct {
	Type WebSearchActionType `json:"type"`
	// Query and Queries are set for WebSearchActionSearch.
	Query   string   `json:"query,omitempty"`
	Queries []string `json:"queries,omitempty"`
	// URL is set for WebSearchActionOpenPage and WebSearchActionFindInPage.
	URL string `json:"url,omitempty"`
	// Pattern is set for WebSearchActionFindInPage.
	Pattern string `json:"pattern,omitempty"`
}

// WebSearchItem captures a web search request. Completes when results are
// returned to the agent.
type WebSearchItem struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	// CallID is the search call id. Older CLIs omit it and report the call id
	// as ID instead.
	CallID string `json:"call_id,omitempty"`
	Query  string `json:"query"`
	// Action is the operation performed; nil on older CLIs.
	Action *WebSearchAction `json:"action,omitempty"`
	// Results are the raw JSON results, when the search returned them.
	Results []json.RawMessage `json:"results,omitempty"`
}

func (i *WebSearchItem) ItemType() string { return ItemTypeWebSearch }
func (i *WebSearchItem) ItemID() string   { return i.ID }

// TodoItem is an entry in the agent's to-do list.
type TodoItem struct {
	Text      string `json:"text"`
	Completed bool   `json:"completed"`
}

// TodoListItem tracks the agent's running to-do list. Starts when the plan is
// issued, updates as steps change, and completes when the turn ends.
type TodoListItem struct {
	ID    string     `json:"id"`
	Type  string     `json:"type"`
	Items []TodoItem `json:"items"`
}

func (i *TodoListItem) ItemType() string { return ItemTypeTodoList }
func (i *TodoListItem) ItemID() string   { return i.ID }

// ErrorItem describes a non-fatal error or warning surfaced as an item.
type ErrorItem struct {
	ID      string `json:"id"`
	Type    string `json:"type"`
	Message string `json:"message"`
	// Severity is ErrorSeverityWarning for warnings, otherwise empty.
	Severity ErrorSeverity `json:"severity,omitempty"`
}

func (i *ErrorItem) ItemType() string { return ItemTypeError }
func (i *ErrorItem) ItemID() string   { return i.ID }

// ToolCallItem is a tool attempt that has no richer item type. Its inputs and
// outputs are not reported.
type ToolCallItem struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Tool string `json:"tool"`
}

func (i *ToolCallItem) ItemType() string { return ItemTypeToolCall }
func (i *ToolCallItem) ItemID() string   { return i.ID }

// FunctionCallOutputItem is a named result supplied to the thread, independent
// of a new tool invocation.
type FunctionCallOutputItem struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Name string `json:"name"`
}

func (i *FunctionCallOutputItem) ItemType() string { return ItemTypeFunctionCallOutput }
func (i *FunctionCallOutputItem) ItemID() string   { return i.ID }

// HookPromptItem reports that a hook added a prompt. Its text is not reported.
type HookPromptItem struct {
	ID   string `json:"id"`
	Type string `json:"type"`
}

func (i *HookPromptItem) ItemType() string { return ItemTypeHookPrompt }
func (i *HookPromptItem) ItemID() string   { return i.ID }

// SubAgentActivityItem reports activity of a sub-agent. Spawns are reported as
// CollabToolCallItem instead.
type SubAgentActivityItem struct {
	ID   string               `json:"id"`
	Type string               `json:"type"`
	Kind SubAgentActivityKind `json:"kind"`
}

func (i *SubAgentActivityItem) ItemType() string { return ItemTypeSubAgentActivity }
func (i *SubAgentActivityItem) ItemID() string   { return i.ID }

// UnknownItem is returned for item types this SDK does not know about yet,
// so that newer CLI versions do not break consumers. Raw holds the original
// JSON payload.
type UnknownItem struct {
	ID   string
	Type string
	Raw  json.RawMessage
}

func (i *UnknownItem) ItemType() string { return i.Type }
func (i *UnknownItem) ItemID() string   { return i.ID }

// ParseThreadItem decodes a single thread item from its JSON representation.
// Unknown item types are returned as *UnknownItem rather than an error.
func ParseThreadItem(data []byte) (ThreadItem, error) {
	var probe struct {
		ID   string `json:"id"`
		Type string `json:"type"`
	}
	if err := json.Unmarshal(data, &probe); err != nil {
		return nil, &ParseError{Line: string(data), Err: err}
	}

	var item ThreadItem
	switch probe.Type {
	case ItemTypeAgentMessage:
		item = &AgentMessageItem{}
	case ItemTypeReasoning:
		item = &ReasoningItem{}
	case ItemTypeCommandExecution:
		item = &CommandExecutionItem{}
	case ItemTypeFileChange:
		item = &FileChangeItem{}
	case ItemTypeMcpToolCall:
		item = &McpToolCallItem{}
	case ItemTypeCollabToolCall:
		item = &CollabToolCallItem{}
	case ItemTypeWebSearch:
		item = &WebSearchItem{}
	case ItemTypeTodoList:
		item = &TodoListItem{}
	case ItemTypeError:
		item = &ErrorItem{}
	case ItemTypeToolCall:
		item = &ToolCallItem{}
	case ItemTypeFunctionCallOutput:
		item = &FunctionCallOutputItem{}
	case ItemTypeHookPrompt:
		item = &HookPromptItem{}
	case ItemTypeSubAgentActivity:
		item = &SubAgentActivityItem{}
	case "":
		return nil, &ParseError{Line: string(data), Err: fmt.Errorf("item is missing \"type\"")}
	default:
		raw := make(json.RawMessage, len(data))
		copy(raw, data)
		return &UnknownItem{ID: probe.ID, Type: probe.Type, Raw: raw}, nil
	}

	if err := json.Unmarshal(data, item); err != nil {
		return nil, &ParseError{Line: string(data), Err: err}
	}
	return item, nil
}
