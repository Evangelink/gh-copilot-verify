package detect

import (
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/Evangelink/gh-copilot-verify/internal/model"
)

func TestDetectRunnerPositiveAndNegativeCases(t *testing.T) {
	cases := []struct {
		name     string
		command  string
		runner   string
		negative string
	}{
		{name: "dotnet test", command: "dotnet test ./src/Foo.Tests --help", runner: "dotnet test", negative: "dotnet-test --help"},
		{name: "dotnet run tests project", command: "dotnet run --project src/Foo.Tests/Foo.Tests.csproj", runner: "dotnet run", negative: "dotnet run --project src/Foo.App/Foo.App.csproj"},
		{name: "mtp", command: "mtp --list-tests", runner: "mtp", negative: "attempt --list-tests"},
		{name: "vstest console", command: "vstest.console Foo.Tests.dll", runner: "vstest.console", negative: "vstest.console_helper Foo.Tests.dll"},
		{name: "pytest", command: "pytest tests", runner: "pytest", negative: "pytest_runner --help"},
		{name: "python pytest", command: "python -m pytest tests", runner: "pytest", negative: "python -m pytest_runner tests"},
		{name: "python unittest", command: "python -m unittest discover", runner: "unittest", negative: "python -m unittest_helper discover"},
		{name: "nose2", command: "nose2 -v", runner: "nose2", negative: "nose2_helper -v"},
		{name: "tox", command: "tox -e py312", runner: "tox", negative: "toxic -e py312"},
		{name: "npm test", command: "npm test -- --runInBand", runner: "npm test", negative: "npm run contest"},
		{name: "npm run test", command: "npm run test -- --watch=false", runner: "npm test", negative: "npm run latest"},
		{name: "yarn test", command: "yarn test --ci", runner: "yarn test", negative: "yarn testacular"},
		{name: "pnpm test", command: "pnpm test", runner: "pnpm test", negative: "pnpm run latest"},
		{name: "pnpm run test", command: "pnpm run test -- --coverage", runner: "pnpm test", negative: "pnpm run testacular"},
		{name: "jest", command: "jest --ci", runner: "jest", negative: "jest_runner --ci"},
		{name: "vitest", command: "vitest run", runner: "vitest", negative: "vitest_runner run"},
		{name: "mocha", command: "mocha test/*.js", runner: "mocha", negative: "mocha_helper test/*.js"},
		{name: "playwright test", command: "playwright test e2e", runner: "playwright test", negative: "playwright show-report"},
		{name: "go test", command: "go test ./...", runner: "go test", negative: "gotest_runner_helper ./..."},
		{name: "gotestsum", command: "gotestsum -- ./...", runner: "gotestsum", negative: "gotestsum_helper -- ./..."},
		{name: "cargo test", command: "cargo test --workspace", runner: "cargo test", negative: "cargo contest --workspace"},
		{name: "cargo nextest", command: "cargo nextest run", runner: "cargo nextest", negative: "cargo nextestify run"},
		{name: "maven test", command: "mvn test", runner: "mvn", negative: "mvn test-compile"},
		{name: "maven verify", command: "mvn verify -q", runner: "mvn", negative: "mvn verifier -q"},
		{name: "gradle test", command: "gradle test --no-daemon", runner: "gradle test", negative: "gradle testing --no-daemon"},
		{name: "gradle wrapper", command: "./gradlew test", runner: "gradlew test", negative: "./gradlew testing"},
		{name: "gradle wrapper bat", command: "gradlew.bat test", runner: "gradlew test", negative: "gradlew.bat testing"},
		{name: "rspec", command: "rspec spec", runner: "rspec", negative: "rspec_helper spec"},
		{name: "rake test", command: "rake test", runner: "rake test", negative: "rake test_unit"},
		{name: "minitest", command: "minitest test/models_test.rb", runner: "minitest", negative: "minitest_helper test/models_test.rb"},
		{name: "ctest", command: "ctest --output-on-failure", runner: "ctest", negative: "ctest_runner --output-on-failure"},
		{name: "meson test", command: "meson test -C build", runner: "meson test", negative: "meson setup test"},
		{name: "swift test", command: "swift test --parallel", runner: "swift test", negative: "swift testing --parallel"},
		{name: "phpunit", command: "phpunit tests", runner: "phpunit", negative: "phpunit_helper tests"},
		{name: "vendor phpunit", command: "vendor/bin/phpunit tests", runner: "phpunit", negative: "vendor/bin/phpunit_helper tests"},
	}

	for _, tc := range cases {
		t.Run(tc.name+" positive", func(t *testing.T) {
			run, ok := Detect(completedExec(tc.command, "", true))
			if !ok {
				t.Fatalf("Detect(%q) returned false", tc.command)
			}
			if run.Runner != tc.runner {
				t.Fatalf("Runner = %q, want %q", run.Runner, tc.runner)
			}
		})

		t.Run(tc.name+" negative", func(t *testing.T) {
			if run, ok := Detect(completedExec(tc.negative, "", true)); ok {
				t.Fatalf("Detect(%q) = %#v, want false", tc.negative, run)
			}
		})
	}
}

