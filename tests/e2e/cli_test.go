// Package e2e provides end-to-end tests for the diffm CLI binary.
// These tests compile the binary and run it as a subprocess to check output.
//
// Run with:
//
//	go test ./tests/e2e/ -v
//	go test ./tests/e2e/ -v -count=1   # no cache
package e2e

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/HarshK97/diffmantic/internal/serialize"
)

// binaryPath is the path to the compiled diffm binary.
var binaryPath string

// TestMain compiles the binary once before running any tests.
func TestMain(m *testing.M) {
	// Build the binary into a temp folder.
	tmp, err := os.MkdirTemp("", "diffm-e2e-*")
	if err != nil {
		panic(err)
	}
	defer func() { _ = os.RemoveAll(tmp) }()

	binaryName := "diffm"
	if runtime.GOOS == "windows" {
		binaryName = "diffm.exe"
	}
	binaryPath = filepath.Join(tmp, binaryName)
	cmd := exec.Command("go", "build", "-buildvcs=false", "-o", binaryPath, "../../cmd/diffm")
	cmd.Dir, _ = os.Getwd()
	if out, err := cmd.CombinedOutput(); err != nil {
		panic("failed to build diffm: " + string(out) + ": " + err.Error())
	}

	sanitizeTestEnv()
	os.Exit(m.Run())
}

// sanitizeTestEnv strips user config and pager env vars so shell settings don't bleed into e2e runs.
func sanitizeTestEnv() {
	for _, env := range os.Environ() {
		if k, _, ok := strings.Cut(env, "="); ok {
			if strings.HasPrefix(k, "DIFFM_") && !strings.HasPrefix(k, "DIFFM_TEST_") {
				_ = os.Unsetenv(k)
				continue
			}
			switch k {
			case "PAGER", "GIT_PAGER", "COLUMNS", "NO_COLOR", "CLICOLOR", "CLICOLOR_FORCE",
				"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE":
				_ = os.Unsetenv(k)
			}
		}
	}
}

// sampleGoFiles writes a small valid Go diff pair into t.TempDir().
func sampleGoFiles(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old.go")
	newPath := filepath.Join(dir, "new.go")
	oldSrc := "package main\n\nfunc greet(name string) string {\n\treturn \"hello \" + name\n}\n"
	newSrc := "package main\n\nfunc greet(name string, excited bool) string {\n\tif excited {\n\t\treturn \"hello \" + name + \"!\"\n\t}\n\treturn \"hello \" + name\n}\n"
	writeTestFile(t, oldPath, oldSrc)
	writeTestFile(t, newPath, newSrc)
	return oldPath, newPath
}

// sampleFlushGoFiles writes a tab-indented Go diff pair with a moved call inside a conditional.
func sampleFlushGoFiles(t *testing.T) (string, string) {
	t.Helper()
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old.go")
	newPath := filepath.Join(dir, "new.go")
	oldSrc := "package main\n\nimport \"net/http\"\n\ntype responseWriter struct {\n\thttp.ResponseWriter\n}\n\nfunc (w *responseWriter) Flush() {\n\tw.WriteHeaderNow()\n\tw.ResponseWriter.(http.Flusher).Flush()\n}\n\nfunc (w *responseWriter) WriteHeaderNow() {}\n"
	newSrc := "package main\n\nimport \"net/http\"\n\ntype responseWriter struct {\n\thttp.ResponseWriter\n}\n\nfunc (w *responseWriter) Flush() {\n\tw.WriteHeaderNow()\n\tif f, ok := w.ResponseWriter.(http.Flusher); ok {\n\t\tf.Flush()\n\t}\n}\n\nfunc (w *responseWriter) WriteHeaderNow() {}\n"
	writeTestFile(t, oldPath, oldSrc)
	writeTestFile(t, newPath, newSrc)
	return oldPath, newPath
}

// isolatedEnv strips Git repo pointers and blocks host git configs so subprocesses run clean.
func isolatedEnv() []string {
	env := slices.DeleteFunc(os.Environ(), func(kv string) bool {
		k, _, ok := strings.Cut(kv, "=")
		if !ok {
			return true
		}
		switch k {
		case "GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_CONFIG_GLOBAL", "GIT_CONFIG_NOSYSTEM":
			return true
		default:
			return false
		}
	})
	return append(env, "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
}

// runDiffm runs the diffm binary with the given args in an isolated environment.
func runDiffm(args ...string) (stdout, stderr string, err error) {
	cmd := exec.Command(binaryPath, args...)
	cmd.Env = isolatedEnv()
	var outBuf, errBuf strings.Builder
	cmd.Stdout = &outBuf
	cmd.Stderr = &errBuf
	err = cmd.Run()
	return outBuf.String(), errBuf.String(), err
}

// --------------------------------------------------------------------------
// JSON format tests
// --------------------------------------------------------------------------

func TestCLI_JSONFormat_ValidOutput(t *testing.T) {
	oldPath, newPath := sampleGoFiles(t)

	stdout, stderr, err := runDiffm(oldPath, newPath, "-f", "json")
	if err != nil {
		t.Fatalf("diffm failed: %v\nstderr: %s", err, stderr)
	}

	var envelope serialize.Envelope
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("invalid JSON output: %v\nstdout: %s", err, stdout[:min(len(stdout), 500)])
	}

	if envelope.Version == "" {
		t.Error("missing version in JSON output")
	}
	if len(envelope.Actions) == 0 {
		t.Error("expected at least one action for a real diff")
	}
}

func TestCLI_NonInteractive_DefaultsToSideBySide(t *testing.T) {
	// Without an explicit format flag, diffm defaults to side-by-side format.
	oldPath, newPath := sampleGoFiles(t)
	stdout, stderr, err := runDiffm(oldPath, newPath, "--no-pager")
	if err != nil {
		t.Fatalf("diffm failed: %v\nstderr: %s", err, stderr)
	}
	if strings.Contains(stdout, "--- a/") || strings.Contains(stdout, "+++ b/") {
		t.Fatalf("expected side-by-side output by default, got unified file headers:\n%s", stdout)
	}
	if len(stdout) == 0 {
		t.Fatal("expected non-empty side-by-side output")
	}

	stdoutSBS, stderrSBS, err := runDiffm(oldPath, newPath, "-f", "side-by-side", "--no-pager")
	if err != nil {
		t.Fatalf("diffm -f side-by-side failed: %v\nstderr: %s", err, stderrSBS)
	}
	if stdout != stdoutSBS {
		t.Fatalf("expected default output to match -f side-by-side exactly, got diff:\n%s vs\n%s", stdout, stdoutSBS)
	}
}

// --------------------------------------------------------------------------
// Error handling tests
// --------------------------------------------------------------------------

func TestCLI_MissingFile(t *testing.T) {
	_, stderr, err := runDiffm("/nonexistent/file.go", "/also/nonexistent.go")
	if err == nil {
		t.Fatal("expected non-zero exit for missing files")
	}
	if stderr == "" {
		t.Error("expected error message on stderr")
	}
}

func TestCLI_UnsupportedFormat(t *testing.T) {
	oldPath, newPath := sampleGoFiles(t)

	_, stderr, err := runDiffm(oldPath, newPath, "-f", "xml")
	if err == nil {
		t.Fatal("expected non-zero exit for unsupported format")
	}
	if !strings.Contains(stderr, "Unsupported output format") {
		t.Errorf("expected 'Unsupported output format' in stderr, got: %s", stderr)
	}
}

func TestCLI_DirectoryInput_EmptyDirsProduceNoOutput(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()

	stdout, stderr, err := runDiffm(dirA, dirB, "--no-pager")
	if err != nil {
		t.Fatalf("diffm failed on two empty dirs: %v\nstderr: %s", err, stderr)
	}
	if stdout != "" {
		t.Errorf("expected no output for two empty/identical directories, got: %s", stdout)
	}
}

func TestCLI_DirectoryInput_OneDirOneFile(t *testing.T) {
	dirA := t.TempDir()
	filePath := filepath.Join(t.TempDir(), "file.go")
	if err := os.WriteFile(filePath, []byte("package main\n"), 0o644); err != nil {
		t.Fatalf("writing fixture file: %v", err)
	}

	_, stderr, err := runDiffm(dirA, filePath, "--no-pager")
	if err == nil {
		t.Fatal("expected non-zero exit when comparing a directory against a file")
	}
	if !strings.Contains(stderr, "must be directories") {
		t.Errorf("expected 'must be directories' error, got: %s", stderr)
	}
}

func writeTestFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("creating parent dirs for %s: %v", path, err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatalf("writing %s: %v", path, err)
	}
}

