package session

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleEventsContent = `{"timestamp":"2026-05-25T10:00:00.000Z","type":"session.start","data":{"start_time":"2026-05-25T10:00:00.000Z"}}
{"timestamp":"2026-05-25T10:00:01.000Z","type":"user.message","data":{"content":"hello"}}
`

func TestCurrentSessionID_ReturnsEnv(t *testing.T) {
	t.Setenv(currentSessionEnv, "abc-123")
	if got := CurrentSessionID(); got != "abc-123" {
		t.Fatalf("CurrentSessionID() = %q, want %q", got, "abc-123")
	}
}

func TestCurrentSessionID_EmptyWhenUnset(t *testing.T) {
	t.Setenv(currentSessionEnv, "")
	if got := CurrentSessionID(); got != "" {
		t.Fatalf("CurrentSessionID() = %q, want empty", got)
	}
}

func TestSessionIDFromPath(t *testing.T) {
	cases := []struct {
		name string
		path string
		want string
	}{
		{"archived", filepath.Join("dir", "uuid-1.jsonl"), "uuid-1"},
		{"active", filepath.Join("dir", "uuid-2", "events.jsonl"), "uuid-2"},
		{"active uppercase basename", filepath.Join("dir", "uuid-3", "Events.JSONL"), "uuid-3"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sessionIDFromPath(tc.path); got != tc.want {
				t.Fatalf("sessionIDFromPath(%q) = %q, want %q", tc.path, got, tc.want)
			}
		})
	}
}

func TestListSessions_IncludesActiveDirectorySessions(t *testing.T) {
	dir := t.TempDir()

	// Archived session.
	archivedID := "11111111-1111-1111-1111-111111111111"
	mustWriteFile(t, filepath.Join(dir, archivedID+".jsonl"), sampleEventsContent)

	// Active directory session with a lock file.
	activeID := "22222222-2222-2222-2222-222222222222"
	activeDir := filepath.Join(dir, activeID)
	mustMkdir(t, activeDir)
	mustWriteFile(t, filepath.Join(activeDir, "events.jsonl"), sampleEventsContent)
	mustWriteFile(t, filepath.Join(activeDir, "inuse.12345.lock"), "")

	// Directory without events.jsonl should be skipped.
	junkDir := filepath.Join(dir, "junk")
	mustMkdir(t, junkDir)

	summaries, err := ListSessions(dir, 0)
	if err != nil {
		t.Fatalf("ListSessions() error = %v", err)
	}

	if len(summaries) != 2 {
		t.Fatalf("ListSessions() returned %d summaries, want 2", len(summaries))
	}

	byID := map[string]SessionSummary{}
	for _, s := range summaries {
		byID[s.SessionID] = s
	}

	archived, ok := byID[archivedID]
	if !ok {
		t.Fatalf("archived session %s missing from results", archivedID)
	}
	if archived.Active {
		t.Errorf("archived session unexpectedly marked Active")
	}

	active, ok := byID[activeID]
	if !ok {
		t.Fatalf("active session %s missing from results", activeID)
	}
	if !active.Active {
		t.Errorf("active session not marked Active despite inuse lock file")
	}
	if !strings.HasSuffix(active.FilePath, filepath.Join(activeID, "events.jsonl")) {
		t.Errorf("active.FilePath = %q, want suffix %q", active.FilePath, filepath.Join(activeID, "events.jsonl"))
	}
}

func TestHasActiveLock(t *testing.T) {
	dir := t.TempDir()
	if hasActiveLock(dir) {
		t.Fatalf("expected no active lock in empty dir")
	}

	mustWriteFile(t, filepath.Join(dir, "inuse.999.lock"), "")
	if !hasActiveLock(dir) {
		t.Fatalf("expected active lock to be detected")
	}
}

func TestResolveCurrentSession_ActiveDir(t *testing.T) {
	dir := t.TempDir()
	id := "33333333-3333-3333-3333-333333333333"
	activeDir := filepath.Join(dir, id)
	mustMkdir(t, activeDir)
	mustWriteFile(t, filepath.Join(activeDir, "events.jsonl"), sampleEventsContent)

	t.Setenv(currentSessionEnv, id)

	resolved, err := resolveCurrentSession(dir)
	if err != nil {
		t.Fatalf("resolveCurrentSession() error = %v", err)
	}
	if filepath.Base(resolved) != "events.jsonl" || filepath.Base(filepath.Dir(resolved)) != id {
		t.Fatalf("resolveCurrentSession() = %q, want .../%s/events.jsonl", resolved, id)
	}
}

func TestResolveCurrentSession_FallbackToArchived(t *testing.T) {
	dir := t.TempDir()
	id := "44444444-4444-4444-4444-444444444444"
	mustWriteFile(t, filepath.Join(dir, id+".jsonl"), sampleEventsContent)

	t.Setenv(currentSessionEnv, id)

	resolved, err := resolveCurrentSession(dir)
	if err != nil {
		t.Fatalf("resolveCurrentSession() error = %v", err)
	}
	if filepath.Base(resolved) != id+".jsonl" {
		t.Fatalf("resolveCurrentSession() = %q, want %s.jsonl", resolved, id)
	}
}

func TestResolveCurrentSession_EnvUnset(t *testing.T) {
	t.Setenv(currentSessionEnv, "")
	_, err := resolveCurrentSession(t.TempDir())
	if err == nil {
		t.Fatalf("expected error when COPILOT_AGENT_SESSION_ID is unset")
	}
	if !strings.Contains(err.Error(), "COPILOT_AGENT_SESSION_ID") {
		t.Fatalf("error %q does not mention env var name", err)
	}
}

func TestResolveCurrentSession_NoFileYet(t *testing.T) {
	dir := t.TempDir()
	t.Setenv(currentSessionEnv, "55555555-5555-5555-5555-555555555555")

	_, err := resolveCurrentSession(dir)
	if err == nil {
		t.Fatalf("expected error when no events file exists")
	}
}

func TestResolveSession_CurrentToken(t *testing.T) {
	dir := t.TempDir()
	id := "66666666-6666-6666-6666-666666666666"
	activeDir := filepath.Join(dir, id)
	mustMkdir(t, activeDir)
	mustWriteFile(t, filepath.Join(activeDir, "events.jsonl"), sampleEventsContent)

	t.Setenv(currentSessionEnv, id)

	resolved, err := ResolveSession(dir, "current")
	if err != nil {
		t.Fatalf("ResolveSession(\"current\") error = %v", err)
	}
	if !strings.HasSuffix(resolved, filepath.Join(id, "events.jsonl")) {
		t.Fatalf("ResolveSession(\"current\") = %q, want suffix %q", resolved, filepath.Join(id, "events.jsonl"))
	}
}

func TestLoadSession_ActiveDirectoryFormat(t *testing.T) {
	dir := t.TempDir()
	id := "77777777-7777-7777-7777-777777777777"
	activeDir := filepath.Join(dir, id)
	mustMkdir(t, activeDir)
	eventsPath := filepath.Join(activeDir, "events.jsonl")
	mustWriteFile(t, eventsPath, sampleEventsContent)

	s, err := LoadSession(eventsPath)
	if err != nil {
		t.Fatalf("LoadSession() error = %v", err)
	}
	if s.Meta.SessionID != id {
		t.Fatalf("SessionID = %q, want %q", s.Meta.SessionID, id)
	}
}

func mustMkdir(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(path, 0o755); err != nil {
		t.Fatalf("MkdirAll(%q) error = %v", path, err)
	}
}

func mustWriteFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("WriteFile(%q) error = %v", path, err)
	}
}