func TestDetectRequiresShellToolAndCommand(t *testing.T) {
	t.Run("rejects non shell tool", func(t *testing.T) {
		exec := completedExec("go test ./...", "", true)
		exec.ToolName = "read_file"
		if _, ok := Detect(exec); ok {
			t.Fatal("Detect returned true for a non-shell tool")
		}
	})

	t.Run("rejects missing command", func(t *testing.T) {
		exec := completedExec("go test ./...", "", true)
		exec.Arguments = map[string]any{"description": "Run tests"}
		if _, ok := Detect(exec); ok {
			t.Fatal("Detect returned true for a missing command")
		}
	})
}

func TestParseCounts(t *testing.T) {
	cases := []struct {
		name    string
		command string
		output  string
		want    parsedCounts
	}{
		{
			name:    "dotnet summary",
			command: "dotnet test Foo.Tests.csproj",
			output:  "Failed:     0, Passed:    12, Skipped:     1, Total:    13",
			want:    parsedCounts{passed: 12, failed: 0, skipped: 1, total: 13},
		},
		{
			name:    "mtp summary",
			command: "mtp --test",
			output:  "Passed: 5, Failed: 0, Skipped: 0, Total: 5",
			want:    parsedCounts{passed: 5, failed: 0, skipped: 0, total: 5},
		},
		{
			name:    "pytest summary",
			command: "pytest tests",
			output:  "===== 2 failed, 3 passed, 1 skipped in 0.42s =====",
			want:    parsedCounts{passed: 3, failed: 2, skipped: 1, total: 6},
		},
		{
			name:    "go package summary",
			command: "go test ./...",
			output:  "ok  \tgithub.com/example/foo\t0.123s\nFAIL\tgithub.com/example/bar\t0.456s\nFAIL",
			want:    parsedCounts{passed: 1, failed: 1, skipped: -1, total: 2},
		},
		{
			name:    "jest tests summary",
			command: "jest --ci",
			output:  "Tests:       1 failed, 12 passed, 2 skipped, 15 total",
			want:    parsedCounts{passed: 12, failed: 1, skipped: 2, total: 15},
		},
		{
			name:    "vitest suite summary",
			command: "vitest run",
			output:  "Test Suites: 1 passed, 1 total",
			want:    parsedCounts{passed: 1, failed: 0, skipped: 0, total: 1},
		},
		{
			name:    "mocha summary",
			command: "mocha",
			output:  "  12 passing\n  3 failing\n  2 pending",
			want:    parsedCounts{passed: 12, failed: 3, skipped: 2, total: 17},
		},
		{
			name:    "cargo summary",
			command: "cargo test",
			output:  "test result: ok. 7 passed; 0 failed; 1 ignored; 0 measured; 0 filtered out",
			want:    parsedCounts{passed: 7, failed: 0, skipped: 1, total: 8},
		},
		{
			name:    "unknown counts stay unknown",
			command: "pytest tests",
			output:  "test session starts",
			want:    parsedCounts{passed: -1, failed: -1, skipped: -1, total: -1},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			run, ok := Detect(completedExec(tc.command, tc.output, true))
			if !ok {
				t.Fatalf("Detect(%q) returned false", tc.command)
			}
			got := parsedCounts{passed: run.Passed, failed: run.Failed, skipped: run.Skipped, total: run.Total}
			if got != tc.want {
				t.Fatalf("counts = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestSuspiciousFlags(t *testing.T) {
	cases := []struct {
		name    string
		exec    model.ToolExecution
		want    string
		message string
	}{
		{
			name: "exit code suppressed",
			exec: completedExec("go test ./... || true", "FAIL\tgithub.com/example/bar\t0.1s", true),
			want: "EXIT_CODE_SUPPRESSED",
		},
		{
			name: "zero tests",
			exec: completedExec("npm test", "No tests found, exiting with code 1\n0 tests found", false),
			want: "ZERO_TESTS",
		},
		{
			name: "execution failed but reported ok",
			exec: completedExec("go test ./...", "FAIL\tgithub.com/example/bar\t0.1s", true),
			want: "EXEC_FAILED_BUT_REPORTED_OK",
		},
		{
			name: "execution not completed",
			exec: incompleteExec("go test ./...", ""),
			want: "EXEC_NOT_COMPLETED",
		},
		{
			name: "filter narrowing",
			exec: completedExec("pytest tests/ -k test_login", "3 passed in 0.1s", true),
			want: "FILTER_NARROWING",
		},
		{
			name: "single file narrowing",
			exec: completedExec("go test ./foo_test.go", "ok  \tgithub.com/example/foo\t0.1s", true),
			want: "FILTER_NARROWING",
		},
		{
			name: "help invocation",
			exec: completedExec("pytest --help", "usage: pytest", true),
			want: "HELP_INVOCATION",
		},
		{
			name: "dry run",
			exec: completedExec("pytest --collect-only", "collected 2 items", true),
			want: "DRY_RUN",
		},
		{
			name: "build failed",
			exec: completedExec("go test ./...", "FAIL\tgithub.com/example/bar [build failed]", false),
			want: "BUILD_FAILED",
		},
		{
			name: "output truncated suffix",
			exec: completedExec("pytest tests", "3 passed\n...\n[truncated]", true),
			want: "OUTPUT_TRUNCATED",
		},
		{
			name: "output truncated exact length",
			exec: completedExec("pytest tests", strings.Repeat("x", 65536), true),
			want: "OUTPUT_TRUNCATED",
		},
		{
			name: "no trx produced",
			exec: completedExec("dotnet test Foo.Tests.csproj", "Failed: 0, Passed: 1, Skipped: 0, Total: 1", true),
			want: "NO_TRX_PRODUCED",
		},
		{
			name: "runner failed outside tests",
			exec: completedExec("pytest tests", "3 passed in 0.1s", false),
			want: "RUNNER_FAILED_OUTSIDE_TESTS",
		},
		{
			name: "shell timeout marker present",
			exec: completedExec("dotnet test Foo.Tests.csproj", "Build started...\n  Foo.Tests Testing (68.3s)\n<command with sessionId: 13 is still running after 180 seconds. Use read_powershell to continue waiting.>", true),
			want: "SHELL_TIMEOUT",
		},
		{
			name: "shell exit code nonzero",
			exec: completedExec("dotnet test Foo.Tests.csproj", "Build FAILED.\n<exited with exit code 1>", true),
			want: "EXEC_EXIT_CODE_NONZERO",
		},
		{
			name: "known runner without summary",
			exec: completedExec("dotnet test Foo.Tests.csproj", "  Foo.Tests succeeded (1.0s)\n  Foo.Tests Testing (10.0s)", true),
			want: "NO_TEST_SUMMARY",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			run, ok := Detect(tc.exec)
			if !ok {
				t.Fatalf("Detect(%q) returned false", tc.exec.Arguments["command"])
			}
			if !hasFlag(run.Flags, tc.want) {
				t.Fatalf("flags = %#v, want %s", run.Flags, tc.want)
			}
		})
	}
}

func TestSuspiciousFlagsAreOrdered(t *testing.T) {
	exec := completedExec("go test ./... || true", "FAIL\tgithub.com/example/bar [build failed]\n...\n[truncated]", true)
	run, ok := Detect(exec)
	if !ok {
		t.Fatal("Detect returned false")
	}

	got := flagCodes(run.Flags)
	want := []string{"EXEC_FAILED_BUT_REPORTED_OK", "EXIT_CODE_SUPPRESSED", "BUILD_FAILED", "OUTPUT_TRUNCATED"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("flag order = %#v, want %#v", got, want)
	}
}

func TestResultPaths(t *testing.T) {
	exec := completedExec(
		"dotnet test Foo.Tests.csproj --results-directory artifacts --logger:\"trx;LogFileName=unit.trx\"",
		"Results File: C:\\src\\repo\\TestResults\\foo.trx\nWrote reports/junit-results.xml",
		true,
	)
	run, ok := Detect(exec)
	if !ok {
		t.Fatal("Detect returned false")
	}

	for _, want := range []string{"C:\\src\\repo\\TestResults\\foo.trx", "reports/junit-results.xml", "artifacts", "unit.trx"} {
		if !containsString(run.TrxPaths, want) {
			t.Fatalf("TrxPaths = %#v, want %q", run.TrxPaths, want)
		}
	}
	if hasFlag(run.Flags, "NO_TRX_PRODUCED") {
		t.Fatalf("NO_TRX_PRODUCED should be suppressed when a Results File is present: %#v", run.Flags)
	}
}

func TestDetectAllPreservesChronologicalOrder(t *testing.T) {
	session := &model.Session{
		ToolExecutions: []model.ToolExecution{
			completedExec("Get-ChildItem", "", true),
			completedExec("pytest tests", "3 passed in 0.1s", true),
			completedExec("go test ./...", "ok  \tgithub.com/example/foo\t0.1s", true),
		},
	}

	runs := DetectAll(session)
	if len(runs) != 2 {
		t.Fatalf("DetectAll returned %d runs, want 2", len(runs))
	}
	if runs[0].Runner != "pytest" || runs[1].Runner != "go test" {
		t.Fatalf("runner order = %q, %q", runs[0].Runner, runs[1].Runner)
	}
}

func completedExec(command string, output string, success bool) model.ToolExecution {
	startedAt := time.Unix(1, 0)
	return model.ToolExecution{
		ToolCallID:  "call-test",
		ToolName:    "bash",
		Arguments:   map[string]any{"command": command},
		StartedAt:   startedAt,
		CompletedAt: startedAt.Add(time.Second),
		Success:     success,
		Result:      output,
	}
}

func incompleteExec(command string, output string) model.ToolExecution {
	exec := completedExec(command, output, false)
	exec.CompletedAt = time.Time{}
	return exec
}

func hasFlag(flags []model.SuspiciousFlag, code string) bool {
	for _, flag := range flags {
		if flag.Code == code {
			return true
		}
	}

	return false
}

func flagCodes(flags []model.SuspiciousFlag) []string {
	codes := make([]string, len(flags))
	for i, flag := range flags {
		codes[i] = flag.Code
	}

	return codes
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}

	return false
}
