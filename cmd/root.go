// Package cmd implements the gh-copilot-verify command-line interface.
//
// The CLI is intentionally stdlib-only (no cobra/urfave/etc.) so the produced
// binary has no external runtime dependencies and `go install` requires no
// network access beyond the toolchain itself.
package cmd

import (
	"flag"
	"fmt"
	"io"
	"os"
)

// Version is the printed version string. Override at link time with
//
//	-ldflags "-X github.com/Evangelink/gh-copilot-verify/cmd.Version=v1.2.3".
var Version = "dev"

// Execute is the entry point invoked from main. It parses the top-level
// subcommand and dispatches.
//
// Usage:
//
//	gh-copilot-verify list   [flags]
//	gh-copilot-verify show   [flags] [session-id|--last]
//	gh-copilot-verify report [flags] [session-id|--last]
//	gh-copilot-verify --help
//	gh-copilot-verify --version
func Execute() error {
	if len(os.Args) < 2 {
		printRootUsage(os.Stderr)
		return fmt.Errorf("a subcommand is required")
	}

	switch os.Args[1] {
	case "list", "ls":
		return runList(os.Args[2:], os.Stdout, os.Stderr)
	case "show":
		return runShow(os.Args[2:], os.Stdout, os.Stderr)
	case "report":
		return runReport(os.Args[2:], os.Stdout, os.Stderr)
	case "-h", "--help", "help":
		printRootUsage(os.Stdout)
		return nil
	case "-v", "--version", "version":
		fmt.Fprintln(os.Stdout, "gh-copilot-verify", Version)
		return nil
	default:
		printRootUsage(os.Stderr)
		return fmt.Errorf("unknown command: %s", os.Args[1])
	}
}

func printRootUsage(w io.Writer) {
	fmt.Fprintln(w, `gh-copilot-verify - audit Copilot CLI sessions for verifiable test execution evidence

USAGE
  gh-copilot-verify <command> [flags]

COMMANDS
  list      List recent Copilot CLI sessions on disk
  show      Show test runs from a session as a colored terminal table
  report    Generate a self-contained HTML report for a session

EXAMPLES
  # See your 20 most recent Copilot CLI sessions
  gh-copilot-verify list

  # Audit the most recent session's test runs
  gh-copilot-verify show --last

  # Audit a specific session (id-prefix match is fine)
  gh-copilot-verify show 7881

  # Produce an HTML report for sharing or archival
  gh-copilot-verify report --last --out report.html

GLOBAL FLAGS (per command)
  --dir <path>     Session-state directory (default: ~/.copilot/session-state,
                   override with $COPILOT_SESSION_DIR)
  --no-color       Disable ANSI colors (also disabled when NO_COLOR is set
                   or stdout is not a TTY)
  -h, --help       Show help for the subcommand`)
}

// commonFlags binds the flags shared by all subcommands to the supplied FlagSet.
type commonFlags struct {
	dir     string
	noColor bool
}

func bindCommonFlags(fs *flag.FlagSet) *commonFlags {
	c := &commonFlags{}
	fs.StringVar(&c.dir, "dir", "", "session-state directory (default: ~/.copilot/session-state)")
	fs.BoolVar(&c.noColor, "no-color", false, "disable ANSI color output")
	return c
}

// shouldDisableColor returns true when colors must be off for the given writer.
// It honors the explicit flag, the NO_COLOR env var, and stdout-not-a-TTY detection.
func shouldDisableColor(flagSet bool, w io.Writer) bool {
	if flagSet {
		return true
	}
	if os.Getenv("NO_COLOR") != "" {
		return true
	}
	f, ok := w.(*os.File)
	if !ok {
		return true
	}
	fi, err := f.Stat()
	if err != nil {
		return true
	}
	// A TTY/console reports ModeCharDevice. Pipes/redirects do not.
	return (fi.Mode() & os.ModeCharDevice) == 0
}