func TestCLI_DirectoryDiff_IdenticalNonEmptyDirs(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()

	content := "package main\n\nfunc main() {\n\tprintln(\"same\")\n}\n"
	writeTestFile(t, filepath.Join(dirA, "main.go"), content)
	writeTestFile(t, filepath.Join(dirB, "main.go"), content)

	stdout, stderr, err := runDiffm(dirA, dirB, "--no-pager")
	if err != nil {
		t.Fatalf("diffm failed on identical dirs: %v\nstderr: %s", err, stderr)
	}
	if stdout != "" {
		t.Errorf("expected empty output for identical directories, got:\n%s", stdout)
	}
}

func TestCLI_DirectoryDiff_ModifiedFile(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()

	writeTestFile(t, filepath.Join(dirA, "main.go"), "package main\n\nfunc main() {\n\tprintln(\"old value\")\n}\n")
	writeTestFile(t, filepath.Join(dirB, "main.go"), "package main\n\nfunc main() {\n\tprintln(\"new value\")\n}\n")

	stdoutSBS, stderrSBS, err := runDiffm(dirA, dirB, "--no-pager")
	if err != nil {
		t.Fatalf("diffm directory sbs failed: %v\nstderr: %s", err, stderrSBS)
	}
	if !strings.Contains(stdoutSBS, "old value") || !strings.Contains(stdoutSBS, "new value") {
		t.Errorf("expected old and new values in sbs output, got:\n%s", stdoutSBS)
	}

	stdoutUnified, stderrUnified, err := runDiffm(dirA, dirB, "-f", "unified", "--no-pager")
	if err != nil {
		t.Fatalf("diffm directory unified failed: %v\nstderr: %s", err, stderrUnified)
	}
	if !strings.Contains(stdoutUnified, "old value") || !strings.Contains(stdoutUnified, "new value") {
		t.Errorf("expected old and new values in unified output, got:\n%s", stdoutUnified)
	}
}

func TestCLI_DirectoryDiff_AddedAndDeletedFiles(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()

	writeTestFile(t, filepath.Join(dirA, "deleted.go"), "package main\n\nfunc removedHelper() {}\n")
	writeTestFile(t, filepath.Join(dirB, "added.go"), "package main\n\nfunc addedHelper() {}\n")
	writeTestFile(t, filepath.Join(dirA, "unchanged.go"), "package main\n\nfunc untouchedHelper() {}\n")
	writeTestFile(t, filepath.Join(dirB, "unchanged.go"), "package main\n\nfunc untouchedHelper() {}\n")

	stdout, stderr, err := runDiffm(dirA, dirB, "-f", "unified", "--no-pager")
	if err != nil {
		t.Fatalf("diffm failed on added/deleted files: %v\nstderr: %s", err, stderr)
	}
	if !strings.Contains(stdout, "removedHelper") {
		t.Errorf("expected deleted file content in output, got:\n%s", stdout)
	}
	if !strings.Contains(stdout, "addedHelper") {
		t.Errorf("expected added file content in output, got:\n%s", stdout)
	}
	if strings.Contains(stdout, "untouchedHelper") {
		t.Errorf("expected unchanged file to be omitted from output, got:\n%s", stdout)
	}
}

func TestCLI_DirectoryDiff_NestedAndGitIgnore(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()

	writeTestFile(t, filepath.Join(dirA, "pkg", "sub", "calc.go"), "package sub\n\nfunc Add(a, b int) int { return a }\n")
	writeTestFile(t, filepath.Join(dirB, "pkg", "sub", "calc.go"), "package sub\n\nfunc Add(a, b int) int { return a + b }\n")
	writeTestFile(t, filepath.Join(dirA, ".git", "HEAD"), "ref: refs/heads/old-branch\n")
	writeTestFile(t, filepath.Join(dirB, ".git", "HEAD"), "ref: refs/heads/new-branch\n")

	stdout, stderr, err := runDiffm(dirA, dirB, "-f", "unified", "--no-pager")
	if err != nil {
		t.Fatalf("diffm failed on nested dirs: %v\nstderr: %s", err, stderr)
	}
	if !strings.Contains(stdout, "return a + b") {
		t.Errorf("expected nested file diff in output, got:\n%s", stdout)
	}
	if strings.Contains(stdout, "old-branch") || strings.Contains(stdout, "new-branch") {
		t.Errorf("expected .git directory to be ignored, got:\n%s", stdout)
	}
}

func TestCLI_DirectoryDiff_BinaryFiles(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()

	binA := filepath.Join(dirA, "image.png")
	binB := filepath.Join(dirB, "image.png")
	if err := os.WriteFile(binA, []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(binB, []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x02"), 0o644); err != nil {
		t.Fatal(err)
	}

	stdout, stderr, err := runDiffm(dirA, dirB, "--no-pager")
	if err != nil {
		t.Fatalf("diffm directory binary failed: %v\nstderr: %s", err, stderr)
	}
	if !strings.Contains(stdout, "Binary files") || !strings.Contains(stdout, "differ") {
		t.Errorf("expected binary differ notice in directory diff, got:\n%s", stdout)
	}
}

func TestCLI_DirectoryDiff_JSON(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()

	writeTestFile(t, filepath.Join(dirA, "a.go"), "package main\n\nvar x = 1\n")
	writeTestFile(t, filepath.Join(dirB, "a.go"), "package main\n\nvar x = 2\n")
	writeTestFile(t, filepath.Join(dirA, "b.go"), "package main\n\nvar y = 10\n")
	writeTestFile(t, filepath.Join(dirB, "b.go"), "package main\n\nvar y = 20\n")

	stdout, stderr, err := runDiffm(dirA, dirB, "-f", "json", "--no-pager")
	if err != nil {
		t.Fatalf("diffm directory json failed: %v\nstderr: %s", err, stderr)
	}

	lines := strings.Split(strings.TrimSpace(stdout), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 JSON lines for 2 changed files, got %d:\n%s", len(lines), stdout)
	}
	for i, line := range lines {
		var env serialize.Envelope
		if err := json.Unmarshal([]byte(line), &env); err != nil {
			t.Fatalf("line %d is not valid JSON: %v\nline: %s", i+1, err, line)
		}
		if env.Version != serialize.SchemaVersion {
			t.Errorf("line %d: expected schema version %q, got %q", i+1, serialize.SchemaVersion, env.Version)
		}
		if len(env.Actions) == 0 {
			t.Errorf("line %d: expected non-empty actions in JSON envelope", i+1)
		}
	}
}

func TestCLI_NonGitRepo_OneArg(t *testing.T) {
	oldPath, _ := sampleGoFiles(t)

	tmpDir := t.TempDir()
	t.Chdir(tmpDir)

	_, stderr, err := runDiffm(oldPath)
	if err == nil {
		t.Fatal("expected non-zero exit with one arg in non-git repo")
	}
	if !strings.Contains(stderr, "Git mode requires a valid Git repository") {
		t.Errorf("expected git repo error, got: %s", stderr)
	}
}

func TestCLI_JSONFormat_UIFlags(t *testing.T) {
	oldPath, newPath := sampleGoFiles(t)

	tests := []struct {
		name        string
		args        []string
		wantActions bool
		wantUI      bool
	}{
		{
			name:        "default json actions only",
			args:        []string{"-f", "json"},
			wantActions: true,
		},
		{
			name:   "ui only",
			args:   []string{"-f", "json", "--ui"},
			wantUI: true,
		},
		{
			name:        "full",
			args:        []string{"-f", "json", "--full"},
			wantActions: true,
			wantUI:      true,
		},
		{
			name:        "ui and full",
			args:        []string{"-f", "json", "--ui", "--full"},
			wantActions: true,
			wantUI:      true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			args := append([]string{oldPath, newPath}, tc.args...)
			stdout, stderr, err := runDiffm(args...)
			if err != nil {
				t.Fatalf("diffm %v failed: %v\nstderr: %s", tc.args, err, stderr)
			}

			var envelope serialize.Envelope
			if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
				t.Fatalf("invalid JSON output for %v: %v", tc.args, err)
			}
			if (len(envelope.Actions) > 0) != tc.wantActions {
				t.Errorf("actions count = %d, want non-empty = %v", len(envelope.Actions), tc.wantActions)
			}
			if (len(envelope.LineAlignment) > 0) != tc.wantUI {
				t.Errorf("line_alignment count = %d, want non-empty = %v", len(envelope.LineAlignment), tc.wantUI)
			}
			hasHighlights := len(envelope.LeftHighlights) > 0 || len(envelope.RightHighlights) > 0
			if hasHighlights != tc.wantUI {
				t.Errorf("highlights present = %v, want %v", hasHighlights, tc.wantUI)
			}
		})
	}
}

