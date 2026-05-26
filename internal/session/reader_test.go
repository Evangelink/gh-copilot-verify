package session

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLoadSession_SampleSession(t *testing.T) {
	path := filepath.Join("..", "..", "testdata", "sample-session.jsonl")

	session, err := LoadSession(path)
	if err != nil {
		t.Fatalf("LoadSession() error = %v", err)
	}

	wantStart := mustParseTime(t, "2026-05-25T10:00:00.000Z")
	if session.Meta.SessionID != "sample-0001" {
		t.Fatalf("SessionID = %q, want %q", session.Meta.SessionID, "sample-0001")
	}
	if session.Meta.CopilotVersion != "0.0.999" {
		t.Fatalf("CopilotVersion = %q, want %q", session.Meta.CopilotVersion, "0.0.999")
	}
	if !session.Meta.StartTime.Equal(wantStart) {
		t.Fatalf("StartTime = %s, want %s", session.Meta.StartTime, wantStart)
	}
	if len(session.Meta.UserPrompts) != 1 {
		t.Fatalf("UserPrompts length = %d, want 1", len(session.Meta.UserPrompts))
	}
	if session.Meta.UserPrompts[0] != "Add tests for Foo.cs and run them" {
		t.Fatalf("first prompt = %q", session.Meta.UserPrompts[0])
	}

	wantIDs := []string{"call-1", "call-2", "call-3", "call-4", "call-5"}
	wantDurations := []time.Duration{3 * time.Second, 2 * time.Second, 3 * time.Second, time.Second, time.Second}
	if len(session.ToolExecutions) != len(wantIDs) {
		t.Fatalf("ToolExecutions length = %d, want %d", len(session.ToolExecutions), len(wantIDs))
	}

	for index, execution := range session.ToolExecutions {
		if execution.ToolCallID != wantIDs[index] {
			t.Fatalf("ToolExecutions[%d].ToolCallID = %q, want %q", index, execution.ToolCallID, wantIDs[index])
		}
		if execution.ResultSHA == "" {
			t.Fatalf("ToolExecutions[%d].ResultSHA is empty", index)
		}
		if execution.ResultSHA != sha256String(execution.Result) {
			t.Fatalf("ToolExecutions[%d].ResultSHA = %q, want %q", index, execution.ResultSHA, sha256String(execution.Result))
		}
		if execution.Duration() != wantDurations[index] {
			t.Fatalf("ToolExecutions[%d].Duration() = %s, want %s", index, execution.Duration(), wantDurations[index])
		}
	}
}

func TestLoadSession_OrphanStart_IsIncomplete(t *testing.T) {
	path := writeSessionFile(t, t.TempDir(), "orphan-start", strings.Join([]string{
		`{"type":"session.start","data":{"sessionId":"orphan-start","version":1,"producer":"copilot-agent","copilotVersion":"1.0.0","startTime":"2026-05-25T10:00:00Z"},"id":"start","timestamp":"2026-05-25T10:00:00Z"}`,
		`{"type":"tool.execution_start","data":{"toolCallId":"call-start","toolName":"powershell","arguments":{"command":"go test ./..."}},"id":"tool-start","timestamp":"2026-05-25T10:00:01Z"}`,
	}, "\n"))

	session, err := LoadSession(path)
	if err != nil {
		t.Fatalf("LoadSession() error = %v", err)
	}

	if len(session.ToolExecutions) != 1 {
		t.Fatalf("ToolExecutions length = %d, want 1", len(session.ToolExecutions))
	}

	execution := session.ToolExecutions[0]
	if execution.Completed() {
		t.Fatalf("Completed() = true, want false")
	}
	if execution.Success {
		t.Fatalf("Success = true, want false")
	}
	if execution.Duration() != 0 {
		t.Fatalf("Duration() = %s, want 0", execution.Duration())
	}
}

func TestLoadSession_OrphanComplete_StillAppears(t *testing.T) {
	path := writeSessionFile(t, t.TempDir(), "orphan-complete", `{"type":"tool.execution_complete","data":{"toolCallId":"call-complete","success":true,"result":{"content":"done"}},"id":"tool-complete","timestamp":"2026-05-25T10:00:02Z"}`)

	session, err := LoadSession(path)
	if err != nil {
		t.Fatalf("LoadSession() error = %v", err)
	}

	if len(session.ToolExecutions) != 1 {
		t.Fatalf("ToolExecutions length = %d, want 1", len(session.ToolExecutions))
	}

	execution := session.ToolExecutions[0]
	if execution.ToolCallID != "call-complete" {
		t.Fatalf("ToolCallID = %q, want call-complete", execution.ToolCallID)
	}
	if !execution.Completed() {
		t.Fatalf("Completed() = false, want true")
	}
	if !execution.StartedAt.IsZero() {
		t.Fatalf("StartedAt = %s, want zero", execution.StartedAt)
	}
	if execution.Result != "done" {
		t.Fatalf("Result = %q, want done", execution.Result)
	}
}

func TestLoadSession_MalformedLine_IsSkipped(t *testing.T) {
	path := writeSessionFile(t, t.TempDir(), "malformed", strings.Join([]string{
		`{"type":"session.start","data":{"sessionId":"malformed","version":1,"producer":"copilot-agent","copilotVersion":"1.0.0","startTime":"2026-05-25T10:00:00Z"},"id":"start","timestamp":"2026-05-25T10:00:00Z"}`,
		`not-json`,
		`{"type":"user.message","data":{"content":"keep this","attachments":[]},"id":"user","timestamp":"2026-05-25T10:00:01Z"}`,
	}, "\n"))

	session, err := LoadSession(path)
	if err != nil {
		t.Fatalf("LoadSession() error = %v", err)
	}

	if session.Meta.SessionID != "malformed" {
		t.Fatalf("SessionID = %q, want malformed", session.Meta.SessionID)
	}
	if len(session.Meta.UserPrompts) != 1 || session.Meta.UserPrompts[0] != "keep this" {
		t.Fatalf("UserPrompts = %#v, want [keep this]", session.Meta.UserPrompts)
	}
}

