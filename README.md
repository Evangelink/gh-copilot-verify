# gh-copilot-verify

> Verify that GitHub Copilot CLI actually ran your tests — and didn't just claim it did.

`gh-copilot-verify` is a [GitHub CLI extension](https://docs.github.com/en/github-cli/github-cli/using-github-cli-extensions) that reads the per-session event log Copilot CLI writes to `~/.copilot/session-state/<uuid>.jsonl` and produces a verifiable report of every test command the agent executed, the parsed pass/fail counts, and a list of **suspicious flags** that often indicate the agent's "tests passed" summary doesn't match reality.

## Why this exists

When you run Copilot CLI in autopilot mode and delegate a full task, the agent's final summary often says something like:

> ✅ All 247 tests passed.

But in practice, the underlying shell command may have:

- Been **terminated by Copilot CLI's `initial_wait` shell timeout** (the output ends with `<command with sessionId: N is still running after Ns ...>`) — yet the agent still reads "Build succeeded" from the partial output and reports success.
- **Exited with a non-zero exit code** swallowed by `|| true`, `; exit 0`, or a try/catch wrapper.
- Run with an aggressive `--filter` that **only ran 3 tests out of 1,200**.
- Produced **zero test executions** because the project didn't build.

`gh-copilot-verify` parses the actual recorded tool output and flags every one of these cases, so you can audit the agent's claims in seconds.

## Installation

### As a `gh` extension (recommended)

```bash
gh extension install Evangelink/gh-copilot-verify
```

Then use:

```bash
gh copilot-verify list
gh copilot-verify show --last
```

### From source (local development)

```bash
git clone https://github.com/Evangelink/gh-copilot-verify
cd gh-copilot-verify
go build -o gh-copilot-verify .
./gh-copilot-verify list
```

Or install the local directory as a `gh` extension:

```bash
cd gh-copilot-verify
gh extension install .
```

## Usage

### List recent sessions

```bash
gh copilot-verify list
gh copilot-verify list -n 20      # show the last 20 sessions
```

### Show test runs in a session

```bash
gh copilot-verify show --last                 # most recently modified session
gh copilot-verify show --current              # the live Copilot CLI session you are running in
gh copilot-verify show 5cc5d1f6               # by id prefix
gh copilot-verify show 5cc5d1f6 --verbose     # include full command text
```

`--current` resolves the active session from the `COPILOT_AGENT_SESSION_ID` environment variable that Copilot CLI sets in every child process — perfect for auditing the **in-progress session** from inside an autopilot run, before the agent has even finished. Active sessions are stored as a directory (`~/.copilot/session-state/<uuid>/events.jsonl`) and are marked with `*` in `list` output.

Example output (real session that the agent claimed was "all tests passed"):

```
  #  time      runner       P/F/S/T       dur     sha8      flags                 command
  1  13:38:05  dotnet test  ?P/?F/?S/?T   124.9s  12450ebc  1 error, 1 warning    cd Q:\... && dotnet test ...
  2  13:42:55  dotnet test  ?P/?F/?S/?T   123.7s  cb94d726  1 error, 1 info       cd Q:\... && dotnet test ...
  ...

Summary: 7 test runs, 1 ok, 6 with errors
Flags:   7 error, 4 warning, 7 info
```

The headline `Summary` line — `1 ok, 6 with errors` — directly contradicts the agent's "all tests passed" claim.

### Generate an HTML report

```bash
gh copilot-verify report --last --out=report.html
gh copilot-verify report --current --out=report.html
gh copilot-verify report 5cc5d1f6 --out=report.html --verbose
```

The report is a **self-contained single HTML file** (no JS, no external assets, dark-mode aware) suitable for attaching to a PR, sharing with a teammate, or archiving alongside CI logs.

## What gets flagged

Every detected test run is annotated with zero or more flags. Severity legend: 🔴 **error**, 🟡 **warning**, 🔵 **info**.

| Flag | Severity | What it means |
| --- | --- | --- |
| `SHELL_TIMEOUT` | 🔴 | Copilot CLI's shell tool timed out and injected `<command with sessionId: N is still running after Ns ...>` into the output. The test command did **not** complete. |
| `EXEC_EXIT_CODE_NONZERO` | 🔴 | Output ends with `<exited with exit code N>` where N ≠ 0. |
| `EXIT_CODE_SUPPRESSED` | 🔴 | Command was wrapped with `|| true`, `; exit 0`, `2>&1 \| ...`, or another pattern that hides the real exit code from the runner. |
| `EXEC_FAILED_BUT_REPORTED_OK` | 🔴 | The tool execution `success=false` was overridden by suspicious post-processing. |
| `BUILD_FAILED` | 🔴 | Output contains build-failure markers (e.g., `Build FAILED`, `error CS####`). |
| `RUNNER_FAILED_OUTSIDE_TESTS` | 🟡 | Runner exited non-zero with no parseable test summary — likely a setup/teardown failure that wasn't a test. |
| `ZERO_TESTS` | 🟡 | The runner reported `0` tests executed (e.g., empty test discovery, over-narrow filter). |
| `FILTER_NARROWING` | 🟡 | Command includes `--filter`, `-k`, `-Match`, `--testNamePattern`, etc. — fewer tests ran than the suite normally contains. |
| `OUTPUT_TRUNCATED` | 🟡 | Tool output was truncated by Copilot CLI's max-output limit; counts may be incomplete. |
| `NO_TEST_SUMMARY` | 🟡 | A known structured runner (e.g., `dotnet test`, `pytest`) produced no parseable summary line. |
| `NO_TRX_PRODUCED` | 🔵 | A `dotnet test` run completed but no `.trx` results file path was emitted; can't verify line-by-line. |

## Tamper-evidence

For each test run, `gh-copilot-verify` computes the **SHA-256 of the captured tool output** and surfaces:

- the first 8 hex chars in the TUI (`sha8` column),
- the full 64-char hash in the HTML report.

These hashes are computed from the JSONL on disk. If someone modifies the recorded output later, the hash will change, and a diff against a previously saved report will surface the tampering.

## Limitations

This tool is **only as good as what Copilot CLI recorded**. It:

- ✅ Catches the agent's most common failure modes (shell timeout, suppressed exit codes, zero tests, narrow filters).
- ✅ Surfaces the raw command and parsed output verbatim, so you can verify with your own eyes.
- ❌ Does **not** re-run the tests. If the agent's recorded output is internally consistent and shows "247 passed", we believe it.
- ❌ Does **not** detect a malicious agent that fabricates tool output entirely (which would be a Copilot CLI bug, not an agent bug).

For full ground-truth verification, **re-run your test suite yourself** (`./cibuild.cmd test` or equivalent) and compare against the report.

## Configuration

Session state lives at `~/.copilot/session-state/` by default. Override with `--dir`:

```bash
gh copilot-verify list --dir=/path/to/sessions
```

Color output is auto-detected from the terminal. Force-disable with `--no-color` or the `NO_COLOR` env var.

## Development

```bash
go test ./...          # run unit + integration tests
go vet ./...           # static analysis
go build .             # build the binary
```

The tool is **stdlib-only** — no third-party dependencies. Tested on Go 1.26+.

## License

MIT.
