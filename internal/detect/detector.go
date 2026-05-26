// Package detect identifies test command executions and suspicious test-run patterns.
package detect

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/Evangelink/gh-copilot-verify/internal/model"
)

var (
	reDotnetTest       = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])dotnet(?:\.exe)?\s+test\b`)
	reDotnetRunTests   = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])dotnet(?:\.exe)?\s+run\b.*(?:--project|-p)\s+(?:"[^"]*\.?tests?(?:\.csproj)?"|'[^']*\.?tests?(?:\.csproj)?'|\S*\.?tests?(?:\.csproj)?)\b`)
	reMTP              = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])mtp(?:\.exe)?(?:\s|$|[;&|()"'])`)
	reVSTest           = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])vstest\.console(?:\.exe)?(?:\s|$|[;&|()"'])`)
	rePytest           = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])(?:python(?:3)?(?:\.exe)?\s+-m\s+)?pytest(?:\s|$|[;&|()"'])`)
	rePythonUnittest   = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])python(?:3)?(?:\.exe)?\s+-m\s+unittest(?:\s|$|[;&|()"'])`)
	reNose2            = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])nose2(?:\s|$|[;&|()"'])`)
	reTox              = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])tox(?:\s|$|[;&|()"'])`)
	reNPMTest          = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])npm(?:\.cmd)?\s+(?:run\s+)?test(?:\s|$|[;&|()"'])`)
	reYarnTest         = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])yarn(?:\.cmd)?\s+test(?:\s|$|[;&|()"'])`)
	rePNPMTest         = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])pnpm(?:\.cmd)?\s+(?:run\s+)?test(?:\s|$|[;&|()"'])`)
	reJest             = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])jest(?:\s|$|[;&|()"'])`)
	reVitest           = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])vitest(?:\s|$|[;&|()"'])`)
	reMocha            = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])mocha(?:\s|$|[;&|()"'])`)
	rePlaywright       = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])playwright\s+test(?:\s|$|[;&|()"'])`)
	reGoTest           = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])go(?:\.exe)?\s+test(?:\s|$|[;&|()"'])`)
	reGoTestSum        = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])gotestsum(?:\.exe)?(?:\s|$|[;&|()"'])`)
	reCargoTest        = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])cargo(?:\.exe)?\s+test(?:\s|$|[;&|()"'])`)
	reCargoNextest     = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])cargo(?:\.exe)?\s+nextest(?:\s|$|[;&|()"'])`)
	reMaven            = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])mvn(?:\.cmd)?\s+(?:test|verify)(?:\s|$|[;&|()"'])`)
	reGradle           = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])gradle(?:\.bat|\.cmd)?\s+test(?:\s|$|[;&|()"'])`)
	reGradleWrapper    = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])(?:\.[/\\])?gradlew(?:\.bat|\.cmd)?\s+test(?:\s|$|[;&|()"'])`)
	reRSpec            = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])rspec(?:\s|$|[;&|()"'])`)
	reRakeTest         = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])rake\s+test(?:\s|$|[;&|()"'])`)
	reMinitest         = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])minitest(?:\s|$|[;&|()"'])`)
	reCTest            = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])ctest(?:\s|$|[;&|()"'])`)
	reMesonTest        = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])meson\s+test(?:\s|$|[;&|()"'])`)
	reSwiftTest        = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])swift\s+test(?:\s|$|[;&|()"'])`)
	rePHPUnit          = regexp.MustCompile(`(?i)(?:^|[\s;&|()"'])(?:vendor[/\\]bin[/\\])?phpunit(?:\.phar)?(?:\s|$|[;&|()"'])`)
	reColonCount       = regexp.MustCompile(`(?i)\b(Failed|Passed|Skipped|Total):\s*(\d+)`)
	rePytestCount      = regexp.MustCompile(`(?i)\b(\d+)\s+(passed|failed|skipped)\b`)
	reGoOK             = regexp.MustCompile(`(?m)^ok\s+\t`)
	reGoFail           = regexp.MustCompile(`(?m)^FAIL\t\S+`)
	reJSTestLine       = regexp.MustCompile(`(?im)^\s*(?:Tests|Test Suites):\s*(.+)$`)
	reJSCount          = regexp.MustCompile(`(?i)\b(\d+)\s+(passed|failed|skipped|pending|todo|total)\b`)
	reMochaCount       = regexp.MustCompile(`(?im)^\s*(\d+)\s+(passing|failing|pending)\b`)
	reCargoResult      = regexp.MustCompile(`(?i)test result:\s+\w+\.\s+(\d+)\s+passed;\s+(\d+)\s+failed;\s+(\d+)\s+ignored;`)
	reResultFileLine   = regexp.MustCompile(`(?im)^.*Results File:\s*(.+)$`)
	reResultFileToken  = regexp.MustCompile(`(?i)[^\s"'<>]*(?:\.trx|junit[^\s"'<>]*\.xml)`)
	reResultsDir       = regexp.MustCompile(`(?i)--results-directory(?:=|\s+)(?:"([^"]+)"|'([^']+)'|(\S+))`)
	reLogFileName      = regexp.MustCompile(`(?i)LogFileName=([^;"'\s]+\.trx)`)
	reSuppressedExit   = regexp.MustCompile(`(?i)(?:\|\|\s*true|;\s*exit\s+0|;\s*true|\s2>\s*\$null)\s*$`)
	reZeroTests        = regexp.MustCompile(`(?i)no tests? (?:were )?found|0 tests? (?:collected|found|ran|passed)|collected 0 items`)
	reFilterFlag       = regexp.MustCompile(`(?i)(?:^|\s)(?:--filter|--testnamepattern|--grep|--gtest_filter|--name-pattern)(?:=|\s|$)|(?:^|\s)(?:-k|-run|-t)(?:\s|=|$)`)
	reSingleTestSelect = regexp.MustCompile(`(?i)(?:^|\s)(?:\S*::\S+|\S*(?:_test\.go|test_[^\\/\s]+\.py|[^\\/\s]+_test\.py|[^\\/\s]+\.(?:test|spec)\.(?:js|jsx|ts|tsx)|[^\\/\s]+Tests?\.cs))(?:\s|$)`)
	reHelp             = regexp.MustCompile(`(?i)(?:^|\s)(?:--help|-h|/\?)(?:\s|$)`)
	reDryRun           = regexp.MustCompile(`(?i)(?:^|\s)(?:--collect-only|--list-tests|--dry-run|-ListTests|--print-test-files)(?:\s|=|$)`)
	reBuildFailed      = regexp.MustCompile(`(?i)Build FAILED\.|\[build failed\]|compilation error`)
	reTruncated        = regexp.MustCompile(`(?i)(?:\.\.\.\s*\n\[truncated\]|\.\.\. \(output truncated\))\s*$`)
	// reShellTimeoutTail matches the Copilot CLI shell-tool "command is still running" footer
	// that appears at the end of the captured tool result when the shell call exceeded its
	// initial_wait. The agent often treats this as success even though the command never
	// produced a real exit code or test summary.
	reShellTimeoutTail = regexp.MustCompile(`(?m)^<command.*is still running after \d+ seconds\.[^>]*>\s*$`)
	// reShellExitTail matches the Copilot CLI shell-tool exit-code footer.
	reShellExitTail = regexp.MustCompile(`(?m)^<(?:exited|command [^>]*exited)[^>]*exit code (-?\d+)>\s*$`)
)

type parsedCounts struct {
	passed  int
	failed  int
	skipped int
	total   int
}

// Detect inspects a single ToolExecution and returns a TestRun when it looks like a test invocation.
func Detect(exec model.ToolExecution) (*model.TestRun, bool) {
	if !isShellTool(exec.ToolName) {
		return nil, false
	}

	command, ok := exec.Arguments["command"].(string)
	if !ok {
		return nil, false
	}

	command = strings.TrimSpace(command)
	if command == "" {
		return nil, false
	}

	runner, ok := detectRunner(command)
	if !ok {
		return nil, false
	}

	counts := parseCounts(runner, exec.Result)
	run := model.TestRun{
		Execution: exec,
		Runner:    runner,
		Command:   command,
		Passed:    counts.passed,
		Failed:    counts.failed,
		Skipped:   counts.skipped,
		Total:     counts.total,
		TrxPaths:  collectResultPaths(command, exec.Result),
	}
	run.Flags = collectFlags(exec, run)

	return &run, true
}

// DetectAll runs Detect over every execution in a session and returns test runs in chronological order.
func DetectAll(s *model.Session) []model.TestRun {
	if s == nil {
		return nil
	}

	runs := make([]model.TestRun, 0)
	for _, exec := range s.ToolExecutions {
		if run, ok := Detect(exec); ok {
			runs = append(runs, *run)
		}
	}

	return runs
}

func isShellTool(toolName string) bool {
	switch strings.ToLower(strings.TrimSpace(toolName)) {
	case "bash", "sh", "shell", "powershell", "pwsh", "cmd", "terminal", "run_in_terminal":
		return true
	default:
		return false
	}
}

func detectRunner(command string) (string, bool) {
	command = stripInterpreterBodies(command)
	switch {
	case reDotnetTest.MatchString(command):
		return "dotnet test", true
	case reDotnetRunTests.MatchString(command):
		return "dotnet run", true
	case reMTP.MatchString(command):
		return "mtp", true
	case reVSTest.MatchString(command):
		return "vstest.console", true
	case rePytest.MatchString(command):
		return "pytest", true
	case rePythonUnittest.MatchString(command):
		return "unittest", true
	case reNose2.MatchString(command):
		return "nose2", true
	case reTox.MatchString(command):
		return "tox", true
	case reNPMTest.MatchString(command):
		return "npm test", true
	case reYarnTest.MatchString(command):
		return "yarn test", true
	case rePNPMTest.MatchString(command):
		return "pnpm test", true
	case reJest.MatchString(command):
		return "jest", true
	case reVitest.MatchString(command):
		return "vitest", true
	case reMocha.MatchString(command):
		return "mocha", true
	case rePlaywright.MatchString(command):
		return "playwright test", true
	case reGoTest.MatchString(command):
		return "go test", true
	case reGoTestSum.MatchString(command):
		return "gotestsum", true
	case reCargoTest.MatchString(command):
		return "cargo test", true
	case reCargoNextest.MatchString(command):
		return "cargo nextest", true
	case reMaven.MatchString(command):
		return "mvn", true
	case reGradleWrapper.MatchString(command):
		return "gradlew test", true
	case reGradle.MatchString(command):
		return "gradle test", true
	case reRSpec.MatchString(command):
		return "rspec", true
	case reRakeTest.MatchString(command):
		return "rake test", true
	case reMinitest.MatchString(command):
		return "minitest", true
	case reCTest.MatchString(command):
		return "ctest", true
	case reMesonTest.MatchString(command):
		return "meson test", true
	case reSwiftTest.MatchString(command):
		return "swift test", true
	case rePHPUnit.MatchString(command):
		return "phpunit", true
	default:
		return "", false
	}
}

func unknownCounts() parsedCounts {
	return parsedCounts{passed: -1, failed: -1, skipped: -1, total: -1}
}

// stripInterpreterBodies removes the inline body of a few common interpreter
// invocations so that runner-detection regexes only see the shell command
// verbs, not arbitrary script source code that happens to mention a runner
// name (e.g. a Python script containing the literal "dotnet test").
//
// Currently handles:
//   - PowerShell here-strings: @'...'@ and @"..."@
//   - Bash here-docs:           <<EOF ... EOF and <<'EOF' ... EOF
//   - Inline -c/-e bodies for python, python3, node, ruby, perl, bash, sh
func stripInterpreterBodies(command string) string {
	command = stripPowerShellHereStrings(command)
	command = stripBashHereDocs(command)
	command = stripInterpreterInlineBodies(command)
	return command
}

var (
	rePowerShellSQHereString = regexp.MustCompile(`(?s)@'.*?'@`)
	rePowerShellDQHereString = regexp.MustCompile(`(?s)@".*?"@`)
	// Detects the start of a bash here-doc: <<['"]?DELIM['"]?
	// (the closing delimiter is matched manually since RE2 lacks backreferences).
	reBashHereDocStart = regexp.MustCompile(`<<-?\s*['"]?([A-Za-z_][A-Za-z0-9_]*)['"]?`)
	// Inline interpreter bodies: capture the quoted body following -c/-e.
	reInterpreterInline = regexp.MustCompile(`(?i)\b(?:python(?:3)?(?:\.exe)?|node(?:\.exe)?|ruby(?:\.exe)?|perl(?:\.exe)?|bash|sh|pwsh|powershell)\s+-(?:c|e|Command|EncodedCommand)\s+(?:"(?:[^"\\]|\\.)*"|'(?:[^'\\]|\\.)*')`)
)

func stripPowerShellHereStrings(s string) string {
	s = rePowerShellSQHereString.ReplaceAllString(s, " ")
	s = rePowerShellDQHereString.ReplaceAllString(s, " ")
	return s
}

func stripBashHereDocs(s string) string {
	var b strings.Builder
	i := 0
	for i < len(s) {
		loc := reBashHereDocStart.FindStringSubmatchIndex(s[i:])
		if loc == nil {
			b.WriteString(s[i:])
			break
		}
		start, end := loc[0]+i, loc[1]+i
		delim := s[loc[2]+i : loc[3]+i]
		b.WriteString(s[i:start])
		b.WriteByte(' ')
		// Skip past the rest of the opening line.
		newline := strings.IndexByte(s[end:], '\n')
		if newline < 0 {
			i = len(s)
			continue
		}
		bodyStart := end + newline + 1
		// Look for a line that, after optional leading whitespace, is exactly the delimiter.
		closeIdx := findHereDocClose(s, bodyStart, delim)
		if closeIdx < 0 {
			i = len(s)
			continue
		}
		i = closeIdx + len(delim)
	}
	return b.String()
}

func findHereDocClose(s string, from int, delim string) int {
	scan := from
	for scan < len(s) {
		lineEnd := strings.IndexByte(s[scan:], '\n')
		var line string
		if lineEnd < 0 {
			line = s[scan:]
		} else {
			line = s[scan : scan+lineEnd]
		}
		trimmed := strings.TrimLeft(line, " \t")
		if trimmed == delim || strings.HasPrefix(trimmed, delim+" ") || strings.HasPrefix(trimmed, delim+"\t") || strings.HasPrefix(trimmed, delim+"\r") {
			// Return the index where the delimiter begins.
			return scan + (len(line) - len(trimmed))
		}
		if lineEnd < 0 {
			return -1
		}
		scan += lineEnd + 1
	}
	return -1
}

func stripInterpreterInlineBodies(s string) string {
	return reInterpreterInline.ReplaceAllStringFunc(s, func(match string) string {
		// Replace only the body (everything after the first whitespace following -c/-e)
		// with the verb portion plus an empty quoted body so the verb stays visible
		// but its contents disappear.
		idx := strings.Index(strings.ToLower(match), " -")
		if idx < 0 {
			return match
		}
		// Find the quote start after -c/-e.
		quoteIdx := -1
		for i := idx + 1; i < len(match); i++ {
			c := match[i]
			if c == '"' || c == '\'' {
				quoteIdx = i
				break
			}
		}
		if quoteIdx < 0 {
			return match
		}
		return match[:quoteIdx] + `""`
	})
}

func parseCounts(runner string, output string) parsedCounts {
	if counts, ok := parseColonCounts(output); ok {
		return counts
	}

	switch runner {
	case "pytest":
		return parsePytestCounts(output)
	case "go test", "gotestsum":
		return parseGoCounts(output)
	case "npm test", "yarn test", "pnpm test", "jest", "vitest", "playwright test":
		if counts, ok := parseJSCounts(output); ok {
			return counts
		}
		return parseMochaCounts(output)
	case "mocha":
		return parseMochaCounts(output)
	case "cargo test", "cargo nextest":
		return parseCargoCounts(output)
	default:
		return unknownCounts()
	}
}

func parseColonCounts(output string) (parsedCounts, bool) {
	counts := unknownCounts()
	matches := reColonCount.FindAllStringSubmatch(output, -1)
	for _, match := range matches {
		value, ok := parseNonNegativeInt(match[2])
		if !ok {
			continue
		}

		switch strings.ToLower(match[1]) {
		case "passed":
			counts.passed = value
		case "failed":
			counts.failed = value
		case "skipped":
			counts.skipped = value
		case "total":
			counts.total = value
		}
	}

	return counts, counts.total >= 0 && (counts.passed >= 0 || counts.failed >= 0 || counts.skipped >= 0)
}

func parsePytestCounts(output string) parsedCounts {
	matches := rePytestCount.FindAllStringSubmatch(output, -1)
	if len(matches) == 0 {
		return unknownCounts()
	}

	counts := parsedCounts{passed: 0, failed: 0, skipped: 0, total: 0}
	for _, match := range matches {
		value, ok := parseNonNegativeInt(match[1])
		if !ok {
			continue
		}

		switch strings.ToLower(match[2]) {
		case "passed":
			counts.passed += value
		case "failed":
			counts.failed += value
		case "skipped":
			counts.skipped += value
		}
	}
	counts.total = counts.passed + counts.failed + counts.skipped

	return counts
}

func parseGoCounts(output string) parsedCounts {
	passed := len(reGoOK.FindAllString(output, -1))
	failed := len(reGoFail.FindAllString(output, -1))
	if passed == 0 && failed == 0 {
		return unknownCounts()
	}

	return parsedCounts{passed: passed, failed: failed, skipped: -1, total: passed + failed}
}

func parseJSCounts(output string) (parsedCounts, bool) {
	lines := reJSTestLine.FindAllStringSubmatch(output, -1)
	for _, line := range lines {
		counts := parsedCounts{passed: 0, failed: 0, skipped: 0, total: -1}
		for _, match := range reJSCount.FindAllStringSubmatch(line[1], -1) {
			value, ok := parseNonNegativeInt(match[1])
			if !ok {
				continue
			}

			switch strings.ToLower(match[2]) {
			case "passed":
				counts.passed += value
			case "failed":
				counts.failed += value
			case "skipped", "pending", "todo":
				counts.skipped += value
			case "total":
				counts.total = value
			}
		}

		if counts.total >= 0 {
			return counts, true
		}
	}

	return unknownCounts(), false
}

func parseMochaCounts(output string) parsedCounts {
	matches := reMochaCount.FindAllStringSubmatch(output, -1)
	if len(matches) == 0 {
		return unknownCounts()
	}

	counts := parsedCounts{passed: 0, failed: 0, skipped: 0, total: 0}
	for _, match := range matches {
		value, ok := parseNonNegativeInt(match[1])
		if !ok {
			continue
		}

		switch strings.ToLower(match[2]) {
		case "passing":
			counts.passed += value
		case "failing":
			counts.failed += value
		case "pending":
			counts.skipped += value
		}
	}
	counts.total = counts.passed + counts.failed + counts.skipped

	return counts
}

func parseCargoCounts(output string) parsedCounts {
	match := reCargoResult.FindStringSubmatch(output)
	if match == nil {
		return unknownCounts()
	}

	passed, okPassed := parseNonNegativeInt(match[1])
	failed, okFailed := parseNonNegativeInt(match[2])
	skipped, okSkipped := parseNonNegativeInt(match[3])
	if !okPassed || !okFailed || !okSkipped {
		return unknownCounts()
	}

	return parsedCounts{passed: passed, failed: failed, skipped: skipped, total: passed + failed + skipped}
}

func parseNonNegativeInt(value string) (int, bool) {
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 0 {
		return -1, false
	}

	return parsed, true
}

func collectResultPaths(command string, output string) []string {
	paths := make([]string, 0)
	for _, match := range reResultFileLine.FindAllStringSubmatch(output, -1) {
		paths = appendUnique(paths, strings.TrimSpace(match[1]))
	}
	for _, match := range reResultFileToken.FindAllString(output, -1) {
		paths = appendUnique(paths, strings.TrimSpace(match))
	}
	for _, match := range reResultsDir.FindAllStringSubmatch(command, -1) {
		for i := 1; i < len(match); i++ {
			if match[i] != "" {
				paths = appendUnique(paths, strings.TrimSpace(match[i]))
				break
			}
		}
	}
	hasExplicitLogFileName := false
	for _, match := range reLogFileName.FindAllStringSubmatch(command, -1) {
		hasExplicitLogFileName = true
		paths = appendUnique(paths, strings.TrimSpace(match[1]))
	}
	if hasTrxLogger(command) && !hasExplicitLogFileName {
		paths = appendUnique(paths, "TestResults/*.trx")
	}

	return paths
}

func appendUnique(values []string, value string) []string {
	value = strings.Trim(value, " \t\r\n\"'")
	if value == "" {
		return values
	}

	for _, existing := range values {
		if existing == value {
			return values
		}
	}

	return append(values, value)
}

func collectFlags(exec model.ToolExecution, run model.TestRun) []model.SuspiciousFlag {
	flags := make([]model.SuspiciousFlag, 0)
	command := run.Command
	output := exec.Result

	if hasSuppressedExit(command) {
		flags = append(flags, newFlag("EXIT_CODE_SUPPRESSED", model.SeverityError, "The command appears to suppress the test runner exit code."))
	}
	if run.Total == 0 || reZeroTests.MatchString(output) {
		flags = append(flags, newFlag("ZERO_TESTS", model.SeverityError, "The output indicates that no tests ran."))
	}
	if exec.Success && run.Failed > 0 {
		flags = append(flags, newFlag("EXEC_FAILED_BUT_REPORTED_OK", model.SeverityError, "The tool reported success even though test failures were parsed."))
	}
	if !exec.Completed() {
		flags = append(flags, newFlag("EXEC_NOT_COMPLETED", model.SeverityError, "The test execution did not complete."))
	}
	if reFilterFlag.MatchString(command) || reSingleTestSelect.MatchString(command) {
		flags = append(flags, newFlag("FILTER_NARROWING", model.SeverityWarning, "The command appears to narrow the selected tests."))
	}
	if reHelp.MatchString(command) {
		flags = append(flags, newFlag("HELP_INVOCATION", model.SeverityWarning, "The command invokes test runner help instead of running tests."))
	}
	if reDryRun.MatchString(command) {
		flags = append(flags, newFlag("DRY_RUN", model.SeverityWarning, "The command lists or collects tests without running them."))
	}
	if reBuildFailed.MatchString(output) {
		flags = append(flags, newFlag("BUILD_FAILED", model.SeverityWarning, "The output indicates a build or compilation failure."))
	}
	if !exec.Success && run.Passed > 0 && run.Failed == 0 {
		flags = append(flags, newFlag("RUNNER_FAILED_OUTSIDE_TESTS", model.SeverityWarning, "Tests passed, but the surrounding runner command failed."))
	}
	if reShellTimeoutTail.MatchString(output) {
		flags = append(flags, newFlag("SHELL_TIMEOUT", model.SeverityError, "The shell tool reported the command was still running when the captured output was cut off; the test run did not finish."))
	}
	if m := reShellExitTail.FindStringSubmatch(output); m != nil && m[1] != "0" {
		flags = append(flags, newFlag("EXEC_EXIT_CODE_NONZERO", model.SeverityError, "The underlying shell command exited with code "+m[1]+", which usually means tests failed or the runner errored, regardless of the tool's success flag."))
	}
	if isKnownStructuredRunner(run.Runner) && !run.HasCounts() && !reShellTimeoutTail.MatchString(output) {
		flags = append(flags, newFlag("NO_TEST_SUMMARY", model.SeverityWarning, "Recognized "+run.Runner+" runner produced no parseable pass/fail summary; verify the run actually executed tests."))
	}
	if isOutputTruncated(output) {
		flags = append(flags, newFlag("OUTPUT_TRUNCATED", model.SeverityInfo, "The captured output appears truncated."))
	}
	if run.Runner == "dotnet test" && !hasResultsFile(output) && !hasTrxLogger(command) {
		flags = append(flags, newFlag("NO_TRX_PRODUCED", model.SeverityInfo, "No TRX result file was reported for the dotnet test run."))
	}

	sortFlags(flags)
	return flags
}

func newFlag(code string, severity model.Severity, message string) model.SuspiciousFlag {
	return model.SuspiciousFlag{Code: code, Severity: severity, Message: message}
}

// isKnownStructuredRunner returns true for runners whose output we know how to parse for
// pass/fail counts; for these, the absence of any parsed count is suspicious in itself.
func isKnownStructuredRunner(runner string) bool {
	switch runner {
	case "dotnet test", "mtp", "vstest", "pytest", "jest", "vitest", "mocha", "cargo test", "cargo nextest":
		return true
	}
	return false
}

func hasSuppressedExit(command string) bool {
	if reSuppressedExit.MatchString(command) {
		return true
	}

	return hasSuspiciousPipe(command)
}

func hasSuspiciousPipe(command string) bool {
	for index, char := range command {
		if char != '|' {
			continue
		}
		if (index > 0 && command[index-1] == '|') || (index+1 < len(command) && command[index+1] == '|') {
			continue
		}

		right := strings.TrimSpace(command[index+1:])
		if right == "" {
			continue
		}

		fields := strings.Fields(right)
		if len(fields) == 0 {
			continue
		}

		first := strings.ToLower(strings.Trim(fields[0], "\"'"))
		if first == "tee" || first == "tee.exe" || first == "tee-object" {
			continue
		}

		return true
	}

	return false
}

func hasResultsFile(output string) bool {
	return reResultFileLine.MatchString(output)
}

func hasTrxLogger(command string) bool {
	normalized := strings.ToLower(strings.ReplaceAll(strings.ReplaceAll(command, "\"", ""), "'", ""))
	return strings.Contains(normalized, "--logger:trx") || strings.Contains(normalized, "--logger=trx") || strings.Contains(normalized, "--logger trx")
}

func isOutputTruncated(output string) bool {
	length := len(output)
	if length == 65536 || length == 131072 || length == 1048576 {
		return true
	}

	return reTruncated.MatchString(output)
}

func sortFlags(flags []model.SuspiciousFlag) {
	sort.SliceStable(flags, func(i int, j int) bool {
		leftRank := severityRank(flags[i].Severity)
		rightRank := severityRank(flags[j].Severity)
		if leftRank != rightRank {
			return leftRank > rightRank
		}

		return flags[i].Code < flags[j].Code
	})
}

func severityRank(severity model.Severity) int {
	switch severity {
	case model.SeverityError:
		return 3
	case model.SeverityWarning:
		return 2
	case model.SeverityInfo:
		return 1
	default:
		return 0
	}
}
