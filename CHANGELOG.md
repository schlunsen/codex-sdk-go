# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and this project
adheres to [Semantic Versioning](https://semver.org/).

## [Unreleased]

## [0.5.0] - 2027-01-01

### Added
- `appserver` package: a client for `codex app-server`, the two-way protocol
  the TypeScript SDK now uses. It starts the process, performs the handshake,
  and provides `Call`, `Notify`, `Notifications` and an `OnRequest` handler for
  server requests such as approvals. Parameters and results are untyped JSON.
- `examples/app_server`, which streams a turn's text as it is written.

## [0.4.0] - 2027-01-01

Brings event and item types up to date with codex CLI 0.180.0.

### Added
- Typed `ToolCallItem`, `FunctionCallOutputItem`, `HookPromptItem` and
  `SubAgentActivityItem`.
- `WebSearchItem.CallID`, `Action` and `Results`; `McpToolCallItem.Progress`;
  `FileUpdateChange.PathURI` and `MovePathURI`; `ErrorItem.Severity`.
- `CommandExecutionDeclined`, `PatchApplyInProgress`,
  `CollabToolCallInterrupted`, `WebSearchIndexed`, and the `send_message`,
  `followup_task`, `interrupt_agent` and `list_agents` collab tools.

### Changed
- `tool_call`, `function_call_output`, `hook_prompt` and `sub_agent_activity`
  items no longer decode to `*types.UnknownItem`. Update any code that matches
  them there.

## [0.3.1] - 2027-01-01

### Fixed
- `Thread.Run` no longer discards a completed turn because codex reported an
  `error` event it then recovered from, such as a reconnect.
- `Turn.FinalResponse` follows the TypeScript SDK's rules: the last
  `final_answer` message, otherwise the last message without a phase.
  Commentary and partial answers are no longer returned as the final response.
- An `error` event followed by a clean exit without a terminal turn event now
  matches both `ErrIncompleteTurn` and `*types.ThreadStreamError`.

### Added
- `AgentMessageItem.Phase` and `types.MessagePhase`, needed for the above.

## [0.3.0] - 2026-10-09

### Added
- `TurnOptions.CyberAccessProgram` (`standard`, `daybreak_blue`, `daybreak_red`)
  and `WithCyberAccessProgram`, passed per turn as `--cyber-access-program`.
  Experimental; mirrors `cyberAccessProgram` in the TypeScript SDK
  (openai/codex#49939).

## [0.2.0] - 2026-10-03

### Added
- Typed `CollabToolCallItem` (`collab_tool_call`) with `CollabTool`,
  `CollabToolCallStatus` and `CollabAgentStatus`, matching newer codex CLI output.

## [0.1.2] - 2026-09-06

### Fixed
- `StreamedTurn.Close` no longer blocks when a terminal event is waiting behind
  a full event buffer, and continues draining output during session persistence.
- Oversized JSONL output terminates the child process and preserves the scanner
  error instead of waiting indefinitely for a blocked writer.
- Clean process exits without a terminal turn event return `ErrIncompleteTurn`
  from both collected and streamed turns.
- Relative working directories resolve once, avoiding applying the directory
  twice through the process working directory and `--cd`.

## [0.1.1] - 2026-09-06

### Added
- `StreamedTurn.Close` to release a streamed turn without cancelling the
  caller's context: kills the codex process while the turn is in progress,
  or waits for a clean exit once `turn.completed` / `turn.failed` was delivered
- `types.IsConfigError` helper, matching the other `Is*` error helpers
- `codex.ErrClosed`, returned by `StreamedTurn.Err`/`Close` when `Close` stopped
  an in-progress turn, so it is distinguishable from the caller's own context
  being cancelled

### Changed
- On Unix, codex now runs in its own process group and cancellation sends
  `SIGINT` to that group (codex aborts the turn and kills the shell command it
  is running), escalating to `SIGKILL` after one second. Agent-spawned
  commands no longer outlive a cancelled turn, and cancellation no longer
  waits out `WaitDelay` on a pipe held by a grandchild.
- `Thread.Run` returns the context error if the context was cancelled before
  `turn.completed` arrived, even when codex exited cleanly.

## [0.1.0] - 2026-09-06

Initial release. Feature parity with `@openai/codex-sdk` (TypeScript).

### Added
- `codex.New`, `Codex.StartThread`, `Codex.ResumeThread`
- `Thread.Run` / `Thread.RunInputs` returning a completed `Turn`
- `Thread.RunStreamed` / `Thread.RunStreamedInputs` streaming `types.ThreadEvent`s over a channel
- Typed events (`thread.started`, `turn.*`, `item.*`, `error`) and items
  (`agent_message`, `reasoning`, `command_execution`, `file_change`,
  `mcp_tool_call`, `web_search`, `todo_list`, `error`) with forward-compatible
  `UnknownEvent` / `UnknownItem`
- Thread options: model, sandbox mode, working directory, additional
  directories, skip git repo check, reasoning effort, network access, web
  search mode, approval policy, thread source
- Turn options: JSON output schema (`--output-schema`)
- Structured `--config` overrides flattened to TOML literals, plus raw overrides
- Explicit environment control, `CODEX_API_KEY` injection, `openai_base_url` override
- Local image inputs (`--image`)
- Context-based cancellation that kills the codex process
- Codex CLI discovery via `CODEX_PATH`, `PATH`, and common install locations
- Typed errors: `CLINotFoundError`, `ExecError`, `TurnFailedError`,
  `ThreadStreamError`, `ParseError`, `ConfigError`

[Unreleased]: https://github.com/schlunsen/codex-sdk-go/compare/v0.5.0...HEAD
[0.5.0]: https://github.com/schlunsen/codex-sdk-go/compare/v0.4.0...v0.5.0
[0.4.0]: https://github.com/schlunsen/codex-sdk-go/compare/v0.3.1...v0.4.0
[0.3.1]: https://github.com/schlunsen/codex-sdk-go/compare/v0.3.0...v0.3.1
[0.3.0]: https://github.com/schlunsen/codex-sdk-go/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/schlunsen/codex-sdk-go/compare/v0.1.2...v0.2.0
[0.1.2]: https://github.com/schlunsen/codex-sdk-go/compare/v0.1.1...v0.1.2
[0.1.1]: https://github.com/schlunsen/codex-sdk-go/compare/v0.1.0...v0.1.1
[0.1.0]: https://github.com/schlunsen/codex-sdk-go/releases/tag/v0.1.0