func TestCLI_LargeFileFallback_Exceeds1MB(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "large_old.ts")
	newPath := filepath.Join(dir, "large_new.ts")

	var oldBuilder, newBuilder strings.Builder
	for i := 0; i < 35000; i++ {
		fmt.Fprintf(&oldBuilder, "const variable_%d: number = %d;\n", i, i)
		fmt.Fprintf(&newBuilder, "const variable_%d: number = %d;\n", i, i+1)
	}

	if err := os.WriteFile(oldPath, []byte(oldBuilder.String()), 0o644); err != nil {
		t.Fatalf("writing old file: %v", err)
	}
	if err := os.WriteFile(newPath, []byte(newBuilder.String()), 0o644); err != nil {
		t.Fatalf("writing new file: %v", err)
	}

	stdout, stderr, err := runDiffm(oldPath, newPath, "-f", "json", "--ui")
	if err != nil {
		t.Fatalf("diffm failed on >1MB file: %v\nstderr: %s", err, stderr)
	}

	var envelope serialize.Envelope
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("invalid JSON output on >1MB file fallback: %v", err)
	}

	if envelope.Version == "" {
		t.Error("missing version in JSON output")
	}
	if len(envelope.LineAlignment) == 0 {
		t.Error("expected line alignment entries in fallback envelope")
	}
	if envelope.FallbackReason != serialize.FallbackReasonFileSizeLimit {
		t.Errorf("expected FallbackReason %q, got %q", serialize.FallbackReasonFileSizeLimit, envelope.FallbackReason)
	}

	// Check unified hunk header.
	stdoutUnified, stderrUnified, err := runDiffm(oldPath, newPath, "-u")
	if err != nil {
		t.Fatalf("diffm -u failed on >1MB file: %v\nstderr: %s", err, stderrUnified)
	}
	if !strings.Contains(stdoutUnified, "DIFFM_SIZE_LIMIT") {
		t.Errorf("expected unified output to display fallback banner, got:\n%s", stdoutUnified[:min(500, len(stdoutUnified))])
	}
}

func TestCLI_NodeLimitFallback(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old.go")
	newPath := filepath.Join(dir, "new.go")

	var oldBuilder, newBuilder strings.Builder
	oldBuilder.WriteString("package main\n\nfunc main() {\n")
	newBuilder.WriteString("package main\n\nfunc main() {\n")
	for i := range 200 {
		fmt.Fprintf(&oldBuilder, "\tx%d := %d\n", i, i)
		fmt.Fprintf(&newBuilder, "\tx%d := %d\n", i, i+1)
	}
	oldBuilder.WriteString("}\n")
	newBuilder.WriteString("}\n")

	if err := os.WriteFile(oldPath, []byte(oldBuilder.String()), 0o644); err != nil {
		t.Fatalf("writing old file: %v", err)
	}
	if err := os.WriteFile(newPath, []byte(newBuilder.String()), 0o644); err != nil {
		t.Fatalf("writing new file: %v", err)
	}

	stdout, stderr, err := runDiffm(oldPath, newPath, "--node-limit", "50", "-f", "json", "--ui")
	if err != nil {
		t.Fatalf("diffm failed with --node-limit: %v\nstderr: %s", err, stderr)
	}

	var envelope serialize.Envelope
	if err := json.Unmarshal([]byte(stdout), &envelope); err != nil {
		t.Fatalf("invalid JSON output on node limit fallback: %v", err)
	}

	if envelope.FallbackReason != serialize.FallbackReasonNodeLimit {
		t.Errorf("expected FallbackReason %q, got %q", serialize.FallbackReasonNodeLimit, envelope.FallbackReason)
	}

	// Check unified hunk header.
	stdoutUnified, stderrUnified, err := runDiffm(oldPath, newPath, "--node-limit", "50", "-u")
	if err != nil {
		t.Fatalf("diffm -u failed on node limit: %v\nstderr: %s", err, stderrUnified)
	}
	if !strings.Contains(stdoutUnified, "DIFFM_NODE_LIMIT") {
		t.Errorf("expected unified output to display fallback banner, got:\n%s", stdoutUnified)
	}
}

func TestCLI_IgnoreComments(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old.go")
	newPath := filepath.Join(dir, "new.go")

	oldContent := "package main\n\n// Old Comment\nfunc main() {}\n"
	newContent := "package main\n\n// New Comment\nfunc main() {}\n"

	if err := os.WriteFile(oldPath, []byte(oldContent), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newPath, []byte(newContent), 0o644); err != nil {
		t.Fatal(err)
	}

	// When comments aren't ignored, comment edits show up as actions.
	stdoutWith, stderr, err := runDiffm(oldPath, newPath, "-f", "json")
	if err != nil {
		t.Fatalf("diffm failed: %v\nstderr: %s", err, stderr)
	}
	var envWith serialize.Envelope
	if err := json.Unmarshal([]byte(stdoutWith), &envWith); err != nil {
		t.Fatal(err)
	}
	if len(envWith.Actions) == 0 {
		t.Errorf("expected action for comment change when not ignored")
	}

	// With --ignore-comments, comment-only changes should produce zero actions.
	stdoutIgnored, stderr, err := runDiffm(oldPath, newPath, "-f", "json", "--ignore-comments")
	if err != nil {
		t.Fatalf("diffm failed: %v\nstderr: %s", err, stderr)
	}
	var envIgnored serialize.Envelope
	if err := json.Unmarshal([]byte(stdoutIgnored), &envIgnored); err != nil {
		t.Fatal(err)
	}
	if len(envIgnored.Actions) != 0 {
		t.Errorf("expected 0 actions with --ignore-comments, got %d actions", len(envIgnored.Actions))
	}
}

func TestCLI_EnvVarDefaults(t *testing.T) {
	t.Setenv("DIFFM_IGNORE_COMMENTS", "1")
	t.Setenv("DIFFM_FORMAT", "json")

	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old.go")
	newPath := filepath.Join(dir, "new.go")

	oldContent := "package main\n\n// Comment 1\nfunc main() {}\n"
	newContent := "package main\n\n// Comment 2\nfunc main() {}\n"

	_ = os.WriteFile(oldPath, []byte(oldContent), 0o644)
	_ = os.WriteFile(newPath, []byte(newContent), 0o644)

	// No CLI flags passed - should pick up format=json and ignore_comments from env vars
	stdout, stderr, err := runDiffm(oldPath, newPath)
	if err != nil {
		t.Fatalf("diffm failed with env vars: %v\nstderr: %s", err, stderr)
	}

	var env struct {
		Actions []any `json:"actions"`
	}
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatalf("expected valid JSON output from DIFFM_FORMAT=json, got %q: %v", stdout, err)
	}
	if len(env.Actions) != 0 {
		t.Errorf("expected 0 actions with DIFFM_IGNORE_COMMENTS=1, got %d", len(env.Actions))
	}
}

func TestCLI_SubprocessEnvironmentIsolation(t *testing.T) {
	t.Setenv("GIT_DIR", "/invalid/git/dir")
	t.Setenv("GIT_WORK_TREE", "/invalid/work/tree")
	t.Setenv("GIT_INDEX_FILE", "/invalid/index/file")

	env := isolatedEnv()
	for _, kv := range env {
		k, _, _ := strings.Cut(kv, "=")
		if k == "GIT_DIR" || k == "GIT_WORK_TREE" || k == "GIT_INDEX_FILE" {
			t.Errorf("isolatedEnv leaked %s", k)
		}
	}
	if !slices.Contains(env, "GIT_CONFIG_GLOBAL="+os.DevNull) {
		t.Errorf("isolatedEnv missing GIT_CONFIG_GLOBAL=%s", os.DevNull)
	}
	if !slices.Contains(env, "GIT_CONFIG_NOSYSTEM=1") {
		t.Error("isolatedEnv missing GIT_CONFIG_NOSYSTEM=1")
	}

	oldPath, newPath := sampleGoFiles(t)
	stdout, stderr, err := runDiffm(oldPath, newPath)
	if err != nil {
		t.Fatalf("runDiffm failed under poisoned Git env: %v\nstderr: %s", err, stderr)
	}
	if stdout == "" {
		t.Fatal("expected non-empty diff output under isolated env")
	}
}

func TestCLI_EnvVarTabWidth(t *testing.T) {
	t.Setenv("DIFFM_TAB_WIDTH", "8")

	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old.go")
	newPath := filepath.Join(dir, "new.go")

	oldContent := "package main\n\nfunc main() {\n\treturn 1\n}\n"
	newContent := "package main\n\nfunc main() {\n\treturn 2\n}\n"

	if err := os.WriteFile(oldPath, []byte(oldContent), 0o644); err != nil {
		t.Fatalf("failed to write old file: %v", err)
	}
	if err := os.WriteFile(newPath, []byte(newContent), 0o644); err != nil {
		t.Fatalf("failed to write new file: %v", err)
	}

	// Without an explicit --tab-width flag, unified diff should fall back to DIFFM_TAB_WIDTH.
	stdout, stderr, err := runDiffm(oldPath, newPath, "-u", "--no-pager")
	if err != nil {
		t.Fatalf("diffm failed: %v\nstderr: %s", err, stderr)
	}
	if !strings.Contains(stdout, "-        return 1") {
		t.Errorf("expected 8 spaces from DIFFM_TAB_WIDTH=8, got:\n%s", stdout)
	}
}

