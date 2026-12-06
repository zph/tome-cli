package cmd

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// writeArgDumpScript creates an executable script that prints each argument and
// TOME_SCRIPT_ARGS on its own line, delimited so values are compared exactly.
func writeArgDumpScript(t *testing.T, dir, name string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	body := "#!/bin/sh\nfor a in \"$@\"; do printf 'ARG<%s>\\n' \"$a\"; done\nprintf 'TSA<%s>\\n' \"$TOME_SCRIPT_ARGS\"\nprintf 'ROOT<%s>\\n' \"$TOME_ROOT\"\n"
	if err := os.WriteFile(p, []byte(body), 0755); err != nil {
		t.Fatal(err)
	}
	return p
}

// SHELLQ-001, SHELLQ-002
func TestWrapperShellQuoting(t *testing.T) {
	shells := []string{"bash", "sh"}
	args := []string{`x"$(echo PWNED)"`, `a"b`, `it's`, "$HOME", "`echo BT`", "two words"}

	for _, sh := range shells {
		t.Run(sh, func(t *testing.T) {
			shPath, err := exec.LookPath(sh)
			if err != nil {
				t.Skipf("%s not available: %v", sh, err)
			}
			// Root with space, quote and dollar sign
			tmpDir := filepath.Join(t.TempDir(), `root "q" $x dir`)
			hooksDir := filepath.Join(tmpDir, ".hooks.d")
			if err := os.MkdirAll(hooksDir, 0755); err != nil {
				t.Fatal(err)
			}
			hookName := `00-it's "hook".source`
			hookPath := filepath.Join(hooksDir, hookName)
			if err := os.WriteFile(hookPath, []byte("true\n"), 0644); err != nil {
				t.Fatal(err)
			}
			// A newline in a hook name must not escape the generated comment
			nlName := "01-x\nprintf PWNED\n#.source"
			nlPath := filepath.Join(hooksDir, nlName)
			if err := os.WriteFile(nlPath, []byte("true\n"), 0644); err != nil {
				t.Fatal(err)
			}
			scriptPath := writeArgDumpScript(t, tmpDir, `my "script" $s`)

			config := setupTestConfig(t, tmpDir, "tome-cli")
			hr := NewHookRunner(config)
			hooks := []Hook{{Path: hookPath, Name: hookName, Sourced: true}, {Path: nlPath, Name: nlName, Sourced: true}}
			content, err := hr.GenerateWrapperScriptContent(hooks, scriptPath, args)
			if err != nil {
				t.Fatalf("GenerateWrapperScriptContent: %v", err)
			}

			out, err := exec.Command(shPath, "-c", content).CombinedOutput()
			if err != nil {
				t.Fatalf("wrapper failed: %v\noutput:\n%s\nscript:\n%s", err, out, content)
			}
			got := string(out)
			if strings.Contains(got, "PWNED") && !strings.Contains(got, "$(echo PWNED)") {
				t.Fatalf("command substitution executed:\n%s", got)
			}
			var want strings.Builder
			for _, a := range args {
				want.WriteString("ARG<" + a + ">\n")
			}
			want.WriteString("TSA<" + strings.Join(args, " ") + ">\n")
			want.WriteString("ROOT<" + tmpDir + ">\n")
			if got != want.String() {
				t.Fatalf("output mismatch\n got:\n%s\nwant:\n%s", got, want.String())
			}
		})
	}
}

// COMPGEN-003
func TestRenameWriterLongExecutableName(t *testing.T) {
	setupTestConfig(t, t.TempDir(), "a-very-long-executable-name")
	var out bytes.Buffer
	src := bytes.NewBufferString("complete tome-cli and tome_cli\n")
	inLen := int64(src.Len())

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("panic writing completion: %v", r)
		}
	}()
	n, err := src.WriteTo(&RenameWriter{writer: &out})
	if err != nil {
		t.Fatalf("WriteTo error: %v", err)
	}
	if n != inLen {
		t.Errorf("bytes consumed = %d, want %d", n, inLen)
	}
	want := "complete a-very-long-executable-name and a_very_long_executable_name\n"
	if out.String() != want {
		t.Errorf("got %q, want %q", out.String(), want)
	}
}

// COMPGEN-003: shorter names must not yield a short-write error
func TestRenameWriterShortExecutableName(t *testing.T) {
	setupTestConfig(t, t.TempDir(), "kit")
	var out bytes.Buffer
	src := bytes.NewBufferString("tome-cli\n")
	if _, err := src.WriteTo(&RenameWriter{writer: &out}); err != nil {
		t.Fatalf("WriteTo error: %v", err)
	}
	if out.String() != "kit\n" {
		t.Errorf("got %q", out.String())
	}
}

