package render

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/Evangelink/gh-copilot-verify/internal/model"
)

func TestRenderTestRunsNoColorWritesExpectedTable(t *testing.T) {
	session, runs := renderTestFixture()
	var b bytes.Buffer

	err := RenderTestRuns(&b, session, runs, Options{NoColor: true})
	if err != nil {
		t.Fatalf("RenderTestRuns returned error: %v", err)
	}

	out := b.String()
	assertContains(t, out, "go test")
	assertContains(t, out, "dotnet test")
	assertContains(t, out, "12P/0F/0S/12T")
	assertContains(t, out, "1P/2F/0S/3T")
	assertContains(t, out, "aaaaaaaa")
	assertContains(t, out, "Summary: 2 test runs, 1 ok, 1 with errors")
	assertContains(t, out, "Flags:   1 error, 1 warning, 1 info")
	assertContains(t, out, "   $ dotnet test ./tests --filter Name=<script>alert(1)</script>")
	assertNotContains(t, out, "\x1b[")
}

func TestRenderTestRunsColorWritesAnsiAndSeverityColors(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	session, runs := renderTestFixture()
	var b bytes.Buffer

	err := RenderTestRuns(&b, session, runs, Options{})
	if err != nil {
		t.Fatalf("RenderTestRuns returned error: %v", err)
	}

	out := b.String()
	assertContains(t, out, "\x1b[")
	assertContains(t, out, ansiRed+"1 error"+ansiReset)
	assertContains(t, out, ansiYellow+"1 warning"+ansiReset)
}

func TestRenderTestRunsNoColorEnvironmentDisablesAnsi(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	session, runs := renderTestFixture()
	var b bytes.Buffer

	err := RenderTestRuns(&b, session, runs, Options{})
	if err != nil {
		t.Fatalf("RenderTestRuns returned error: %v", err)
	}

	assertNotContains(t, b.String(), "\x1b[")
}

func renderTestFixture() (*model.Session, []model.TestRun) {
	start := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	session := &model.Session{
		Meta: model.SessionMeta{
			SessionID:      "session-123",
			CopilotVersion: "1.2.3",
			StartTime:      start,
			EndTime:        start.Add(2 * time.Minute),
			FilePath:       `Q:\sessions\session-123.jsonl`,
		},
	}

	runs := []model.TestRun{
		{
			Execution: model.ToolExecution{
				StartedAt:   start.Add(10 * time.Second),
				CompletedAt: start.Add(13 * time.Second),
				Success:     true,
				Result:      "ok  github.com/Evangelink/gh-copilot-verify/internal/render  0.123s",
				ResultSHA:   strings.Repeat("a", 64),
			},
			Runner:  "go test",
			Command: "go test ./internal/render -run TestRenderer",
			Passed:  12,
			Failed:  0,
			Skipped: 0,
			Total:   12,
			Flags: []model.SuspiciousFlag{
				{Code: "OUTPUT_TRUNCATED", Severity: model.SeverityInfo, Message: "output was truncated"},
			},
		},
		{
			Execution: model.ToolExecution{
				StartedAt:   start.Add(30 * time.Second),
				CompletedAt: start.Add(36 * time.Second),
				Success:     false,
				Result:      "failed output <script>alert(1)</script>",
				ResultSHA:   strings.Repeat("b", 64),
			},
			Runner:  "dotnet test",
			Command: "dotnet test ./tests --filter Name=<script>alert(1)</script>",
			Passed:  1,
			Failed:  2,
			Skipped: 0,
			Total:   3,
			Flags: []model.SuspiciousFlag{
				{Code: "EXIT_NON_ZERO", Severity: model.SeverityError, Message: "test command failed <script>bad()</script>"},
				{Code: "SLOW_TESTS", Severity: model.SeverityWarning, Message: "test command took longer than expected"},
			},
		},
	}

	return session, runs
}

func assertContains(t *testing.T, value string, expected string) {
	t.Helper()
	if !strings.Contains(value, expected) {
		t.Fatalf("expected output to contain %q\noutput:\n%s", expected, value)
	}
}

func assertNotContains(t *testing.T, value string, unexpected string) {
	t.Helper()
	if strings.Contains(value, unexpected) {
		t.Fatalf("expected output not to contain %q\noutput:\n%s", unexpected, value)
	}
}
