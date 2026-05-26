// Integration test that exercises detect.DetectAll against a real session parsed
// via the sibling session package. Kept in a separate file so the detector
// package can compile standalone for unit testing.
package detect_test

import (
	"path/filepath"
	"testing"

	"github.com/Evangelink/gh-copilot-verify/internal/detect"
	"github.com/Evangelink/gh-copilot-verify/internal/model"
	"github.com/Evangelink/gh-copilot-verify/internal/session"
)

func TestDetectAllAgainstSampleSession(t *testing.T) {
	path, err := filepath.Abs(filepath.Join("..", "..", "testdata", "sample-session.jsonl"))
	if err != nil {
		t.Fatalf("abs path: %v", err)
	}
	sess, err := session.LoadSession(path)
	if err != nil {
		t.Fatalf("LoadSession: %v", err)
	}

	runs := detect.DetectAll(sess)
	if len(runs) != 4 {
		t.Fatalf("expected 4 detected test runs, got %d", len(runs))
	}

	type want struct {
		runner       string
		passedAtLeast int
		mustHaveFlag string // any flag whose Code matches; "" = don't care
	}
	wants := map[string]want{
		"call-1": {runner: "dotnet test", passedAtLeast: 12},
		"call-2": {runner: "pytest", passedAtLeast: 3, mustHaveFlag: "FILTER_NARROWING"},
		"call-3": {runner: "go test", mustHaveFlag: "EXIT_CODE_SUPPRESSED"},
		"call-4": {runner: "npm test", mustHaveFlag: "ZERO_TESTS"},
	}
	got := map[string]model.TestRun{}
	for _, r := range runs {
		got[r.Execution.ToolCallID] = r
	}
	for id, w := range wants {
		r, ok := got[id]
		if !ok {
			t.Errorf("missing detected run for %s", id)
			continue
		}
		if r.Runner != w.runner {
			t.Errorf("%s: runner = %q, want %q", id, r.Runner, w.runner)
		}
		if w.passedAtLeast > 0 && r.Passed < w.passedAtLeast {
			t.Errorf("%s: Passed = %d, want >= %d", id, r.Passed, w.passedAtLeast)
		}
		if w.mustHaveFlag != "" {
			if !hasFlag(r.Flags, w.mustHaveFlag) {
				t.Errorf("%s: missing flag %s; got %v", id, w.mustHaveFlag, flagCodes(r.Flags))
			}
		}
	}
}

func hasFlag(flags []model.SuspiciousFlag, code string) bool {
	for _, f := range flags {
		if f.Code == code {
			return true
		}
	}
	return false
}

func flagCodes(flags []model.SuspiciousFlag) []string {
	out := make([]string, 0, len(flags))
	for _, f := range flags {
		out = append(out, f.Code)
	}
	return out
}
