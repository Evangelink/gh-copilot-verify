package session

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/Evangelink/gh-copilot-verify/internal/model"
)

const (
	jsonlExtension       = ".jsonl"
	activeEventsFileName = "events.jsonl"
	activeLockPrefix     = "inuse."
	activeLockSuffix     = ".lock"
	maxJSONLTokenSize    = 16 * 1024 * 1024
	initialJSONLScanSize = 64 * 1024
	firstPromptMaxRunes  = 120
	currentSessionEnv    = "COPILOT_AGENT_SESSION_ID"
)

// DefaultSessionDir returns the default Copilot CLI session-state directory.
//
// COPILOT_SESSION_DIR overrides the full directory path. COPILOT_HOME overrides
// the Copilot home directory, with session-state appended.
func DefaultSessionDir() (string, error) {
	if dir := os.Getenv("COPILOT_SESSION_DIR"); dir != "" {
		return dir, nil
	}

	if home := os.Getenv("COPILOT_HOME"); home != "" {
		return filepath.Join(home, "session-state"), nil
	}

	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}

	return filepath.Join(home, ".copilot", "session-state"), nil
}

// CurrentSessionID returns the session id of the live Copilot CLI session
// hosting the current process, as set in the COPILOT_AGENT_SESSION_ID
// environment variable, or an empty string when the variable is unset.
func CurrentSessionID() string {
	return os.Getenv(currentSessionEnv)
}

// SessionSummary is a lightweight overview used by gh copilot-verify list.
type SessionSummary struct {
	// SessionID is the session basename (no .jsonl extension).
	SessionID string
	// FilePath is the path to the events JSONL file that LoadSession reads.
	FilePath string
	// StartTime is the session.start start time, when present.
	StartTime time.Time
	// LastModified is the events file modification time.
	LastModified time.Time
	// SizeBytes is the events file size in bytes.
	SizeBytes int64
	// FirstPrompt is the first user.message content truncated to about 120 characters.
	FirstPrompt string
	// ToolCount is the number of tool.execution_start events.
	ToolCount int
	// Active is true when an inuse.<pid>.lock file is present alongside events,
	// indicating Copilot CLI currently owns this session.
	Active bool
}

// ListSessions enumerates all archived (*.jsonl) and active (<uuid>/events.jsonl)
// sessions in dir.
//
// If dir is empty, ListSessions uses DefaultSessionDir. Results are sorted by
// most-recently-modified first. A limit less than or equal to zero means no
// limit.
func ListSessions(dir string, limit int) ([]SessionSummary, error) {
	resolvedDir, err := resolveSessionDir(dir)
	if err != nil {
		return nil, err
	}

	entries, err := os.ReadDir(resolvedDir)
	if err != nil {
		return nil, err
	}

	summaries := make([]SessionSummary, 0, len(entries))
	for _, entry := range entries {
		summary, ok := summaryForEntry(resolvedDir, entry)
		if !ok {
			continue
		}
		summaries = append(summaries, summary)
	}

	sort.SliceStable(summaries, func(i, j int) bool {
		if summaries[i].LastModified.Equal(summaries[j].LastModified) {
			return summaries[i].SessionID < summaries[j].SessionID
		}

		return summaries[i].LastModified.After(summaries[j].LastModified)
	})

	if limit > 0 && len(summaries) > limit {
		summaries = summaries[:limit]
	}

	return summaries, nil
}

// summaryForEntry builds a SessionSummary for an archived or active session
// entry, returning ok=false for anything else (other files, hidden, etc.).
func summaryForEntry(parentDir string, entry os.DirEntry) (SessionSummary, bool) {
	if entry.IsDir() {
		return summaryForDirEntry(parentDir, entry)
	}

	if !strings.EqualFold(filepath.Ext(entry.Name()), jsonlExtension) {
		return SessionSummary{}, false
	}

	path := filepath.Join(parentDir, entry.Name())
	info, err := entry.Info()
	if err != nil {
		return SessionSummary{}, false
	}

	summary := SessionSummary{
		SessionID:    strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name())),
		FilePath:     path,
		LastModified: info.ModTime(),
		SizeBytes:    info.Size(),
	}
	populateSummaryFromFile(path, &summary)
	return summary, true
}

func summaryForDirEntry(parentDir string, entry os.DirEntry) (SessionSummary, bool) {
	dirPath := filepath.Join(parentDir, entry.Name())
	eventsPath := filepath.Join(dirPath, activeEventsFileName)
	info, err := os.Stat(eventsPath)
	if err != nil || info.IsDir() {
		return SessionSummary{}, false
	}

	summary := SessionSummary{
		SessionID:    entry.Name(),
		FilePath:     eventsPath,
		LastModified: info.ModTime(),
		SizeBytes:    info.Size(),
		Active:       hasActiveLock(dirPath),
	}
	populateSummaryFromFile(eventsPath, &summary)
	return summary, true
}

