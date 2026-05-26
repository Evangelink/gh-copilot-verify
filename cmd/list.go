package cmd

import (
	"flag"
	"fmt"
	"io"

	"github.com/Evangelink/gh-copilot-verify/internal/render"
	"github.com/Evangelink/gh-copilot-verify/internal/session"
)

// runList implements `gh-copilot-verify list`.
func runList(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("list", flag.ContinueOnError)
	fs.SetOutput(stderr)
	common := bindCommonFlags(fs)
	limit := fs.Int("limit", 20, "maximum sessions to show (0 = all)")
	fs.IntVar(limit, "n", 20, "alias for --limit")
	fs.Usage = func() {
		fmt.Fprintln(stderr, `Usage: gh-copilot-verify list [flags]

List recent Copilot CLI sessions, most-recently-modified first.

Flags:`)
		fs.PrintDefaults()
	}
	if err := fs.Parse(reorderFlagsFirst(fs, args)); err != nil {
		return err
	}

	summaries, err := session.ListSessions(common.dir, *limit)
	if err != nil {
		return fmt.Errorf("listing sessions: %w", err)
	}

	rows := make([]render.SessionListRow, 0, len(summaries))
	for _, s := range summaries {
		rows = append(rows, render.SessionListRow{
			SessionID:    s.SessionID,
			LastModified: s.LastModified,
			SizeBytes:    s.SizeBytes,
			FirstPrompt:  s.FirstPrompt,
			ToolCount:    s.ToolCount,
			Active:       s.Active,
		})
	}

	opts := render.Options{NoColor: shouldDisableColor(common.noColor, stdout)}
	return render.RenderSessionList(stdout, rows, opts)
}
