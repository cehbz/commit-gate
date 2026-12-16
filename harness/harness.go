// Package harness owns the Claude Code hook JSON shapes.
package harness

import (
	"bytes"
	"encoding/json"
	"io"
)

type ToolInput struct {
	Command      string `json:"command"`
	FilePath     string `json:"file_path"`
	NotebookPath string `json:"notebook_path"`
}

type PreToolUseInput struct {
	SessionID string    `json:"session_id"`
	ToolName  string    `json:"tool_name"`
	ToolInput ToolInput `json:"tool_input"`
	CWD       string    `json:"cwd"`
}

// Path returns the file path for file-tool calls (file_path, else notebook_path).
func (in PreToolUseInput) Path() string {
	if in.ToolInput.FilePath != "" {
		return in.ToolInput.FilePath
	}
	return in.ToolInput.NotebookPath
}

func ParseInput(r io.Reader) (PreToolUseInput, error) {
	var in PreToolUseInput
	err := json.NewDecoder(r).Decode(&in)
	return in, err
}

type denyOut struct {
	HookEventName            string `json:"hookEventName"`
	PermissionDecision       string `json:"permissionDecision"`
	PermissionDecisionReason string `json:"permissionDecisionReason"`
}

type allowOut struct {
	HookEventName      string `json:"hookEventName"`
	PermissionDecision string `json:"permissionDecision"`
	AdditionalContext  string `json:"additionalContext"`
}

type sessionOut struct {
	HookEventName     string `json:"hookEventName"`
	AdditionalContext string `json:"additionalContext"`
}

type envelope struct {
	SystemMessage      string `json:"systemMessage,omitempty"`
	HookSpecificOutput any    `json:"hookSpecificOutput,omitempty"`
}

// marshal emits compact one-line JSON with a trailing newline and NO HTML
// escaping, so & < > stay literal, as jq emits them.
func marshal(e envelope) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(e); err != nil {
		return []byte(`{"hookSpecificOutput":{"hookEventName":"PreToolUse","permissionDecision":"deny","permissionDecisionReason":"commit-gate: internal encoding error"}}` + "\n")
	}
	return b.Bytes()
}

func Deny(reason string) []byte {
	return marshal(envelope{HookSpecificOutput: denyOut{HookEventName: "PreToolUse", PermissionDecision: "deny", PermissionDecisionReason: reason}})
}

func AllowContext(ctx string) []byte {
	return marshal(envelope{HookSpecificOutput: allowOut{HookEventName: "PreToolUse", PermissionDecision: "allow", AdditionalContext: ctx}})
}

func SessionContext(ctx string) []byte {
	return marshal(envelope{HookSpecificOutput: sessionOut{HookEventName: "SessionStart", AdditionalContext: ctx}})
}

// SessionNotice is SessionContext plus a systemMessage shown to the user.
func SessionNotice(ctx, userMsg string) []byte {
	return marshal(envelope{SystemMessage: userMsg, HookSpecificOutput: sessionOut{HookEventName: "SessionStart", AdditionalContext: ctx}})
}

// PostToolUseInput is Claude Code's PostToolUse or PostToolUseFailure hook
// input: a succeeding call's tool_response, or a failing call's error text
// (for Bash, "Exit code N\n" and the merged output) with no tool_response.
type PostToolUseInput struct {
	SessionID     string          `json:"session_id"`
	CWD           string          `json:"cwd"`
	HookEventName string          `json:"hook_event_name"`
	ToolName      string          `json:"tool_name"`
	ToolInput     ToolInput       `json:"tool_input"`
	ToolResponse  json.RawMessage `json:"tool_response"`
	Error         string          `json:"error"`
}

// BashResponse is a Bash call's tool_response. A command run in the
// background, or moved there, names its output file.
type BashResponse struct {
	Stdout               string `json:"stdout"`
	Stderr               string `json:"stderr"`
	BackgroundOutputPath string `json:"backgroundOutputPath"`
}

// ReadResponse is a Read call's tool_response; a text file's content is in
// File.Content.
type ReadResponse struct {
	File struct {
		FilePath string `json:"filePath"`
		Content  string `json:"content"`
	} `json:"file"`
}

func ParsePostInput(r io.Reader) (PostToolUseInput, error) {
	var in PostToolUseInput
	err := json.NewDecoder(r).Decode(&in)
	return in, err
}

// Bash decodes a Bash call's tool_response; a failing call has none.
func (in PostToolUseInput) Bash() (BashResponse, error) {
	var b BashResponse
	err := decodeResponse(in.ToolResponse, &b)
	return b, err
}

// Read decodes a Read call's tool_response; a failing call has none.
func (in PostToolUseInput) Read() (ReadResponse, error) {
	var r ReadResponse
	err := decodeResponse(in.ToolResponse, &r)
	return r, err
}

func decodeResponse(raw json.RawMessage, v any) error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	return json.Unmarshal(raw, v)
}

type postOut struct {
	HookEventName     string `json:"hookEventName"`
	AdditionalContext string `json:"additionalContext"`
}

// PostNotice is a PostToolUse or PostToolUseFailure output (event names
// which): ctx for the model, userMsg shown to the user.
func PostNotice(event, ctx, userMsg string) []byte {
	return marshal(envelope{SystemMessage: userMsg, HookSpecificOutput: postOut{HookEventName: event, AdditionalContext: ctx}})
}

// UserNotice is a hook output holding only a message shown to the user.
func UserNotice(userMsg string) []byte {
	return marshal(envelope{SystemMessage: userMsg})
}