// hasActiveLock reports whether the given session directory contains an
// inuse.<pid>.lock file, which Copilot CLI writes while the session is live.
func hasActiveLock(dirPath string) bool {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return false
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, activeLockPrefix) && strings.HasSuffix(name, activeLockSuffix) {
			return true
		}
	}
	return false
}

// LoadSession parses a single .jsonl file at path into a model.Session.
//
// Malformed lines are ignored. LoadSession returns an error only when the file
// cannot be opened or no parseable events are present.
func LoadSession(path string) (*model.Session, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()

	absolutePath, err := filepath.Abs(path)
	if err != nil {
		absolutePath = path
	}

	session := &model.Session{
		Meta: model.SessionMeta{
			SessionID: sessionIDFromPath(path),
			FilePath:  absolutePath,
		},
	}

	executionsByID := make(map[string]*model.ToolExecution)
	parseableEvents := 0

	scanner := newJSONLScanner(file)
	for scanner.Scan() {
		event, ok := decodeRawEvent(scanner.Bytes())
		if !ok {
			continue
		}

		parseableEvents++
		session.Meta.EndTime = event.Timestamp

		switch event.Type {
		case "session.start":
			applySessionStart(session, event.Data)
		case "user.message":
			applyUserMessage(session, event.Data)
		case "tool.execution_start":
			applyToolStart(executionsByID, event.Timestamp, event.Data)
		case "tool.execution_complete":
			applyToolComplete(executionsByID, event.Timestamp, event.Data)
		}
	}

	if parseableEvents == 0 {
		return nil, errors.New("session file contains no parseable events")
	}

	session.ToolExecutions = make([]model.ToolExecution, 0, len(executionsByID))
	for _, execution := range executionsByID {
		session.ToolExecutions = append(session.ToolExecutions, *execution)
	}

	sort.SliceStable(session.ToolExecutions, func(i, j int) bool {
		left := executionSortTime(session.ToolExecutions[i])
		right := executionSortTime(session.ToolExecutions[j])
		if left.Equal(right) {
			return session.ToolExecutions[i].ToolCallID < session.ToolExecutions[j].ToolCallID
		}

		return left.Before(right)
	})

	return session, nil
}

// ResolveSession picks a session by id-prefix, full path, or one of the special
// tokens "last" (most-recently-modified) or "current" (the live session whose
// id is set in COPILOT_AGENT_SESSION_ID).
func ResolveSession(dir, idOrPath string) (string, error) {
	if idOrPath == "" {
		return "", errors.New("session id or path is required")
	}

	if isJSONLPath(idOrPath) {
		if filepath.IsAbs(idOrPath) {
			if fileExists(idOrPath) {
				return idOrPath, nil
			}

			return "", fmt.Errorf("session file does not exist: %s", idOrPath)
		}

		if fileExists(idOrPath) {
			return idOrPath, nil
		}
	}

	if idOrPath == "last" {
		summaries, err := ListSessions(dir, 1)
		if err != nil {
			return "", err
		}

		if len(summaries) == 0 {
			return "", errors.New("no session files found")
		}

		return summaries[0].FilePath, nil
	}

	if idOrPath == "current" {
		return resolveCurrentSession(dir)
	}

	summaries, err := ListSessions(dir, 0)
	if err != nil {
		return "", err
	}

	for _, summary := range summaries {
		if summary.SessionID == idOrPath {
			return summary.FilePath, nil
		}
	}

	matches := make([]SessionSummary, 0)
	for _, summary := range summaries {
		if strings.HasPrefix(summary.SessionID, idOrPath) {
			matches = append(matches, summary)
		}
	}

	if len(matches) == 1 {
		return matches[0].FilePath, nil
	}

	if len(matches) > 1 {
		candidates := make([]string, 0, len(matches))
		for _, match := range matches {
			candidates = append(candidates, match.SessionID)
		}
		sort.Strings(candidates)

		return "", fmt.Errorf("ambiguous session prefix %q; candidates: %s", idOrPath, strings.Join(candidates, ", "))
	}

	return "", fmt.Errorf("no session matches %q", idOrPath)
}

// resolveCurrentSession returns the events.jsonl path for the live Copilot CLI
// session identified by COPILOT_AGENT_SESSION_ID.
func resolveCurrentSession(dir string) (string, error) {
	id := CurrentSessionID()
	if id == "" {
		return "", errors.New("not running inside a Copilot CLI session (COPILOT_AGENT_SESSION_ID is unset)")
	}

	resolvedDir, err := resolveSessionDir(dir)
	if err != nil {
		return "", err
	}

	// Active sessions live in <dir>/<uuid>/events.jsonl.
	activeEvents := filepath.Join(resolvedDir, id, activeEventsFileName)
	if fileExists(activeEvents) {
		return activeEvents, nil
	}

	// Fall back to an archived <uuid>.jsonl when Copilot CLI has already
	// flushed and consolidated the session.
	archived := filepath.Join(resolvedDir, id+jsonlExtension)
	if fileExists(archived) {
		return archived, nil
	}

	return "", fmt.Errorf("current session %s has no events on disk yet at %s", id, activeEvents)
}