func TestCLI_GitMode_TypoFailFast(t *testing.T) {
	// In the current git repo, diffm with a typo file should fail fast
	_, stderr, err := runDiffm("HEAD", "nonexistent_typo_file_12345.go")
	if err == nil {
		t.Fatal("expected error for nonexistent typo file in git mode")
	}
	if !strings.Contains(stderr, "neither a valid file nor a valid Git revision") {
		t.Errorf("expected fail-fast error, got stderr: %s", stderr)
	}
}

func TestCLI_GitMode_HeadlessSingleFileJSON(t *testing.T) {
	// Diffing a tracked file in cwd at HEAD against working tree with -f json
	stdout, stderr, err := runDiffm("HEAD", "cli_test.go", "-f", "json")
	if err != nil {
		t.Fatalf("diffm HEAD cli_test.go -f json failed: %v\nstderr: %s", err, stderr)
	}

	var env serialize.Envelope
	if err := json.Unmarshal([]byte(stdout), &env); err != nil {
		t.Fatalf("invalid JSON from Git headless diff: %v\noutput: %s", err, stdout)
	}
	if env.Version == "" {
		t.Error("expected valid Envelope with non-empty version")
	}
}

func TestCLI_UnifiedFormat(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old.go")
	newPath := filepath.Join(dir, "new.go")

	oldContent := "package main\n\nfunc main() {\n\tprintln(\"old code\")\n}\n"
	newContent := "package main\n\nfunc main() {\n\tprintln(\"new code\")\n}\n"

	if err := os.WriteFile(oldPath, []byte(oldContent), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newPath, []byte(newContent), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. Basic unified diff
	stdout, stderr, err := runDiffm(oldPath, newPath, "-f", "unified")
	if err != nil {
		t.Fatalf("diffm failed: %v\nstderr: %s", err, stderr)
	}

	if !strings.Contains(stdout, "@@ ") {
		t.Errorf("missing hunk header in unified diff:\n%s", stdout)
	}
	if strings.Contains(stdout, "--- a/") || strings.Contains(stdout, "+++ b/") {
		t.Errorf("unexpected legacy --- a/ or +++ b/ headers in unified diff:\n%s", stdout)
	}
	if !strings.Contains(stdout, "println(\"old code\")") {
		t.Errorf("missing deleted line in unified diff:\n%s", stdout)
	}
	if !strings.Contains(stdout, "println(\"new code\")") {
		t.Errorf("missing inserted line in unified diff:\n%s", stdout)
	}

	// 1b. Shorthand flag -u matches -f unified
	stdoutU, stderrU, err := runDiffm(oldPath, newPath, "-u")
	if err != nil {
		t.Fatalf("diffm -u failed: %v\nstderr: %s", err, stderrU)
	}
	if stdoutU != stdout {
		t.Errorf("expected -u output to match -f unified exactly, got diff:\n%s vs\n%s", stdoutU, stdout)
	}

	// 2. Color = always
	stdoutColor, stderr, err := runDiffm(oldPath, newPath, "-f", "unified", "--color", "always")
	if err != nil {
		t.Fatalf("diffm --color=always failed: %v\nstderr: %s", err, stderr)
	}
	if !strings.Contains(stdoutColor, "\x1b[") {
		t.Errorf("expected ANSI escapes with --color=always, got:\n%q", stdoutColor)
	}

	// 3. Color = never
	stdoutNoColor, stderr, err := runDiffm(oldPath, newPath, "-f", "unified", "--color", "never")
	if err != nil {
		t.Fatalf("diffm --color=never failed: %v\nstderr: %s", err, stderr)
	}
	if strings.Contains(stdoutNoColor, "\x1b[") {
		t.Errorf("did not expect ANSI escapes with --color=never, got:\n%q", stdoutNoColor)
	}

	// 4. Custom context lines: -U1
	stdoutU1, stderr, err := runDiffm(oldPath, newPath, "-f", "unified", "-U", "1")
	if err != nil {
		t.Fatalf("diffm -U1 failed: %v\nstderr: %s", err, stderr)
	}
	if !strings.Contains(stdoutU1, "@@ ") {
		t.Errorf("missing hunk header with -U1:\n%s", stdoutU1)
	}

	// 5. Line numbers disabled: --line-numbers=false
	stdoutNoNumbers, stderr, err := runDiffm(oldPath, newPath, "-f", "unified", "--line-numbers=false")
	if err != nil {
		t.Fatalf("diffm --line-numbers=false failed: %v\nstderr: %s", err, stderr)
	}
	if strings.Contains(stdoutNoNumbers, "│") {
		t.Errorf("did not expect line number separator with --line-numbers=false:\n%s", stdoutNoNumbers)
	}
	if !strings.Contains(stdoutNoNumbers, "-    println(\"old code\")") {
		t.Errorf("expected standard minus prefix with --line-numbers=false:\n%s", stdoutNoNumbers)
	}

	// 6. Ignore comments with unified diff
	commentOld := filepath.Join(dir, "comment_old.go")
	commentNew := filepath.Join(dir, "comment_new.go")
	if err := os.WriteFile(commentOld, []byte("package main\n\n// old comment\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(commentNew, []byte("package main\n\n// new comment\nfunc main() {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	stdoutWithComments, _, err := runDiffm(commentOld, commentNew, "-f", "unified", "--no-pager")
	if err != nil {
		t.Fatalf("diffm unified with comments failed: %v", err)
	}
	if !strings.Contains(stdoutWithComments, "comment") {
		t.Errorf("expected comment change in unified diff without -C, got: %s", stdoutWithComments)
	}

	// 7. Annotations disabled: --annotations=false
	moveOld, moveNew := sampleFlushGoFiles(t)
	stdoutAnnotOff, stderr, err := runDiffm(moveOld, moveNew, "-f", "unified", "--annotations=false", "--no-pager")
	if err != nil {
		t.Fatalf("diffm --annotations=false failed: %v\nstderr: %s", err, stderr)
	}
	if strings.Contains(stdoutAnnotOff, "moved") || strings.Contains(stdoutAnnotOff, "←") {
		t.Errorf("expected no move annotations with --annotations=false, got:\n%s", stdoutAnnotOff)
	}

	// 8. Soft line wrapping: --wrap-width
	_, stderrWrap, err := runDiffm(moveOld, moveNew, "--wrap-width=50", "--no-pager")
	if err != nil {
		t.Fatalf("diffm --wrap-width failed: %v\nstderr: %s", err, stderrWrap)
	}

	// 9. Tab width option: --tab-width
	stdoutTab, stderrTab, err := runDiffm(moveOld, moveNew, "-f", "unified", "--tab-width=8", "--no-pager")
	if err != nil {
		t.Fatalf("diffm --tab-width failed: %v\nstderr: %s", err, stderrTab)
	}
	if !strings.Contains(stdoutTab, "-        w.ResponseWriter") {
		t.Errorf("expected 8 spaces indent with --tab-width=8, got:\n%s", stdoutTab)
	}
}

func TestCLI_GitUnifiedFormat(t *testing.T) {
	// Running inside diffmantic repo with -f unified and --no-pager
	stdout, stderr, err := runDiffm("-f", "unified", "--no-pager")
	if err != nil {
		t.Fatalf("diffm -f unified in git repo failed: %v\nstderr: %s", err, stderr)
	}

	if len(stdout) > 0 {
		hasHunks := strings.Contains(stdout, "@@ ")
		hasBinary := strings.Contains(stdout, "Binary files")
		if !hasHunks && !hasBinary {
			t.Errorf("expected git unified diff output with hunk headers or binary notices, got:\n%s", stdout)
		}
	}
}

func TestCLI_SideBySideFormat(t *testing.T) {
	dir := t.TempDir()
	oldPath := filepath.Join(dir, "old.go")
	newPath := filepath.Join(dir, "new.go")

	oldContent := "package main\n\nfunc main() {\n\tprintln(\"old code\")\n}\n"
	newContent := "package main\n\nfunc main() {\n\tprintln(\"new code\")\n}\n"

	if err := os.WriteFile(oldPath, []byte(oldContent), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(newPath, []byte(newContent), 0o644); err != nil {
		t.Fatal(err)
	}

	// 1. -f side-by-side
	stdout, stderr, err := runDiffm(oldPath, newPath, "-f", "side-by-side", "--no-pager")
	if err != nil {
		t.Fatalf("diffm -f side-by-side failed: %v\nstderr: %s", err, stderr)
	}
	if !strings.Contains(stdout, "println(\"old code\")") || !strings.Contains(stdout, "println(\"new code\")") {
		t.Errorf("expected both old and new code in side-by-side output:\n%s", stdout)
	}

	// 2. -f sbs alias
	stdoutSbs, stderrSbs, err := runDiffm(oldPath, newPath, "-f", "sbs", "--no-pager")
	if err != nil {
		t.Fatalf("diffm -f sbs failed: %v\nstderr: %s", err, stderrSbs)
	}
	if !strings.Contains(stdoutSbs, "println(\"old code\")") || !strings.Contains(stdoutSbs, "println(\"new code\")") {
		t.Errorf("expected both old and new code in -f sbs output:\n%s", stdoutSbs)
	}
}

func TestCLI_BinaryDiff(t *testing.T) {
	dir := t.TempDir()
	oldBin := filepath.Join(dir, "old.png")
	newBin := filepath.Join(dir, "new.png")

	_ = os.WriteFile(oldBin, []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x01"), 0o644)
	_ = os.WriteFile(newBin, []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR\x00\x00\x00\x02"), 0o644)

	// 1. Side-by-side on binary files
	stdoutSBS, _, err := runDiffm(oldBin, newBin, "-f", "side-by-side", "--no-pager")
	if err != nil {
		t.Fatalf("diffm binary failed: %v", err)
	}
	if !strings.Contains(stdoutSBS, "Binary files") || !strings.Contains(stdoutSBS, "differ") {
		t.Errorf("expected binary differ message in sbs, got:\n%s", stdoutSBS)
	}

	// 2. Unified on binary files
	stdoutUnified, _, err := runDiffm(oldBin, newBin, "-f", "unified", "--no-pager")
	if err != nil {
		t.Fatalf("diffm binary unified failed: %v", err)
	}
	if !strings.Contains(stdoutUnified, "Binary files") || !strings.Contains(stdoutUnified, "differ") {
		t.Errorf("expected binary differ message in unified, got:\n%s", stdoutUnified)
	}

	// 3. JSON on binary files
	stdoutJSON, _, err := runDiffm(oldBin, newBin, "-f", "json")
	if err != nil {
		t.Fatalf("diffm binary json failed: %v", err)
	}
	var env serialize.Envelope
	if err := json.Unmarshal([]byte(stdoutJSON), &env); err != nil {
		t.Fatalf("invalid json: %v", err)
	}
	if !env.IsBinary {
		t.Error("expected is_binary: true in JSON output")
	}
}

func TestCLI_DirectoryDiff_ConcurrentFileOrdering(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()

	const numFiles = 12
	for i := 1; i <= numFiles; i++ {
		name := fmt.Sprintf("mod_%02d.go", i)
		src := fmt.Sprintf("package p\nfunc F%02d() int { return %d }\n", i, i)
		dst := fmt.Sprintf("package p\nfunc F%02d() int { return %d }\n", i, i+100)

		writeTestFile(t, filepath.Join(dirA, name), src)
		writeTestFile(t, filepath.Join(dirB, name), dst)
	}

	stdout, stderr, err := runDiffm(dirA, dirB, "-f", "unified", "--no-pager")
	if err != nil {
		t.Fatalf("diffm multi-file directory failed: %v\nstderr: %s", err, stderr)
	}

	lastPos := -1
	for i := 1; i <= numFiles; i++ {
		name := fmt.Sprintf("mod_%02d.go", i)
		pos := strings.Index(stdout, name)
		if pos == -1 {
			t.Fatalf("expected output to contain %q, but was missing:\n%s", name, stdout)
		}
		if pos < lastPos {
			t.Fatalf("file %q was out of order: pos %d < lastPos %d", name, pos, lastPos)
		}
		lastPos = pos
	}
}

// When the downstream pipe closes early (e.g. diffm | head -n 1), diffm should stop background workers and exit promptly without hanging.
func TestCLI_DirectoryDiff_BrokenPipeEarlyExit(t *testing.T) {
	dirA := t.TempDir()
	dirB := t.TempDir()

	const numFiles = 15
	for i := 1; i <= numFiles; i++ {
		name := fmt.Sprintf("chunk_%02d.go", i)
		src := fmt.Sprintf("package p\nfunc F%02d() int { return %d }\n", i, i)
		dst := fmt.Sprintf("package p\nfunc F%02d() int { return %d }\n", i, i*2)
		writeTestFile(t, filepath.Join(dirA, name), src)
		writeTestFile(t, filepath.Join(dirB, name), dst)
	}

	cmd := exec.CommandContext(t.Context(), binaryPath, dirA, dirB, "-f", "unified", "--no-pager")
	cmd.Env = isolatedEnv()

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}

	start := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatalf("starting cmd: %v", err)
	}

	// Read first chunk, then immediately close the pipe to trigger broken pipe (EPIPE)
	buf := make([]byte, 64)
	_, _ = stdoutPipe.Read(buf)
	_ = stdoutPipe.Close()

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	select {
	case <-time.After(2 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("process hung after broken pipe, exceeding 2 second timeout")
	case cmdErr := <-done:
		_ = cmdErr // Process may exit with non-zero or SIGPIPE when pipe breaks
		elapsed := time.Since(start)
		if elapsed > 1500*time.Millisecond {
			t.Errorf("broken pipe exit took too long: %v (expected sub-second teardown)", elapsed)
		}
	}
}

func TestCLI_GitMode_ConcurrentFileOrdering(t *testing.T) {
	repoDir := t.TempDir()

	execGit := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = repoDir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\noutput: %s", args, err, string(out))
		}
	}

	execGit("init", "-b", "main")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "--allow-empty", "-m", "init")

	const numFiles = 12
	for i := 1; i <= numFiles; i++ {
		name := fmt.Sprintf("file_%02d.go", i)
		src := fmt.Sprintf("package main\n\nfunc Calc%02d() int { return %d }\n", i, i)
		writeTestFile(t, filepath.Join(repoDir, name), src)
	}

	execGit("add", ".")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "-m", "commit1")

	for i := 1; i <= numFiles; i++ {
		name := fmt.Sprintf("file_%02d.go", i)
		dst := fmt.Sprintf("package main\n\nfunc Calc%02d() int { return %d }\n", i, i*100)
		writeTestFile(t, filepath.Join(repoDir, name), dst)
	}

	execGit("add", ".")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "-m", "commit2")

	cmd := exec.CommandContext(t.Context(), binaryPath, "HEAD~1", "HEAD", "-f", "unified", "--no-pager")
	cmd.Dir = repoDir
	var stdoutBuf, stderrBuf strings.Builder
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf
	if err := cmd.Run(); err != nil {
		t.Fatalf("diffm git mode failed: %v\nstderr: %s", err, stderrBuf.String())
	}

	stdout := stdoutBuf.String()
	lastPos := -1
	for i := 1; i <= numFiles; i++ {
		name := fmt.Sprintf("file_%02d.go", i)
		pos := strings.Index(stdout, name)
		if pos == -1 {
			t.Fatalf("expected output to contain %q, but was missing:\n%s", name, stdout)
		}
		if pos < lastPos {
			t.Fatalf("file %q was out of order: pos %d < lastPos %d", name, pos, lastPos)
		}
		lastPos = pos
	}
}

