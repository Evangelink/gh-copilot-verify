package cmd

import (
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/Evangelink/gh-copilot-verify/internal/render"
)

// runReport implements `gh-copilot-verify report`.
func runReport(args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("report", flag.ContinueOnError)
	fs.SetOutput(stderr)
	common := bindCommonFlags(fs)
	last := fs.Bool("last", false, "use the most-recently-modified session")
	current := fs.Bool("current", false, "use the live session hosting this process (COPILOT_AGENT_SESSION_ID)")
	out := fs.String("out", "", "write HTML to file (default: stdout)")
	fs.StringVar(out, "o", "", "alias for --out")
	verbose := fs.Bool("verbose", false, "open all <details> sections in the report by default")
	fs.BoolVar(verbose, "v", false, "alias for --verbose")
	fs.Usage = func() {
		fmt.Fprintln(stderr, `Usage: gh-copilot-verify report [flags] [session-id|--last|--current]

Generate a self-contained HTML report of all test runs in a session.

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

	dest := stdout
	if *out != "" {
		f, err := os.Create(*out)
		if err != nil {
			return fmt.Errorf("creating output file: %w", err)
		}
		defer f.Close()
		dest = f
	}

	opts := render.Options{
		NoColor: true, // not meaningful for HTML, but keep deterministic
		Verbose: *verbose,
	}
	if err := render.RenderHTMLReport(dest, sess, runs, opts); err != nil {
		return fmt.Errorf("rendering HTML: %w", err)
	}

	if *out != "" {
		fmt.Fprintln(stderr, "wrote", *out)
	}
	return nil
}
