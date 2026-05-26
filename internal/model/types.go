// Package model defines the core domain types shared across the gh-copilot-verify packages.
//
// These types describe the data parsed from a Copilot CLI session JSONL file plus the
// derived view used by the detector and renderers.
package model

import (
	"encoding/json"
	"time"
)

// RawEvent is one line of the session JSONL file.
//
// The Copilot CLI writes one JSON object per line under
// ~/.copilot/session-state/<session-id>.jsonl. We keep Data as a json.RawMessage
// so each event type can be decoded lazily by the reader.
type RawEvent struct {
	Type      string          `json:"type"`
	ID        string          `json:"id"`
	Timestamp time.Time       `json:"timestamp"`
	ParentID  string          `json:"parentId,omitempty"`
	Data      json.RawMessage `json:"data"`
}

// SessionStartData is the payload of a "session.start" event.
type SessionStartData struct {
	SessionID      string    `json:"sessionId"`
	Version        int       `json:"version"`
	Producer       string    `json:"producer"`
	CopilotVersion string    `json:"copilotVersion"`
	StartTime      time.Time `json:"startTime"`
}

// UserMessageData is the payload of a "user.message" event.
type UserMessageData struct {
	Content     string `json:"content"`
	Attachments []any  `json:"attachments"`
}

// ToolStartData is the payload of a "tool.execution_start" event.
type ToolStartData struct {
	ToolCallID string         `json:"toolCallId"`
	ToolName   string         `json:"toolName"`
	Arguments  map[string]any `json:"arguments"`
}

// ToolCompleteResult is the inner result object of a "tool.execution_complete" event.
type ToolCompleteResult struct {
	Content string `json:"content"`
}

// ToolCompleteData is the payload of a "tool.execution_complete" event.
type ToolCompleteData struct {
	ToolCallID string             `json:"toolCallId"`
	Success    bool               `json:"success"`
	Result     ToolCompleteResult `json:"result"`
}

// SessionMeta is high-level information about a session.
type SessionMeta struct {
	SessionID      string
	Producer       string
	CopilotVersion string
	StartTime      time.Time
	EndTime        time.Time
	UserPrompts    []string // one entry per user.message in chronological order
	FilePath       string   // absolute path to the .jsonl file on disk
}

// ToolExecution is one tool invocation, with its start and completion paired together.
//
// If the session ended before a tool completed, CompletedAt will be the zero value and
// Success will be false; callers can detect this via Completed().
type ToolExecution struct {
	ToolCallID  string
	ToolName    string
	Arguments   map[string]any
	StartedAt   time.Time
	CompletedAt time.Time
	Success     bool
	Result      string // raw content from result.content
	ResultSHA   string // sha256 hex digest of Result
}

// Completed reports whether the execution has a matching tool.execution_complete event.
func (t ToolExecution) Completed() bool {
	return !t.CompletedAt.IsZero()
}

// Duration returns CompletedAt - StartedAt, or 0 if the execution did not complete.
func (t ToolExecution) Duration() time.Duration {
	if !t.Completed() {
		return 0
	}
	return t.CompletedAt.Sub(t.StartedAt)
}

// Session holds the parsed session metadata and all tool executions in chronological order.
type Session struct {
	Meta           SessionMeta
	ToolExecutions []ToolExecution
}

// Severity classifies a SuspiciousFlag.
type Severity string

const (
	SeverityInfo    Severity = "info"
	SeverityWarning Severity = "warning"
	SeverityError   Severity = "error"
)

// SuspiciousFlag describes a heuristic concern about a test run.
//
// Code is a stable machine-readable identifier (e.g. "ZERO_TESTS"); Message is
// a human-readable explanation suitable for display.
type SuspiciousFlag struct {
	Code     string
	Severity Severity
	Message  string
}

// TestRun is a ToolExecution that the detector has identified as a test invocation.
type TestRun struct {
	Execution ToolExecution

	// Runner is a short identifier such as "dotnet test", "pytest", "go test".
	Runner string

	// Command is the test command line as observed (without the surrounding shell wrapper).
	Command string

	// Counts: -1 means "not parsed / unknown".
	Passed  int
	Failed  int
	Skipped int
	Total   int

	// TrxPaths lists any TRX/JUnit XML result file paths mentioned in the output.
	TrxPaths []string

	// Flags is the list of suspicious-pattern findings for this run.
	Flags []SuspiciousFlag
}

// HasCounts returns true when at least one of Passed/Failed/Skipped/Total was successfully parsed.
func (r TestRun) HasCounts() bool {
	return r.Passed >= 0 || r.Failed >= 0 || r.Skipped >= 0 || r.Total >= 0
}

// MaxSeverity returns the most severe flag severity attached to this run, or empty string if none.
func (r TestRun) MaxSeverity() Severity {
	var max Severity
	rank := map[Severity]int{SeverityInfo: 1, SeverityWarning: 2, SeverityError: 3}
	for _, f := range r.Flags {
		if rank[f.Severity] > rank[max] {
			max = f.Severity
		}
	}
	return max
}