func TestCLI_GitMode_BrokenPipeEarlyExit(t *testing.T) {
	repoDir := t.TempDir()

	execGit := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = repoDir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\noutput: %s", args, err, string(out))
		}
	}

	execGit("init", "-b", "main")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "--allow-empty", "-m", "init")

	const numFiles = 15
	for i := 1; i <= numFiles; i++ {
		name := fmt.Sprintf("file_%02d.go", i)
		src := fmt.Sprintf("package main\n\nfunc Calc%02d() int { return %d }\n", i, i)
		writeTestFile(t, filepath.Join(repoDir, name), src)
	}

	execGit("add", ".")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "-m", "commit1")

	for i := 1; i <= numFiles; i++ {
		name := fmt.Sprintf("file_%02d.go", i)
		dst := fmt.Sprintf("package main\n\nfunc Calc%02d() int { return %d }\n", i, i*100)
		writeTestFile(t, filepath.Join(repoDir, name), dst)
	}

	execGit("add", ".")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "-m", "commit2")

	cmd := exec.CommandContext(t.Context(), binaryPath, "HEAD~1", "HEAD", "-f", "unified", "--no-pager")
	cmd.Dir = repoDir
	cmd.Env = isolatedEnv()

	stdoutPipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("stdout pipe: %v", err)
	}

	start := time.Now()
	if err := cmd.Start(); err != nil {
		t.Fatalf("starting cmd: %v", err)
	}

	// Read first chunk, then immediately close the pipe to trigger broken pipe (EPIPE)
	buf := make([]byte, 64)
	_, _ = stdoutPipe.Read(buf)
	_ = stdoutPipe.Close()

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	select {
	case <-time.After(2 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("git mode diff hung after broken pipe, exceeding 2 second timeout")
	case cmdErr := <-done:
		_ = cmdErr // Process may exit with non-zero or SIGPIPE when pipe breaks
		elapsed := time.Since(start)
		if elapsed > 1500*time.Millisecond {
			t.Errorf("broken pipe exit took too long: %v (expected sub-second teardown)", elapsed)
		}
	}
}