func resolveSessionDir(dir string) (string, error) {
	if dir != "" {
		return dir, nil
	}

	return DefaultSessionDir()
}

func populateSummaryFromFile(path string, summary *SessionSummary) {
	file, err := os.Open(path)
	if err != nil {
		return
	}
	defer file.Close()

	foundFirstPrompt := false
	scanner := newJSONLScanner(file)
	for scanner.Scan() {
		event, ok := decodeRawEvent(scanner.Bytes())
		if !ok {
			continue
		}

		switch event.Type {
		case "session.start":
			var data model.SessionStartData
			if json.Unmarshal(event.Data, &data) == nil {
				summary.StartTime = data.StartTime
			}
		case "user.message":
			if !foundFirstPrompt {
				var data model.UserMessageData
				if json.Unmarshal(event.Data, &data) == nil {
					summary.FirstPrompt = truncateRunes(data.Content, firstPromptMaxRunes)
					foundFirstPrompt = true
				}
			}
		case "tool.execution_start":
			summary.ToolCount++
		}
	}
}

func newJSONLScanner(file *os.File) *bufio.Scanner {
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, initialJSONLScanSize), maxJSONLTokenSize)
	return scanner
}

func decodeRawEvent(line []byte) (model.RawEvent, bool) {
	var event model.RawEvent
	if err := json.Unmarshal(line, &event); err != nil {
		return model.RawEvent{}, false
	}

	return event, true
}

func applySessionStart(session *model.Session, raw json.RawMessage) {
	var data model.SessionStartData
	if json.Unmarshal(raw, &data) != nil {
		return
	}

	if data.SessionID != "" {
		session.Meta.SessionID = data.SessionID
	}
	if data.Producer != "" {
		session.Meta.Producer = data.Producer
	}
	if data.CopilotVersion != "" {
		session.Meta.CopilotVersion = data.CopilotVersion
	}
	if !data.StartTime.IsZero() {
		session.Meta.StartTime = data.StartTime
	}
}

func applyUserMessage(session *model.Session, raw json.RawMessage) {
	var data model.UserMessageData
	if json.Unmarshal(raw, &data) != nil {
		return
	}

	session.Meta.UserPrompts = append(session.Meta.UserPrompts, data.Content)
}

func applyToolStart(executionsByID map[string]*model.ToolExecution, timestamp time.Time, raw json.RawMessage) {
	var data model.ToolStartData
	if json.Unmarshal(raw, &data) != nil || data.ToolCallID == "" {
		return
	}

	execution := getOrCreateExecution(executionsByID, data.ToolCallID)
	execution.ToolName = data.ToolName
	execution.Arguments = data.Arguments
	execution.StartedAt = timestamp
	if execution.ResultSHA == "" {
		execution.ResultSHA = sha256Hex("")
	}
}

func applyToolComplete(executionsByID map[string]*model.ToolExecution, timestamp time.Time, raw json.RawMessage) {
	var data model.ToolCompleteData
	if json.Unmarshal(raw, &data) != nil || data.ToolCallID == "" {
		return
	}

	execution := getOrCreateExecution(executionsByID, data.ToolCallID)
	execution.CompletedAt = timestamp
	execution.Success = data.Success
	execution.Result = data.Result.Content
	execution.ResultSHA = sha256Hex(data.Result.Content)
}

func getOrCreateExecution(executionsByID map[string]*model.ToolExecution, toolCallID string) *model.ToolExecution {
	execution, ok := executionsByID[toolCallID]
	if ok {
		return execution
	}

	execution = &model.ToolExecution{
		ToolCallID: toolCallID,
		ResultSHA:  sha256Hex(""),
	}
	executionsByID[toolCallID] = execution
	return execution
}

func executionSortTime(execution model.ToolExecution) time.Time {
	if !execution.StartedAt.IsZero() {
		return execution.StartedAt
	}

	return execution.CompletedAt
}

func sha256Hex(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}

func truncateRunes(value string, maxRunes int) string {
	if maxRunes <= 0 {
		return ""
	}

	runes := []rune(value)
	if len(runes) <= maxRunes {
		return value
	}

	return string(runes[:maxRunes])
}

// sessionIDFromPath derives the session id from either an archived
// <uuid>.jsonl path or an active <uuid>/events.jsonl path.
func sessionIDFromPath(path string) string {
	base := filepath.Base(path)
	if strings.EqualFold(base, activeEventsFileName) {
		return filepath.Base(filepath.Dir(path))
	}
	return strings.TrimSuffix(base, filepath.Ext(base))
}

func isJSONLPath(path string) bool {
	return strings.EqualFold(filepath.Ext(path), jsonlExtension)
}

func fileExists(path string) bool {
	info, err := os.Stat(path)
	return err == nil && !info.IsDir()
}
