package render

import (
	"fmt"
	"io"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/Evangelink/gh-copilot-verify/internal/model"
)

const (
	ansiRed    = "\x1b[31m"
	ansiGreen  = "\x1b[32m"
	ansiYellow = "\x1b[33m"
	ansiCyan   = "\x1b[36m"
	ansiDim    = "\x1b[2m"
	ansiReset  = "\x1b[0m"

	idxWidth      = 3
	timeWidth     = 8
	runnerWidth   = 14
	countsWidth   = 15
	durationWidth = 7
	shaWidth      = 8
	flagsWidth    = 20
	commandWidth  = 48
)

// Options affects all renderers.
type Options struct {
	// NoColor disables ANSI color output for TUI rendering.
	NoColor bool

	// Verbose includes full result output in renderers that support output folding.
	Verbose bool
}

// SessionListRow is a minimal projection used to render the session list.
type SessionListRow struct {
	// SessionID is the Copilot session identifier.
	SessionID string

	// LastModified is the timestamp of the session file's last modification.
	LastModified time.Time

	// SizeBytes is the session file size in bytes.
	SizeBytes int64

	// FirstPrompt is the first user prompt observed in the session.
	FirstPrompt string

	// ToolCount is the number of tool invocations observed in the session.
	ToolCount int

	// Active marks sessions that are currently in use (directory-format with a lock file).
	Active bool
}

// RenderSessionList writes a human-readable table of recent sessions to w.
func RenderSessionList(w io.Writer, rows []SessionListRow, opts Options) error {
	_ = opts

	var b strings.Builder
	if len(rows) == 0 {
		_, err := io.WriteString(w, "No sessions found.\n")
		return err
	}

	sortedRows := append([]SessionListRow(nil), rows...)
	sort.Slice(sortedRows, func(i, j int) bool {
		return sortedRows[i].LastModified.After(sortedRows[j].LastModified)
	})

	fmt.Fprintf(&b, "%-1s %-24s  %-19s  %10s  %5s  %s\n", "", "SESSION", "LAST MODIFIED", "SIZE", "TOOLS", "FIRST PROMPT")
	fmt.Fprintf(&b, "%-1s %-24s  %-19s  %10s  %5s  %s\n", "", strings.Repeat("-", 24), strings.Repeat("-", 19), strings.Repeat("-", 10), strings.Repeat("-", 5), strings.Repeat("-", 72))
	for _, row := range sortedRows {
		lastModified := "n/a"
		if !row.LastModified.IsZero() {
			lastModified = row.LastModified.Format("2006-01-02 15:04:05")
		}

		marker := " "
		if row.Active {
			marker = "*"
		}

		fmt.Fprintf(
			&b,
			"%-1s %-24s  %-19s  %10s  %5d  %s\n",
			marker,
			truncate(row.SessionID, 24),
			lastModified,
			formatBytes(row.SizeBytes),
			row.ToolCount,
			truncate(singleLine(row.FirstPrompt), 72),
		)
	}

	if hasActive(sortedRows) {
		b.WriteString("\n* = active session (currently in use)\n")
	}

	_, err := io.WriteString(w, b.String())
	return err
}

func hasActive(rows []SessionListRow) bool {
	for _, r := range rows {
		if r.Active {
			return true
		}
	}
	return false
}

// RenderTestRuns writes a compact colored table summarizing test runs to w.
func RenderTestRuns(w io.Writer, session *model.Session, runs []model.TestRun, opts Options) error {
	_ = session

	colors := colorsEnabled(opts)
	var b strings.Builder

	header := fmt.Sprintf(
		"%*s  %-*s  %-*s  %-*s  %-*s  %-*s  %-*s  %s",
		idxWidth,
		"#",
		timeWidth,
		"time",
		runnerWidth,
		"runner",
		countsWidth,
		"P/F/S/T",
		durationWidth,
		"dur",
		shaWidth,
		"sha8",
		flagsWidth,
		"flags",
		"command",
	)
	b.WriteString(colorize(header, ansiDim, colors))
	b.WriteByte('\n')

	okRuns := 0
	flagCounts := countAllFlags(runs)
	for i, run := range runs {
		if runOK(run) {
			okRuns++
		}

		counts := padRight(truncate(formatCounts(run), countsWidth), countsWidth)
		flags := formatFlags(run.Flags, colors, flagsWidth)
		command := singleLine(run.Command)
		if command == "" {
			command = "-"
		}

		fields := []string{
			padLeft(fmt.Sprintf("%d", i+1), idxWidth),
			padRight(formatClock(run.Execution.StartedAt), timeWidth),
			padRight(truncate(run.Runner, runnerWidth), runnerWidth),
			colorize(counts, runColor(run), colors),
			padRight(truncate(formatDuration(run.Execution.Duration()), durationWidth), durationWidth),
			padRight(shaPrefix(run.Execution.ResultSHA), shaWidth),
			flags,
			truncate(command, commandWidth),
		}

		b.WriteString(strings.Join(fields, "  "))
		b.WriteByte('\n')
		b.WriteString("   $ ")
		b.WriteString(command)
		b.WriteByte('\n')
	}

	b.WriteByte('\n')
	fmt.Fprintf(&b, "Summary: %d test runs, %d ok, %d with errors\n", len(runs), okRuns, len(runs)-okRuns)
	fmt.Fprintf(&b, "Flags:   %d error, %d warning, %d info\n", flagCounts.Errors, flagCounts.Warnings, flagCounts.Infos)

	_, err := io.WriteString(w, b.String())
	return err
}