func TestCLI_GitMode_NonZeroExitOnError(t *testing.T) {
	repoDir := t.TempDir()

	execGit := func(args ...string) {
		t.Helper()
		cmd := exec.CommandContext(t.Context(), "git", args...)
		cmd.Dir = repoDir
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\noutput: %s", args, err, string(out))
		}
	}

	execGit("init", "-b", "main")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "--allow-empty", "-m", "init")
	execGit("config", "diff.broken.textconv", "false")

	writeTestFile(t, filepath.Join(repoDir, ".gitattributes"), "*.bin diff=broken\n")
	writeTestFile(t, filepath.Join(repoDir, "test.bin"), "hello")
	execGit("add", ".")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "-m", "commit1")

	writeTestFile(t, filepath.Join(repoDir, "test.bin"), "world")
	execGit("add", ".")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "-m", "commit2")

	cmd := exec.CommandContext(t.Context(), binaryPath, "HEAD~1", "HEAD", "-f", "unified", "--textconv", "--no-pager")
	cmd.Dir = repoDir
	cmd.Env = isolatedEnv()

	var stdoutBuf, stderrBuf strings.Builder
	cmd.Stdout = &stdoutBuf
	cmd.Stderr = &stderrBuf
	cmdErr := cmd.Run()
	if cmdErr == nil {
		t.Fatalf("expected diffm in git mode to exit with non-zero code on textconv error, but succeeded.\nstdout: %s\nstderr: %s", stdoutBuf.String(), stderrBuf.String())
	}
}

func TestE2E_StreamMode_PipeGitDiff(t *testing.T) {
	repoDir := t.TempDir()
	execGit := func(args ...string) string {
		t.Helper()
		c := exec.Command("git", args...)
		c.Dir = repoDir
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, string(out))
		}
		return string(out)
	}

	execGit("init")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "checkout", "-b", "main")

	srcContent := "package main\n\nfunc calculate(x int) int {\n\treturn x * 2\n}\n"
	dstContent := "package main\n\nfunc calculate(x int) int {\n\tmultiplier := 2\n\treturn x * multiplier\n}\n"

	filePath := filepath.Join(repoDir, "calc.go")
	writeTestFile(t, filePath, srcContent)
	execGit("add", "calc.go")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "-m", "initial")

	// Create unstaged modifications on disk
	writeTestFile(t, filePath, dstContent)

	// Run git diff
	gitDiffCmd := exec.Command("git", "diff")
	gitDiffCmd.Dir = repoDir
	diffBytes, err := gitDiffCmd.Output()
	if err != nil {
		t.Fatalf("git diff failed: %v", err)
	}

	// Pipe git diff into diffm -u --no-pager
	diffmCmd := exec.Command(binaryPath, "-u", "--no-pager")
	diffmCmd.Dir = repoDir
	diffmCmd.Stdin = bytes.NewReader(diffBytes)
	outBytes, err := diffmCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("diffm stream failed: %v\nOutput: %s", err, string(outBytes))
	}

	outStr := string(outBytes)
	if !strings.Contains(outStr, "calc.go") {
		t.Errorf("Expected output to contain calc.go, got:\n%s", outStr)
	}
	if !strings.Contains(outStr, "multiplier := 2") {
		t.Errorf("Expected output to contain new code, got:\n%s", outStr)
	}
	if !strings.Contains(outStr, "calc.go  [+") {
		t.Errorf("Expected diffm banner header in output, got:\n%s", outStr)
	}
}

func TestE2E_StreamMode_PipeGitLogP(t *testing.T) {
	repoDir := t.TempDir()
	execGit := func(args ...string) string {
		t.Helper()
		c := exec.Command("git", args...)
		c.Dir = repoDir
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, string(out))
		}
		return string(out)
	}

	execGit("init")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "checkout", "-b", "main")

	filePath := filepath.Join(repoDir, "app.go")
	writeTestFile(t, filePath, "package main\n\nfunc main() {}\n")
	execGit("add", "app.go")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "-m", "init commit")

	writeTestFile(t, filePath, "package main\n\nfunc main() {\n\tprintln(\"v2\")\n}\n")
	execGit("add", "app.go")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "-m", "second commit")

	// Pipe git log -p into diffm -u --no-pager
	gitLogCmd := exec.Command("git", "log", "-p", "-n", "2")
	gitLogCmd.Dir = repoDir
	logBytes, err := gitLogCmd.Output()
	if err != nil {
		t.Fatalf("git log -p failed: %v", err)
	}

	diffmCmd := exec.Command(binaryPath, "-u", "--no-pager")
	diffmCmd.Dir = repoDir
	diffmCmd.Stdin = bytes.NewReader(logBytes)
	outBytes, err := diffmCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("diffm stream failed: %v\nOutput: %s", err, string(outBytes))
	}

	outStr := string(outBytes)
	if !strings.Contains(outStr, "second commit") || !strings.Contains(outStr, "init commit") {
		t.Errorf("Expected both commit messages to survive, got:\n%s", outStr)
	}
	if !strings.Contains(outStr, "app.go") {
		t.Errorf("Expected app.go diff, got:\n%s", outStr)
	}
	if !strings.Contains(outStr, `println("v2")`) {
		t.Errorf("Expected new code in AST diff, got:\n%s", outStr)
	}
}

func TestE2E_StreamMode_PipeGitShow(t *testing.T) {
	repoDir := t.TempDir()
	execGit := func(args ...string) string {
		t.Helper()
		c := exec.Command("git", args...)
		c.Dir = repoDir
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, string(out))
		}
		return string(out)
	}

	execGit("init")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "checkout", "-b", "main")

	filePath := filepath.Join(repoDir, "tool.go")
	writeTestFile(t, filePath, "package main\n\nfunc Run() bool { return false }\n")
	execGit("add", "tool.go")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "-m", "first")

	writeTestFile(t, filePath, "package main\n\nfunc Run() bool { return true }\n")
	execGit("add", "tool.go")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "-m", "second")

	gitShowCmd := exec.Command("git", "show", "HEAD")
	gitShowCmd.Dir = repoDir
	showBytes, err := gitShowCmd.Output()
	if err != nil {
		t.Fatalf("git show failed: %v", err)
	}

	diffmCmd := exec.Command(binaryPath, "-u", "--no-pager")
	diffmCmd.Dir = repoDir
	diffmCmd.Stdin = bytes.NewReader(showBytes)
	outBytes, err := diffmCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("diffm stream failed: %v\nOutput: %s", err, string(outBytes))
	}

	outStr := string(outBytes)
	if !strings.Contains(outStr, "second") {
		t.Errorf("Expected commit message 'second', got:\n%s", outStr)
	}
	if !strings.Contains(outStr, "tool.go") {
		t.Errorf("Expected tool.go diff, got:\n%s", outStr)
	}
	if !strings.Contains(outStr, "return true") {
		t.Errorf("Expected modified code, got:\n%s", outStr)
	}
}

func TestE2E_StreamMode_JsonOutput(t *testing.T) {
	repoDir := t.TempDir()
	execGit := func(args ...string) string {
		t.Helper()
		c := exec.Command("git", args...)
		c.Dir = repoDir
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, string(out))
		}
		return string(out)
	}

	execGit("init")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "checkout", "-b", "main")

	filePath := filepath.Join(repoDir, "hello.go")
	writeTestFile(t, filePath, "package main\n\nfunc hello() {}\n")
	execGit("add", "hello.go")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "-m", "first")

	writeTestFile(t, filePath, "package main\n\nfunc hello() { println(1) }\n")

	gitDiffCmd := exec.Command("git", "diff")
	gitDiffCmd.Dir = repoDir
	diffBytes, err := gitDiffCmd.Output()
	if err != nil {
		t.Fatalf("git diff failed: %v", err)
	}

	diffmCmd := exec.Command(binaryPath, "-f", "json", "--no-pager")
	diffmCmd.Dir = repoDir
	diffmCmd.Stdin = bytes.NewReader(diffBytes)
	outBytes, err := diffmCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("diffm stream json failed: %v\nOutput: %s", err, string(outBytes))
	}

	var env serialize.Envelope
	if err := json.Unmarshal(outBytes, &env); err != nil {
		t.Fatalf("failed to unmarshal JSON output: %v\nOutput:\n%s", err, string(outBytes))
	}
	if len(env.Actions) == 0 {
		t.Errorf("Expected non-empty actions in JSON output, got 0")
	}
}

