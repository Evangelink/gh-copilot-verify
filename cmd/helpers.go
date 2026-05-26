package cmd

import (
	"flag"
	"fmt"
	"io"

	"github.com/Evangelink/gh-copilot-verify/internal/detect"
	"github.com/Evangelink/gh-copilot-verify/internal/model"
	"github.com/Evangelink/gh-copilot-verify/internal/render"
	"github.com/Evangelink/gh-copilot-verify/internal/session"
)

// pickSessionArg returns one of the special tokens "last"/"current" (when the
// matching flag is set) or the first positional argument, or an error
// explaining usage.
func pickSessionArg(positional []string, last, current bool) (string, error) {
	flagsSet := 0
	if last {
		flagsSet++
	}
	if current {
		flagsSet++
	}
	if flagsSet > 1 {
		return "", fmt.Errorf("--last and --current are mutually exclusive")
	}

	if last {
		if len(positional) > 0 {
			return "", fmt.Errorf("--last and a positional session id are mutually exclusive")
		}
		return "last", nil
	}
	if current {
		if len(positional) > 0 {
			return "", fmt.Errorf("--current and a positional session id are mutually exclusive")
		}
		return "current", nil
	}
	if len(positional) == 0 {
		return "", fmt.Errorf("specify a session id (prefix is fine), or pass --last or --current")
	}
	if len(positional) > 1 {
		return "", fmt.Errorf("expected one session id, got %d", len(positional))
	}
	return positional[0], nil
}

// reorderFlagsFirst moves flag-like tokens (starting with "-") before positional
// arguments so Go's stdlib flag parser accepts them in any order. A bare "--"
// terminates flag processing; everything after it is treated as positional.
// Bool flags (defined in fs) are not paired with a following value.
func reorderFlagsFirst(fs *flag.FlagSet, args []string) []string {
	var flags, positional []string
	terminated := false
	for i := 0; i < len(args); i++ {
		a := args[i]
		if terminated {
			positional = append(positional, a)
			continue
		}
		if a == "--" {
			terminated = true
			continue
		}
		if len(a) > 1 && a[0] == '-' {
			flags = append(flags, a)
			if !containsByte(a, '=') && i+1 < len(args) {
				if !isBoolFlag(fs, stripDashes(a)) {
					next := args[i+1]
					if next != "--" && (next == "" || next[0] != '-') {
						flags = append(flags, next)
						i++
					}
				}
			}
			continue
		}
		positional = append(positional, a)
	}
	return append(flags, positional...)
}

func stripDashes(s string) string {
	for len(s) > 0 && s[0] == '-' {
		s = s[1:]
	}
	if idx := indexByte(s, '='); idx >= 0 {
		s = s[:idx]
	}
	return s
}

func indexByte(s string, b byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == b {
			return i
		}
	}
	return -1
}

// boolFlag is implemented by *flag.boolValue (and any user value that wants the
// "no arg required" treatment from the stdlib flag parser).
type boolFlag interface {
	IsBoolFlag() bool
}

func isBoolFlag(fs *flag.FlagSet, name string) bool {
	f := fs.Lookup(name)
	if f == nil {
		return false
	}
	if bf, ok := f.Value.(boolFlag); ok {
		return bf.IsBoolFlag()
	}
	return false
}

func containsByte(s string, b byte) bool {
	return indexByte(s, b) >= 0
}

// loadAndDetect resolves a session reference, loads it, and runs detection.
func loadAndDetect(dir, idOrPath string) (*model.Session, []model.TestRun, error) {
	path, err := session.ResolveSession(dir, idOrPath)
	if err != nil {
		return nil, nil, fmt.Errorf("resolving session: %w", err)
	}
	sess, err := session.LoadSession(path)
	if err != nil {
		return nil, nil, fmt.Errorf("loading session %s: %w", path, err)
	}
	runs := detect.DetectAll(sess)
	return sess, runs, nil
}

// buildRenderOpts builds Options for terminal rendering with color auto-detection.
func buildRenderOpts(noColorFlag, verbose bool, w io.Writer) render.Options {
	return render.Options{
		NoColor: shouldDisableColor(noColorFlag, w),
		Verbose: verbose,
	}
}

// renderShow writes the detected runs as a colored TUI table, with a friendly
// message when no test runs were detected.
func renderShow(w io.Writer, sess *model.Session, runs []model.TestRun, opts render.Options) error {
	if len(runs) == 0 {
		fmt.Fprintf(w, "No test runs detected in session %s.\n", sess.Meta.SessionID)
		fmt.Fprintf(w, "  Source: %s\n", sess.Meta.FilePath)
		fmt.Fprintf(w, "  Tool executions in session: %d\n", len(sess.ToolExecutions))
		fmt.Fprintln(w, "  Hint: the agent may not have run tests, or the test runner is not yet recognized.")
		return nil
	}
	return render.RenderTestRuns(w, sess, runs, opts)
}