func TestListSessions_ReturnsMostRecentlyModifiedFirst(t *testing.T) {
	dir := t.TempDir()
	oldest := writeSessionFile(t, dir, "oldest", minimalSessionStartLine("oldest"))
	newest := writeSessionFile(t, dir, "newest", minimalSessionStartLine("newest"))
	middle := writeSessionFile(t, dir, "middle", minimalSessionStartLine("middle"))
	setModTime(t, oldest, mustParseTime(t, "2026-05-25T10:00:00Z"))
	setModTime(t, middle, mustParseTime(t, "2026-05-25T11:00:00Z"))
	setModTime(t, newest, mustParseTime(t, "2026-05-25T12:00:00Z"))

	summaries, err := ListSessions(dir, 0)
	if err != nil {
		t.Fatalf("ListSessions() error = %v", err)
	}

	want := []string{"newest", "middle", "oldest"}
	if len(summaries) != len(want) {
		t.Fatalf("summaries length = %d, want %d", len(summaries), len(want))
	}
	for index, summary := range summaries {
		if summary.SessionID != want[index] {
			t.Fatalf("summaries[%d].SessionID = %q, want %q", index, summary.SessionID, want[index])
		}
	}
}

func TestResolveSession(t *testing.T) {
	dir := t.TempDir()
	alphaOne := writeSessionFile(t, dir, "alpha-one", minimalSessionStartLine("alpha-one"))
	alphaTwo := writeSessionFile(t, dir, "alpha-two", minimalSessionStartLine("alpha-two"))
	bravo := writeSessionFile(t, dir, "bravo", minimalSessionStartLine("bravo"))
	setModTime(t, alphaOne, mustParseTime(t, "2026-05-25T10:00:00Z"))
	setModTime(t, alphaTwo, mustParseTime(t, "2026-05-25T11:00:00Z"))
	setModTime(t, bravo, mustParseTime(t, "2026-05-25T12:00:00Z"))

	resolved, err := ResolveSession(dir, "last")
	if err != nil {
		t.Fatalf("ResolveSession(last) error = %v", err)
	}
	if resolved != bravo {
		t.Fatalf("ResolveSession(last) = %q, want %q", resolved, bravo)
	}

	resolved, err = ResolveSession(dir, "alpha-one")
	if err != nil {
		t.Fatalf("ResolveSession(alpha-one) error = %v", err)
	}
	if resolved != alphaOne {
		t.Fatalf("ResolveSession(alpha-one) = %q, want %q", resolved, alphaOne)
	}

	resolved, err = ResolveSession(dir, "bra")
	if err != nil {
		t.Fatalf("ResolveSession(bra) error = %v", err)
	}
	if resolved != bravo {
		t.Fatalf("ResolveSession(bra) = %q, want %q", resolved, bravo)
	}

	resolved, err = ResolveSession(dir, alphaTwo)
	if err != nil {
		t.Fatalf("ResolveSession(full path) error = %v", err)
	}
	if resolved != alphaTwo {
		t.Fatalf("ResolveSession(full path) = %q, want %q", resolved, alphaTwo)
	}

	_, err = ResolveSession(dir, "alpha")
	if err == nil {
		t.Fatalf("ResolveSession(alpha) error = nil, want ambiguous prefix error")
	}
	if !strings.Contains(err.Error(), "alpha-one") || !strings.Contains(err.Error(), "alpha-two") {
		t.Fatalf("ResolveSession(alpha) error = %q, want both candidates", err.Error())
	}
}

func TestLoadSession_NoParseableEvents_ReturnsError(t *testing.T) {
	path := writeSessionFile(t, t.TempDir(), "empty", "not-json")

	_, err := LoadSession(path)
	if err == nil {
		t.Fatalf("LoadSession() error = nil, want error")
	}
	if !errors.Is(err, os.ErrNotExist) && !strings.Contains(err.Error(), "no parseable events") {
		t.Fatalf("LoadSession() error = %v, want no parseable events", err)
	}
}

func writeSessionFile(t *testing.T, dir string, id string, content string) string {
	t.Helper()

	path := filepath.Join(dir, id+jsonlExtension)
	if err := os.WriteFile(path, []byte(content+"\n"), 0o600); err != nil {
		t.Fatalf("WriteFile(%q) error = %v", path, err)
	}

	return path
}

func setModTime(t *testing.T, path string, modTime time.Time) {
	t.Helper()

	if err := os.Chtimes(path, modTime, modTime); err != nil {
		t.Fatalf("Chtimes(%q) error = %v", path, err)
	}
}

func minimalSessionStartLine(id string) string {
	return `{"type":"session.start","data":{"sessionId":"` + id + `","version":1,"producer":"copilot-agent","copilotVersion":"1.0.0","startTime":"2026-05-25T10:00:00Z"},"id":"start","timestamp":"2026-05-25T10:00:00Z"}`
}

func mustParseTime(t *testing.T, value string) time.Time {
	t.Helper()

	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		t.Fatalf("Parse(%q) error = %v", value, err)
	}

	return parsed
}

func sha256String(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}