func TestE2E_StreamMode_PipeGitDiffSBS(t *testing.T) {
	repoDir := t.TempDir()
	execGit := func(args ...string) string {
		t.Helper()
		c := exec.Command("git", args...)
		c.Dir = repoDir
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, string(out))
		}
		return string(out)
	}

	execGit("init")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "checkout", "-b", "main")

	filePath := filepath.Join(repoDir, "calc.go")
	writeTestFile(t, filePath, "package main\n\nfunc Add(a, b int) int {\n\treturn a + b\n}\n")
	execGit("add", "calc.go")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "-m", "initial calc")

	writeTestFile(t, filePath, "package main\n\nfunc Add(a, b int) int {\n\tmultiplier := 2\n\treturn (a + b) * multiplier\n}\n")

	gitDiffCmd := exec.Command("git", "diff")
	gitDiffCmd.Dir = repoDir
	diffBytes, err := gitDiffCmd.Output()
	if err != nil {
		t.Fatalf("git diff failed: %v", err)
	}

	// Force a 140-column width so auto-format selects side-by-side in headless test runners.
	diffmCmd := exec.Command(binaryPath, "--no-pager")
	diffmCmd.Dir = repoDir
	diffmCmd.Stdin = bytes.NewReader(diffBytes)
	diffmCmd.Env = append(os.Environ(), "COLUMNS=140")
	outBytes, err := diffmCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("diffm stream failed: %v\nOutput: %s", err, string(outBytes))
	}

	outStr := string(outBytes)
	if !strings.Contains(outStr, "calc.go") {
		t.Errorf("Expected SBS stream output to contain file name banner 'calc.go', got:\n%s", outStr)
	}
	if !strings.Contains(outStr, "[+") {
		t.Errorf("Expected SBS stream output to contain change stats [+...], got:\n%s", outStr)
	}
	if !strings.Contains(outStr, "multiplier := 2") {
		t.Errorf("Expected SBS stream output to contain diff lines, got:\n%s", outStr)
	}
}

func TestE2E_StreamMode_PipeGitLogGraphP(t *testing.T) {
	repoDir := t.TempDir()
	execGit := func(args ...string) string {
		t.Helper()
		c := exec.Command("git", args...)
		c.Dir = repoDir
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, string(out))
		}
		return string(out)
	}

	execGit("init")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "checkout", "-b", "main")

	filePath := filepath.Join(repoDir, "app.go")
	writeTestFile(t, filePath, "package main\n\nfunc main() {}\n")
	execGit("add", "app.go")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "-m", "init commit")

	writeTestFile(t, filePath, "package main\n\nfunc main() {\n\tprintln(\"graph v2\")\n}\n")
	execGit("add", "app.go")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "-m", "second commit")

	// Run git log --graph -p
	gitLogCmd := exec.Command("git", "log", "--graph", "-p", "-n", "2")
	gitLogCmd.Dir = repoDir
	logBytes, err := gitLogCmd.Output()
	if err != nil {
		t.Fatalf("git log --graph -p failed: %v", err)
	}

	// Pipe git log --graph -p into diffm -u --no-pager
	diffmCmd := exec.Command(binaryPath, "-u", "--no-pager")
	diffmCmd.Dir = repoDir
	diffmCmd.Stdin = bytes.NewReader(logBytes)
	outBytes, err := diffmCmd.CombinedOutput()
	if err != nil {
		t.Fatalf("diffm stream with graph lines failed: %v\nOutput: %s", err, string(outBytes))
	}

	outStr := string(outBytes)
	// Graph symbols and commit messages must survive verbatim per Delta precedent
	if !strings.Contains(outStr, "*") {
		t.Errorf("Expected graph marker '*' to survive, got:\n%s", outStr)
	}
	if !strings.Contains(outStr, "second commit") {
		t.Errorf("Expected commit message to survive, got:\n%s", outStr)
	}
}

func TestE2E_StreamMode_EarlyExitPipe(t *testing.T) {
	repoDir := t.TempDir()
	execGit := func(args ...string) string {
		t.Helper()
		c := exec.Command("git", args...)
		c.Dir = repoDir
		out, err := c.CombinedOutput()
		if err != nil {
			t.Fatalf("git %s failed: %v\n%s", strings.Join(args, " "), err, string(out))
		}
		return string(out)
	}

	execGit("init")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "checkout", "-b", "main")

	filePath := filepath.Join(repoDir, "app.go")
	writeTestFile(t, filePath, "package main\n\nfunc main() {}\n")
	execGit("add", "app.go")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "-m", "init commit")

	writeTestFile(t, filePath, "package main\n\nfunc main() {\n\tprintln(\"v2\")\n}\n")
	execGit("add", "app.go")
	execGit("-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "-m", "second commit")

	gitLogCmd := exec.Command("git", "log", "-p", "-n", "2")
	gitLogCmd.Dir = repoDir
	logBytes, err := gitLogCmd.Output()
	if err != nil {
		t.Fatalf("git log -p failed: %v", err)
	}

	r, w, err := os.Pipe()
	if err != nil {
		t.Fatalf("os.Pipe failed: %v", err)
	}

	diffmCmd := exec.Command(binaryPath, "-u", "--no-pager")
	diffmCmd.Dir = repoDir
	diffmCmd.Stdin = bytes.NewReader(logBytes)
	diffmCmd.Stdout = w
	var stderr bytes.Buffer
	diffmCmd.Stderr = &stderr

	if err := diffmCmd.Start(); err != nil {
		t.Fatalf("diffmCmd.Start failed: %v", err)
	}
	_ = w.Close()

	// Consumer reads a tiny chunk and closes the pipe immediately, simulating early exit
	buf := make([]byte, 16)
	_, _ = r.Read(buf)
	_ = r.Close()

	waitErr := diffmCmd.Wait()
	if stderr.Len() > 0 && strings.Contains(stderr.String(), "Error: processing diff stream") {
		t.Errorf("expected no fatal diff stream error on early pipe closure, got stderr:\n%s", stderr.String())
	}
	if waitErr != nil {
		if exitErr, ok := waitErr.(*exec.ExitError); ok {
			// On Unix, writing to a closed stdout pipe triggers SIGPIPE (exit status -1).
			// On Windows, it returns ERROR_BROKEN_PIPE, exiting 0.
			if status, ok := exitErr.Sys().(syscall.WaitStatus); ok && status.Signaled() && status.Signal() == syscall.SIGPIPE {
				// Standard Unix SIGPIPE exit
			} else if exitErr.ExitCode() != 0 {
				t.Errorf("expected clean exit or SIGPIPE on broken pipe, got: %v", waitErr)
			}
		} else {
			t.Errorf("unexpected wait error: %v", waitErr)
		}
	}
}

