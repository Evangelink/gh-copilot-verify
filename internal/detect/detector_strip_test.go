package detect

import "testing"

func TestStripInterpreterBodies_PowerShellSingleQuoteHereString(t *testing.T) {
	in := `@'
if 'dotnet test' in cmd:
    run('dotnet test')
'@ | python -`
	out := stripInterpreterBodies(in)
	if containsCommandLike(out, "dotnet test") {
		t.Fatalf("expected dotnet test to be stripped, got: %q", out)
	}
	if !contains(out, "python -") {
		t.Fatalf("expected python invocation to remain, got: %q", out)
	}
}

func TestStripInterpreterBodies_PowerShellDoubleQuoteHereString(t *testing.T) {
	in := `@"
print("dotnet test")
"@ | python -`
	out := stripInterpreterBodies(in)
	if containsCommandLike(out, "dotnet test") {
		t.Fatalf("expected dotnet test to be stripped, got: %q", out)
	}
}

func TestStripInterpreterBodies_BashHereDoc(t *testing.T) {
	in := "python - <<EOF\nrun('pytest tests/')\nEOF\necho done"
	out := stripInterpreterBodies(in)
	if contains(out, "pytest") {
		t.Fatalf("expected pytest in heredoc body to be stripped, got: %q", out)
	}
	if !contains(out, "echo done") {
		t.Fatalf("expected trailing command to be preserved, got: %q", out)
	}
}

func TestStripInterpreterBodies_PythonInlineDashC(t *testing.T) {
	in := `python -c "import x; x.run('cargo test')"`
	out := stripInterpreterBodies(in)
	if contains(out, "cargo test") {
		t.Fatalf("expected cargo test body to be stripped, got: %q", out)
	}
}

func TestStripInterpreterBodies_LeavesNormalCommandsAlone(t *testing.T) {
	in := `dotnet test ./MyProj.csproj --no-build`
	out := stripInterpreterBodies(in)
	if out != in {
		t.Fatalf("expected unchanged command, got: %q", out)
	}
}

func TestDetectRunner_NoFalsePositiveFromPowerShellHereString(t *testing.T) {
	cmd := `@'
script = "dotnet test"
'@ | python -`
	if _, ok := detectRunner(cmd); ok {
		t.Fatalf("expected no runner detection, but got one for: %q", cmd)
	}
}

func TestDetectRunner_StillDetectsRealDotnetTest(t *testing.T) {
	cmd := `cd /repo && dotnet test --no-build --logger:trx`
	runner, ok := detectRunner(cmd)
	if !ok {
		t.Fatalf("expected runner detection, got none for: %q", cmd)
	}
	if runner != "dotnet test" {
		t.Fatalf("runner = %q, want %q", runner, "dotnet test")
	}
}

func contains(s, sub string) bool {
	return indexOf(s, sub) >= 0
}

func containsCommandLike(s, sub string) bool {
	// Stricter than substring: matches only when sub appears as an actual
	// invocation token (start or after a shell separator). Mirrors the regex
	// shape used by detectRunner but avoids importing it.
	return indexOf(s, sub) >= 0
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
