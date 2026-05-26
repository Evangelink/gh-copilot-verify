// Command gh-copilot-verify is a gh CLI extension that audits Copilot CLI session
// JSONL logs to surface verifiable evidence of test executions.
//
// It is intended for users who delegate work to `copilot` (especially in autopilot mode)
// and want to independently confirm that tests were actually run, with what command,
// what exit status, and what output - rather than trusting the assistant's prose summary.
package main

import (
	"fmt"
	"os"

	"github.com/Evangelink/gh-copilot-verify/cmd"
)

func main() {
	if err := cmd.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		os.Exit(1)
	}
}