type severityCounts struct {
	Errors   int
	Warnings int
	Infos    int
}

func colorsEnabled(opts Options) bool {
	return !opts.NoColor && os.Getenv("NO_COLOR") == ""
}

func colorize(value string, color string, enabled bool) string {
	if !enabled || value == "" {
		return value
	}

	return color + value + ansiReset
}

func runColor(run model.TestRun) string {
	if !run.Execution.Success || run.Failed > 0 || run.MaxSeverity() == model.SeverityError {
		return ansiRed
	}

	switch run.MaxSeverity() {
	case model.SeverityWarning:
		return ansiYellow
	case model.SeverityInfo:
		return ansiCyan
	default:
		return ansiGreen
	}
}

func runOK(run model.TestRun) bool {
	return run.Execution.Success && run.Failed <= 0 && run.MaxSeverity() != model.SeverityError
}

func countAllFlags(runs []model.TestRun) severityCounts {
	var counts severityCounts
	for _, run := range runs {
		counts = addFlagCounts(counts, run.Flags)
	}

	return counts
}

func addFlagCounts(counts severityCounts, flags []model.SuspiciousFlag) severityCounts {
	for _, flag := range flags {
		switch flag.Severity {
		case model.SeverityError:
			counts.Errors++
		case model.SeverityWarning:
			counts.Warnings++
		case model.SeverityInfo:
			counts.Infos++
		}
	}

	return counts
}

func formatFlags(flags []model.SuspiciousFlag, colors bool, width int) string {
	counts := addFlagCounts(severityCounts{}, flags)
	segments := make([]string, 0, 3)
	coloredSegments := make([]string, 0, 3)
	appendSegment := func(count int, label string, color string) {
		if count == 0 {
			return
		}

		segment := fmt.Sprintf("%d %s", count, label)
		segments = append(segments, segment)
		coloredSegments = append(coloredSegments, colorize(segment, color, colors))
	}

	appendSegment(counts.Errors, "error", ansiRed)
	appendSegment(counts.Warnings, "warning", ansiYellow)
	appendSegment(counts.Infos, "info", ansiCyan)
	if len(segments) == 0 {
		return padRight("none", width)
	}

	plain := strings.Join(segments, ", ")
	if len(plain) > width {
		return colorize(padRight(truncate(plain, width), width), ansiRed, colors)
	}

	colored := strings.Join(coloredSegments, ", ")
	return colored + strings.Repeat(" ", width-len(plain))
}

func formatCounts(run model.TestRun) string {
	return fmt.Sprintf(
		"%s/%s/%s/%s",
		formatCount(run.Passed, "P"),
		formatCount(run.Failed, "F"),
		formatCount(run.Skipped, "S"),
		formatCount(run.Total, "T"),
	)
}

func shaPrefix(value string) string {
	if len(value) <= shaWidth {
		return value
	}

	return value[:shaWidth]
}

func formatCount(value int, suffix string) string {
	if value < 0 {
		return "?" + suffix
	}

	return fmt.Sprintf("%d%s", value, suffix)
}

func formatClock(value time.Time) string {
	if value.IsZero() {
		return "--:--:--"
	}

	return value.Format("15:04:05")
}

func formatDuration(value time.Duration) string {
	if value < time.Millisecond {
		return value.String()
	}

	if value < time.Second {
		return fmt.Sprintf("%dms", value.Milliseconds())
	}

	if value%time.Second == 0 {
		return fmt.Sprintf("%ds", int64(value/time.Second))
	}

	return fmt.Sprintf("%.1fs", value.Seconds())
}

func formatBytes(size int64) string {
	const unit = int64(1024)
	if size < unit {
		return fmt.Sprintf("%d B", size)
	}

	if size < unit*unit {
		return fmt.Sprintf("%.1f KiB", float64(size)/float64(unit))
	}

	return fmt.Sprintf("%.1f MiB", float64(size)/float64(unit*unit))
}

func truncate(value string, width int) string {
	if width <= 0 {
		return ""
	}

	if len(value) <= width {
		return value
	}

	if width <= 3 {
		return value[:width]
	}

	return value[:width-3] + "..."
}

func padRight(value string, width int) string {
	if len(value) >= width {
		return value
	}

	return value + strings.Repeat(" ", width-len(value))
}

func padLeft(value string, width int) string {
	if len(value) >= width {
		return value
	}

	return strings.Repeat(" ", width-len(value)) + value
}

func singleLine(value string) string {
	value = strings.ReplaceAll(value, "\r", " ")
	return strings.ReplaceAll(value, "\n", " ")
}