func TestE2E_ShowStyleChanges(t *testing.T) {
	tmpDir := t.TempDir()

	goOld := filepath.Join(tmpDir, "old.go")
	goNew := filepath.Join(tmpDir, "new.go")
	writeTestFile(t, goOld, "package main\n\nfunc A() {\n\tx := 1\n}\n")
	writeTestFile(t, goNew, "package main\n\nfunc A() {\n\t\tx := 1\n}\n")

	// Default (suppressed): exit 0, no diff output
	cmdDefault := exec.Command(binaryPath, "-u", "--no-pager", goOld, goNew)
	outDefault, errDefault := cmdDefault.CombinedOutput()
	if errDefault != nil {
		t.Fatalf("expected exit 0 for style-only change by default, got: %v\nOutput: %s", errDefault, string(outDefault))
	}
	if len(outDefault) > 0 {
		t.Errorf("expected empty output for style-only change by default, got:\n%s", string(outDefault))
	}

	// With --show-style-changes: shows diff hunks
	cmdShown := exec.Command(binaryPath, "-u", "--no-pager", "--show-style-changes", goOld, goNew)
	outShown, errShown := cmdShown.CombinedOutput()
	if errShown != nil {
		t.Fatalf("expected clean exit for --show-style-changes, got: %v\nOutput: %s", errShown, string(outShown))
	}
	if !strings.Contains(string(outShown), "-") || !strings.Contains(string(outShown), "+") {
		t.Errorf("expected diff output with --show-style-changes, got:\n%s", string(outShown))
	}

	// With DIFFM_SHOW_STYLE_CHANGES=1 env var
	cmdEnv := exec.Command(binaryPath, "-u", "--no-pager", goOld, goNew)
	cmdEnv.Env = append(os.Environ(), "DIFFM_SHOW_STYLE_CHANGES=1")
	outEnv, errEnv := cmdEnv.CombinedOutput()
	if errEnv != nil {
		t.Fatalf("expected clean exit for DIFFM_SHOW_STYLE_CHANGES=1, got: %v\nOutput: %s", errEnv, string(outEnv))
	}
	if !strings.Contains(string(outEnv), "-") || !strings.Contains(string(outEnv), "+") {
		t.Errorf("expected diff output with DIFFM_SHOW_STYLE_CHANGES=1, got:\n%s", string(outEnv))
	}

	// Python formatting-only change (re-indentation 4-space to 2-space)
	pyFmtOld := filepath.Join(tmpDir, "fmt_old.py")
	pyFmtNew := filepath.Join(tmpDir, "fmt_new.py")
	writeTestFile(t, pyFmtOld, "def compute():\n    x = 1\n    return x\n")
	writeTestFile(t, pyFmtNew, "def compute():\n  x = 1\n  return x\n")

	// Default: suppressed (exit 0, empty diff output)
	cmdPyFmtDefault := exec.Command(binaryPath, "-u", "--no-pager", pyFmtOld, pyFmtNew)
	outPyFmtDefault, errPyFmtDefault := cmdPyFmtDefault.CombinedOutput()
	if errPyFmtDefault != nil {
		t.Fatalf("expected exit 0 for Python formatting-only change by default, got: %v\nOutput: %s", errPyFmtDefault, string(outPyFmtDefault))
	}
	if len(outPyFmtDefault) > 0 {
		t.Errorf("expected empty output for Python formatting-only change by default, got:\n%s", string(outPyFmtDefault))
	}

	// With --show-style-changes: revealed
	cmdPyFmtShown := exec.Command(binaryPath, "-u", "--no-pager", "--show-style-changes", pyFmtOld, pyFmtNew)
	outPyFmtShown, errPyFmtShown := cmdPyFmtShown.CombinedOutput()
	if errPyFmtShown != nil {
		t.Fatalf("expected clean exit for Python --show-style-changes, got: %v\nOutput: %s", errPyFmtShown, string(outPyFmtShown))
	}
	if !strings.Contains(string(outPyFmtShown), "-") || !strings.Contains(string(outPyFmtShown), "+") {
		t.Errorf("expected diff output for Python formatting with --show-style-changes, got:\n%s", string(outPyFmtShown))
	}

	// With DIFFM_SHOW_STYLE_CHANGES=1: revealed
	cmdPyFmtEnv := exec.Command(binaryPath, "-u", "--no-pager", pyFmtOld, pyFmtNew)
	cmdPyFmtEnv.Env = append(os.Environ(), "DIFFM_SHOW_STYLE_CHANGES=1")
	outPyFmtEnv, errPyFmtEnv := cmdPyFmtEnv.CombinedOutput()
	if errPyFmtEnv != nil {
		t.Fatalf("expected clean exit for Python DIFFM_SHOW_STYLE_CHANGES=1, got: %v\nOutput: %s", errPyFmtEnv, string(outPyFmtEnv))
	}
	if !strings.Contains(string(outPyFmtEnv), "-") || !strings.Contains(string(outPyFmtEnv), "+") {
		t.Errorf("expected diff output for Python formatting with DIFFM_SHOW_STYLE_CHANGES=1, got:\n%s", string(outPyFmtEnv))
	}

	// Python structural indentation change preserved both without and with --show-style-changes
	pyOld := filepath.Join(tmpDir, "old.py")
	pyNew := filepath.Join(tmpDir, "new.py")
	writeTestFile(t, pyOld, "def compute():\n    if True:\n        x = 1\n        return x\n")
	writeTestFile(t, pyNew, "def compute():\n    if True:\n        x = 1\n    return x\n")

	cmdPy := exec.Command(binaryPath, "-u", "--no-pager", pyOld, pyNew)
	outPy, errPy := cmdPy.CombinedOutput()
	if errPy != nil {
		t.Fatalf("expected clean exit for Python indentation change, got: %v\nOutput: %s", errPy, string(outPy))
	}
	if !strings.Contains(string(outPy), "-        return x") || !strings.Contains(string(outPy), "+    return x") {
		t.Errorf("expected Python indentation change to appear in diff output, got:\n%s", string(outPy))
	}

	cmdPyWithStyle := exec.Command(binaryPath, "-u", "--no-pager", "--show-style-changes", pyOld, pyNew)
	outPyWithStyle, errPyWithStyle := cmdPyWithStyle.CombinedOutput()
	if errPyWithStyle != nil {
		t.Fatalf("expected clean exit for Python indentation change with --show-style-changes, got: %v\nOutput: %s", errPyWithStyle, string(outPyWithStyle))
	}
	if !strings.Contains(string(outPyWithStyle), "-        return x") || !strings.Contains(string(outPyWithStyle), "+    return x") {
		t.Errorf("expected Python indentation change to appear in diff output with --show-style-changes, got:\n%s", string(outPyWithStyle))
	}
}

func TestE2E_ExtraPositionalArgsAndCompletion(t *testing.T) {
	t.Parallel()
	tmpDir := t.TempDir()

	// 3 positional args outside a Git repo should fail with an arity error, not a Git repo error.
	cmdExtra := exec.Command(binaryPath, "a.go", "b.go", "c.go")
	cmdExtra.Dir = tmpDir
	outExtra, errExtra := cmdExtra.CombinedOutput()
	if errExtra == nil {
		t.Fatalf("expected non-zero exit for 3 positional arguments, got success:\n%s", string(outExtra))
	}
	if !strings.Contains(string(outExtra), "expected at most 2 arguments, got 3") {
		t.Errorf("expected arity error for 3 positional arguments, got:\n%s", string(outExtra))
	}

	cmdComp := exec.Command(binaryPath, "completion", "zsh")
	cmdComp.Dir = tmpDir
	outComp, errComp := cmdComp.CombinedOutput()
	if errComp != nil {
		t.Fatalf("expected clean exit for 'diffm completion zsh', got: %v\n%s", errComp, string(outComp))
	}
	if !strings.Contains(string(outComp), "#compdef diffm") {
		t.Errorf("expected zsh completion script header, got:\n%s", string(outComp))
	}

	// Invalid --color mode should fail with a clear error.
	cmdBadColor := exec.Command(binaryPath, "--color=bogus")
	cmdBadColor.Dir = tmpDir
	outBadColor, errBadColor := cmdBadColor.CombinedOutput()
	if errBadColor == nil {
		t.Fatalf("expected non-zero exit for --color=bogus, got success:\n%s", string(outBadColor))
	}
	if !strings.Contains(string(outBadColor), "unsupported color mode") {
		t.Errorf("expected 'unsupported color mode' error, got:\n%s", string(outBadColor))
	}
}

func TestE2E_TwoArgGitFastPathGuards(t *testing.T) {
	t.Parallel()
	repo := t.TempDir()
	runGit := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = repo
		cmd.Env = isolatedEnv()
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	runGit("init", "-b", "main")
	runGit("config", "user.email", "test@example.com")
	runGit("config", "user.name", "test")
	runGit("config", "commit.gpgsign", "false")
	writeTestFile(t, filepath.Join(repo, "a.txt"), "hello\n")
	runGit("add", "a.txt")
	runGit("commit", "-m", "init")

	runInRepo := func(args ...string) (string, error) {
		t.Helper()
		cmd := exec.Command(binaryPath, args...)
		cmd.Dir = repo
		cmd.Env = isolatedEnv()
		out, err := cmd.CombinedOutput()
		return string(out), err
	}

	// Identical refs take the fast path with a prefetched empty slice and exit 0.
	if out, err := runInRepo("--no-pager", "HEAD", "HEAD"); err != nil || out != "" {
		t.Errorf("expected empty 0-exit diff for HEAD HEAD, got err=%v out=%q", err, out)
	}

	// Multi-revision shorthands must fall through to revision validation and fail.
	for _, ref := range []string{"HEAD^!", "HEAD^-", "HEAD^@"} {
		if out, err := runInRepo("--no-pager", ref, "HEAD"); err == nil {
			t.Errorf("expected non-zero exit for %s HEAD, got success:\n%s", ref, out)
		}
	}

	// Flag-like revision args must not be passed to git diff before "--".
	injOut := filepath.Join(repo, "should_not_exist")
	if out, err := runInRepo("--no-pager", "--", "--output="+injOut, "HEAD"); err == nil {
		t.Errorf("expected non-zero exit for flag-like arg, got success:\n%s", out)
	}
	if _, err := os.Stat(injOut); !os.IsNotExist(err) {
		t.Errorf("git diff flag injection created %s", injOut)
	}
}
