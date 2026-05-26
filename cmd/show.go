package cmd

import (
	"flag"
	"fmt"
	"io"
)

// runShow implements `gh-copilot-verify show`.
func runShow(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("show", flag.ContinueOnError)
	fs.SetOutput(stderr)
	common := bindCommonFlags(fs)
	last := fs.Bool("last", false, "use the most-recently-modified session")
	current := fs.Bool("current", false, "use the live session hosting this process (COPILOT_AGENT_SESSION_ID)")
	verbose := fs.Bool("verbose", false, "show full output instead of truncated previews")
	fs.BoolVar(verbose, "v", false, "alias for --verbose")
	fs.Usage = func() {
		fmt.Fprintln(stderr, `Usage: gh-copilot-verify show [flags] [session-id|--last|--current]

Detect test runs in a session and render them as a colored terminal table.

Flags:`)
		fs.PrintDefaults()
	}
	if err := fs.Parse(reorderFlagsFirst(fs, args)); err != nil {
		return err
	}

	id, err := pickSessionArg(fs.Args(), *last, *current)
	if err != nil {
		return err
	}

	sess, runs, err := loadAndDetect(common.dir, id)
	if err != nil {
		return err
	}

	opts := buildRenderOpts(common.noColor, *verbose, stdout)
	return renderShow(stdout, sess, runs, opts)
}