// COMPDBG-004
func TestCompletionDebugMissingPath(t *testing.T) {
	setupTestConfig(t, t.TempDir(), "tome-cli")
	old := debug
	debug = true
	t.Cleanup(func() { debug = old })

	defer func() {
		if r := recover(); r != nil {
			t.Fatalf("panic in completion with debug: %v", r)
		}
	}()
	ValidArgsFunctionForScripts(nil, []string{"does-not-exist"}, "")
}

// COMPSTAT-005
func TestCompletionSkipsBrokenSymlink(t *testing.T) {
	tmpDir := t.TempDir()
	setupTestConfig(t, tmpDir, "tome-cli")
	if err := os.WriteFile(filepath.Join(tmpDir, "good"), []byte("#!/bin/sh\n# USAGE: good\n"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(tmpDir, "missing-target"), filepath.Join(tmpDir, "broken")); err != nil {
		t.Fatal(err)
	}

	// Capture stdout to ensure nothing is printed there
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	oldStdout := os.Stdout
	os.Stdout = w
	var completions []string
	func() {
		defer func() {
			os.Stdout = oldStdout
			if rec := recover(); rec != nil {
				t.Fatalf("panic in completion with broken symlink: %v", rec)
			}
		}()
		completions, _ = ValidArgsFunctionForScripts(nil, []string{}, "")
	}()
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	var captured bytes.Buffer
	if _, err := captured.ReadFrom(r); err != nil {
		t.Fatal(err)
	}
	if captured.Len() != 0 {
		t.Errorf("unexpected stdout output: %q", captured.String())
	}
	for _, c := range completions {
		if strings.HasPrefix(c, "broken") {
			t.Errorf("broken symlink included in completions: %v", completions)
		}
	}
	found := false
	for _, c := range completions {
		if strings.HasPrefix(c, "good") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected 'good' in completions, got %v", completions)
	}
}

// SHELLQ-001, SHELLQ-002: executable (non-sourced) hooks with shell metacharacters
// in their names run as-is, and their failure message is printed verbatim.
func TestWrapperShellQuotingExecutableHooks(t *testing.T) {
	for _, sh := range []string{"bash", "sh"} {
		t.Run(sh, func(t *testing.T) {
			shPath, err := exec.LookPath(sh)
			if err != nil {
				t.Skipf("%s not available: %v", sh, err)
			}
			tmpDir := t.TempDir()
			hooksDir := filepath.Join(tmpDir, ".hooks.d")
			if err := os.MkdirAll(hooksDir, 0755); err != nil {
				t.Fatal(err)
			}
			okName := `00-ok $(echo PWNED) 'q'`
			okPath := filepath.Join(hooksDir, okName)
			if err := os.WriteFile(okPath, []byte("#!/bin/sh\necho HOOK_OK\n"), 0755); err != nil {
				t.Fatal(err)
			}
			failName := `10-fail $(echo PWNED) it's`
			failPath := filepath.Join(hooksDir, failName)
			if err := os.WriteFile(failPath, []byte("#!/bin/sh\nexit 3\n"), 0755); err != nil {
				t.Fatal(err)
			}
			scriptPath := writeArgDumpScript(t, tmpDir, "target")

			config := setupTestConfig(t, tmpDir, "tome-cli")
			hr := NewHookRunner(config)
			hooks := []Hook{{Path: okPath, Name: okName}, {Path: failPath, Name: failName}}
			content, err := hr.GenerateWrapperScriptContent(hooks, scriptPath, nil)
			if err != nil {
				t.Fatalf("GenerateWrapperScriptContent: %v", err)
			}

			var stdout, stderr bytes.Buffer
			c := exec.Command(shPath, "-c", content)
			c.Stdout, c.Stderr = &stdout, &stderr
			if err := c.Run(); err == nil {
				t.Fatalf("expected failure from failing hook\nstdout:\n%s", stdout.String())
			}
			if stdout.String() != "HOOK_OK\n" {
				t.Errorf("stdout = %q, want %q", stdout.String(), "HOOK_OK\n")
			}
			wantErr := "Error: pre-hook failed: " + failName + "\n"
			if stderr.String() != wantErr {
				t.Errorf("stderr = %q, want %q", stderr.String(), wantErr)
			}
		})
	}
}
