package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"
)

// TestMain clears Git pointer env vars so the host repo state doesn't leak into tests.
func TestMain(m *testing.M) {
	for _, k := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE"} {
		_ = os.Unsetenv(k)
	}
	os.Exit(m.Run())
}

func TestIsGitRepository(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get current working directory: %v", err)
	}

	if !IsGitRepository(cwd) {
		t.Errorf("expected %s to be a Git repository", cwd)
	}

	tempDir, err := os.MkdirTemp("", "not-git")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer func() { _ = os.RemoveAll(tempDir) }()

	if IsGitRepository(tempDir) {
		t.Errorf("expected %s to NOT be a Git repository", tempDir)
	}
}

func TestGetStatus(t *testing.T) {
	tempDir := t.TempDir()
	if _, err := RunGit(tempDir, "init", "-b", "main"); err != nil {
		t.Fatalf("git init failed: %v", err)
	}
	if _, err := RunGit(tempDir, "-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "--allow-empty", "-m", "init"); err != nil {
		t.Fatalf("initial commit failed: %v", err)
	}

	// Clean repo
	clean, err := GetStatus(tempDir, "")
	if err != nil {
		t.Fatalf("GetStatus on clean repo failed: %v", err)
	}
	if len(clean) != 0 {
		t.Errorf("expected 0 files in clean repo, got %d", len(clean))
	}

	// Staged file
	testFile := filepath.Join(tempDir, "hello.go")
	if err := os.WriteFile(testFile, []byte("package main\n"), 0o644); err != nil {
		t.Fatalf("write file failed: %v", err)
	}
	if _, err := RunGit(tempDir, "add", "hello.go"); err != nil {
		t.Fatalf("git add failed: %v", err)
	}

	files, err := GetStatus(tempDir, "")
	if err != nil {
		t.Fatalf("GetStatus after staging failed: %v", err)
	}
	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(files))
	}
	if files[0].Path != "hello.go" {
		t.Errorf("expected path 'hello.go', got %q", files[0].Path)
	}
	if !files[0].Staged {
		t.Error("expected Staged=true for newly added file")
	}

	// Path filter
	filtered, err := GetStatus(tempDir, "nonexistent.go")
	if err != nil {
		t.Fatalf("GetStatus with pathFilter failed: %v", err)
	}
	if len(filtered) != 0 {
		t.Errorf("expected 0 files with non-matching filter, got %d", len(filtered))
	}
}

func TestGetChangedFiles(t *testing.T) {
	tempDir := t.TempDir()
	if _, err := RunGit(tempDir, "init", "-b", "main"); err != nil {
		t.Fatalf("git init failed: %v", err)
	}
	if _, err := RunGit(tempDir, "-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "--allow-empty", "-m", "init"); err != nil {
		t.Fatalf("initial commit failed: %v", err)
	}

	filePath := filepath.Join(tempDir, "hello.go")
	if err := os.WriteFile(filePath, []byte("package main\n"), 0o644); err != nil {
		t.Fatalf("write file failed: %v", err)
	}
	if _, err := RunGit(tempDir, "add", "hello.go"); err != nil {
		t.Fatalf("git add failed: %v", err)
	}
	if _, err := RunGit(tempDir, "-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "-m", "add hello"); err != nil {
		t.Fatalf("commit failed: %v", err)
	}

	// Status mode on clean repo
	statusFiles, err := GetChangedFiles(tempDir, "", "", "")
	if err != nil {
		t.Fatalf("GetChangedFiles (status mode) failed: %v", err)
	}
	if len(statusFiles) != 0 {
		t.Errorf("expected 0 changed files in clean repo, got %d", len(statusFiles))
	}

	// Ref mode (HEAD~1 vs HEAD)
	refFiles, err := GetChangedFiles(tempDir, "HEAD~1", "HEAD", "")
	if err != nil {
		t.Fatalf("GetChangedFiles (HEAD~1 vs HEAD) failed: %v", err)
	}
	if len(refFiles) != 1 {
		t.Fatalf("expected 1 changed file between HEAD~1 and HEAD, got %d", len(refFiles))
	}
	if refFiles[0].Path != "hello.go" {
		t.Errorf("expected changed file 'hello.go', got %q", refFiles[0].Path)
	}
	if !IsNullOID(refFiles[0].OldOID) {
		t.Errorf("expected null OldOID for added file, got %q", refFiles[0].OldOID)
	}
	if refFiles[0].NewOID == "" || IsNullOID(refFiles[0].NewOID) {
		t.Errorf("expected non-null NewOID for added file, got %q", refFiles[0].NewOID)
	}
}

func TestGetChangedFiles_RenameBinaryAndBatchByOID(t *testing.T) {
	tempDir := t.TempDir()
	execGit := func(args ...string) {
		t.Helper()
		if _, err := RunGit(tempDir, args...); err != nil {
			t.Fatalf("git %v failed: %v", args, err)
		}
	}
	execGit("init", "-b", "main")
	execGit("config", "user.email", "t@test.com")
	execGit("config", "user.name", "test")
	execGit("config", "commit.gpgsign", "false")

	if err := os.WriteFile(filepath.Join(tempDir, "old name.txt"), []byte("line1\nline2\nline3\nline4\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tempDir, "bin_old.dat"), []byte{0x00, 0x01, 0x02, 0x03, 0x04, 0x05}, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tempDir, "keep.txt"), []byte("v1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	execGit("add", ".")
	execGit("commit", "-m", "c1")

	renamedName := "new \"name\".txt"
	if runtime.GOOS == "windows" {
		renamedName = "new café.txt"
	}
	if err := os.Rename(filepath.Join(tempDir, "old name.txt"), filepath.Join(tempDir, renamedName)); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(filepath.Join(tempDir, "bin_old.dat"), filepath.Join(tempDir, "bin_new.dat")); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tempDir, "keep.txt"), []byte("v2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(tempDir, "added.txt"), []byte("new\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	execGit("add", "-A")
	execGit("commit", "-m", "c2")

	files, err := GetChangedFiles(tempDir, "HEAD~1", "HEAD", "")
	if err != nil {
		t.Fatalf("GetChangedFiles failed: %v", err)
	}
	byPath := make(map[string]GitFile, len(files))
	for _, f := range files {
		byPath[f.Path] = f
	}

	renamed, ok := byPath[renamedName]
	if !ok || renamed.OldPath != "old name.txt" || renamed.IsBinary {
		t.Fatalf("unexpected renamed text entry: %+v (found=%v)", renamed, ok)
	}
	binRenamed, ok := byPath["bin_new.dat"]
	if !ok || binRenamed.OldPath != "bin_old.dat" || !binRenamed.IsBinary {
		t.Fatalf("unexpected renamed binary entry: %+v (found=%v)", binRenamed, ok)
	}
	added, ok := byPath["added.txt"]
	if !ok || !IsNullOID(added.OldOID) || IsNullOID(added.NewOID) {
		t.Fatalf("unexpected added entry: %+v (found=%v)", added, ok)
	}
	kept, ok := byPath["keep.txt"]
	if !ok || kept.OldOID == "" || kept.NewOID == "" || kept.OldOID == kept.NewOID {
		t.Fatalf("unexpected modified entry: %+v (found=%v)", kept, ok)
	}

	filtered, err := GetChangedFiles(tempDir, "HEAD~1", "HEAD", "keep.txt")
	if err != nil {
		t.Fatalf("GetChangedFiles with pathFilter failed: %v", err)
	}
	if len(filtered) != 1 || filtered[0].Path != "keep.txt" {
		t.Fatalf("expected only keep.txt from pathFilter, got %+v", filtered)
	}

	// Fetch by OID directly (including null OID for added file's old side).
	reqs := []BlobRequest{
		{Path: kept.Path, Revision: "HEAD~1", OID: kept.OldOID},
		{Path: kept.Path, Revision: "HEAD", OID: kept.NewOID},
		{Path: added.Path, Revision: "HEAD~1", OID: added.OldOID},
		{Path: added.Path, Revision: "HEAD", OID: added.NewOID},
	}
	batch, err := GetBatchContent(tempDir, reqs)
	if err != nil {
		t.Fatalf("GetBatchContent by OID failed: %v", err)
	}
	if string(batch[reqs[0]]) != "v1\n" || string(batch[reqs[1]]) != "v2\n" {
		t.Errorf("unexpected keep.txt blobs: old=%q new=%q", string(batch[reqs[0]]), string(batch[reqs[1]]))
	}
	if batch[reqs[2]] != nil || string(batch[reqs[3]]) != "new\n" {
		t.Errorf("unexpected added.txt blobs: old=%v new=%q", batch[reqs[2]], string(batch[reqs[3]]))
	}

	// Single-ref working tree diff should report null NewOID and read working tree from disk.
	if err := os.WriteFile(filepath.Join(tempDir, "keep.txt"), []byte("v3-worktree\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wtFiles, err := GetChangedFiles(tempDir, "HEAD", "", "")
	if err != nil {
		t.Fatalf("GetChangedFiles(HEAD, '') failed: %v", err)
	}
	if len(wtFiles) != 1 || wtFiles[0].Path != "keep.txt" || IsNullOID(wtFiles[0].OldOID) || !IsNullOID(wtFiles[0].NewOID) {
		t.Fatalf("unexpected worktree diff entry: %+v", wtFiles)
	}
	wtReqs := []BlobRequest{
		{Path: wtFiles[0].Path, Revision: "HEAD", OID: wtFiles[0].OldOID},
		{Path: wtFiles[0].Path, Revision: "", OID: wtFiles[0].NewOID},
	}
	wtBatch, err := GetBatchContent(tempDir, wtReqs)
	if err != nil {
		t.Fatalf("GetBatchContent worktree failed: %v", err)
	}
	if string(wtBatch[wtReqs[0]]) != "v2\n" || string(wtBatch[wtReqs[1]]) != "v3-worktree\n" {
		t.Errorf("unexpected worktree blobs: old=%q new=%q", string(wtBatch[wtReqs[0]]), string(wtBatch[wtReqs[1]]))
	}

	// Subdirectory calls with diff.relative=true should still resolve OIDs and worktree files cleanly.
	execGit("config", "diff.relative", "true")
	subDir := filepath.Join(tempDir, "sub")
	if err := os.MkdirAll(subDir, 0o755); err != nil {
		t.Fatal(err)
	}
	subFiles, err := GetChangedFiles(subDir, "HEAD~1", "HEAD", "")
	if err != nil {
		t.Fatalf("GetChangedFiles from subdir failed: %v", err)
	}
	if len(subFiles) != 4 {
		t.Fatalf("expected 4 repo-root files from subdir with diff.relative=true, got %d: %+v", len(subFiles), subFiles)
	}
	subWtFiles, err := GetChangedFiles(subDir, "HEAD", "", "")
	if err != nil {
		t.Fatalf("GetChangedFiles(HEAD, '') from subdir failed: %v", err)
	}
	subWtReqs := []BlobRequest{
		{Path: subWtFiles[0].Path, Revision: "HEAD", OID: subWtFiles[0].OldOID},
		{Path: subWtFiles[0].Path, Revision: "", OID: subWtFiles[0].NewOID},
	}
	subWtBatch, err := GetBatchContent(subDir, subWtReqs)
	if err != nil {
		t.Fatalf("GetBatchContent worktree from subdir failed: %v", err)
	}
	if string(subWtBatch[subWtReqs[0]]) != "v2\n" || string(subWtBatch[subWtReqs[1]]) != "v3-worktree\n" {
		t.Errorf("unexpected subdir worktree blobs: old=%q new=%q", string(subWtBatch[subWtReqs[0]]), string(subWtBatch[subWtReqs[1]]))
	}

	if _, err := GetChangedFiles(tempDir, "--output=/dev/null", "HEAD", ""); err == nil {
		t.Errorf("expected GetChangedFiles to reject flag-like revision arg")
	}
	if _, err := GetBatchContent(tempDir, []BlobRequest{{Path: "keep.txt", Revision: "HEAD", OID: "abc\ndef"}}); err == nil {
		t.Errorf("expected GetBatchContent to reject OID containing newline")
	}
}

func TestParseRawNumstatZ_SubmoduleAndSpecialNames(t *testing.T) {
	if got := parseRawNumstatZ(nil); got != nil {
		t.Fatalf("expected nil for empty input, got %+v", got)
	}
	raw := ":100644 100644 aaa bbb M\x00:colon.txt\x00" +
		":160000 160000 111 222 M\x00submod\x00" +
		":100644 100644 ccc ddd C100\x00src.txt\x00new \"name\".txt\x00" +
		"1\t1\t:colon.txt\x00" +
		"1\t1\tsubmod\x00" +
		"0\t0\t\x00src.txt\x00new \"name\".txt\x00"
	files := parseRawNumstatZ([]byte(raw))
	if len(files) != 3 {
		t.Fatalf("expected 3 files, got %d: %+v", len(files), files)
	}
	if files[0].Path != ":colon.txt" || files[0].OldOID != "aaa" || files[0].NewOID != "bbb" {
		t.Errorf("unexpected colon file: %+v", files[0])
	}
	if files[1].Path != "submod" || files[1].OldOID != "" || files[1].NewOID != "" {
		t.Errorf("expected empty OIDs for submodule, got %+v", files[1])
	}
	if files[2].OldPath != "src.txt" || files[2].Path != "new \"name\".txt" || files[2].OldOID != "ccc" || files[2].NewOID != "ddd" {
		t.Errorf("unexpected copied file: %+v", files[2])
	}
}

func TestIsTrackedFile(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get current working directory: %v", err)
	}

	// git.go is a tracked file in this package directory
	if !IsTrackedFile(cwd, "git.go") {
		t.Errorf("expected git.go to be tracked")
	}

	// Nonexistent file is not tracked
	if IsTrackedFile(cwd, "nonexistent_file_123456789.go") {
		t.Errorf("expected nonexistent file to NOT be tracked")
	}

	// Empty string
	if IsTrackedFile(cwd, "") {
		t.Errorf("expected empty string to NOT be tracked")
	}
}

func TestGetContent_Textconv(t *testing.T) {
	tempDir := t.TempDir()

	if _, err := RunGit(tempDir, "init", "-b", "main"); err != nil {
		t.Fatalf("git init failed: %v", err)
	}
	if _, err := RunGit(tempDir, "-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "--allow-empty", "-m", "init"); err != nil {
		t.Fatalf("initial commit failed: %v", err)
	}

	// Build a lightweight standalone textconv converter binary.
	// It reads the file passed in os.Args[1] and outputs "CONVERTED: " + content.
	helperSrc := filepath.Join(tempDir, "conv_main.go")
	helperExe := filepath.Join(tempDir, "conv")
	if runtime.GOOS == "windows" {
		helperExe += ".exe"
	}

	const helperCode = `package main

import (
	"fmt"
	"os"
)

func main() {
	if len(os.Args) < 2 {
		return
	}
	data, err := os.ReadFile(os.Args[1])
	if err != nil {
		os.Exit(1)
	}
	fmt.Print("CONVERTED: " + string(data))
}
`
	if err := os.WriteFile(helperSrc, []byte(helperCode), 0o644); err != nil {
		t.Fatalf("write helper src failed: %v", err)
	}

	goBin, err := exec.LookPath("go")
	if err != nil {
		goBin = "go"
	}

	buildCmd := exec.Command(goBin, "build", "-o", helperExe, helperSrc)
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("failed to compile textconv helper: %v, output: %s", err, string(out))
	}

	// Configure .gitattributes and diff.customconv.textconv in the test repository
	gitattrPath := filepath.Join(tempDir, ".gitattributes")
	if err := os.WriteFile(gitattrPath, []byte("*.custom diff=customconv\n"), 0o644); err != nil {
		t.Fatalf("write .gitattributes failed: %v", err)
	}

	convCmd := filepath.ToSlash(helperExe)
	if _, err := RunGit(tempDir, "config", "diff.customconv.textconv", convCmd); err != nil {
		t.Fatalf("git config diff.customconv.textconv failed: %v", err)
	}

	// Create and commit test file
	filePath := "sample.custom"
	rawContent := "raw file content"
	fullPath := filepath.Join(tempDir, filePath)
	if err := os.WriteFile(fullPath, []byte(rawContent), 0o644); err != nil {
		t.Fatalf("write sample file failed: %v", err)
	}

	if _, err := RunGit(tempDir, "add", ".gitattributes", filePath); err != nil {
		t.Fatalf("git add failed: %v", err)
	}
	if _, err := RunGit(tempDir, "-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "-m", "add custom file"); err != nil {
		t.Fatalf("git commit failed: %v", err)
	}

	// 1. Test revision HEAD with textconv enabled: should invoke Git's textconv filter
	dataHead, err := GetContent(tempDir, filePath, "HEAD", true)
	if err != nil {
		t.Fatalf("GetContent(HEAD, true) failed: %v", err)
	}
	expectedConverted := "CONVERTED: " + rawContent
	if string(dataHead) != expectedConverted {
		t.Errorf("GetContent(HEAD, true) = %q, want %q", string(dataHead), expectedConverted)
	}

	// Modify working tree on disk to verify working tree reads current disk state
	modifiedContent := "modified on disk"
	if err := os.WriteFile(fullPath, []byte(modifiedContent), 0o644); err != nil {
		t.Fatalf("write modified file failed: %v", err)
	}

	// 2. Test working tree on disk with textconv enabled: should invoke working tree textconv filter
	dataWork, err := GetContent(tempDir, filePath, "", true)
	if err != nil {
		t.Fatalf("GetContent(worktree, true) failed: %v", err)
	}
	expectedWorkConverted := "CONVERTED: " + modifiedContent
	if string(dataWork) != expectedWorkConverted {
		t.Errorf("GetContent(worktree, true) = %q, want %q", string(dataWork), expectedWorkConverted)
	}

	// 3. Test without textconv: should return raw unconverted content from disk
	dataRaw, err := GetContent(tempDir, filePath, "", false)
	if err != nil {
		t.Fatalf("GetContent(worktree, false) failed: %v", err)
	}
	if string(dataRaw) != modifiedContent {
		t.Errorf("GetContent(worktree, false) = %q, want %q", string(dataRaw), modifiedContent)
	}
}

func TestListRefs(t *testing.T) {
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatalf("failed to get current working directory: %v", err)
	}

	refs, err := ListRefs(cwd, "")
	if err != nil {
		t.Fatalf("ListRefs failed: %v", err)
	}

	if len(refs) == 0 {
		t.Fatal("expected non-empty refs list in git repository")
	}

	// HEAD should be present when no prefix is given
	var foundHead bool
	for _, ref := range refs {
		if ref == "HEAD" {
			foundHead = true
			break
		}
	}
	if !foundHead {
		t.Error("expected 'HEAD' to be in ListRefs result")
	}

	headRefs, err := ListRefs(cwd, "HEAD")
	if err != nil {
		t.Fatalf("ListRefs(cwd, 'HEAD') failed: %v", err)
	}
	if !slices.Contains(headRefs, "HEAD") {
		t.Errorf("expected 'HEAD' in filtered refs, got: %v", headRefs)
	}

	noneRefs, err := ListRefs(cwd, "nonexistent_ref_prefix_xyz123")
	if err != nil {
		t.Fatalf("ListRefs with nonexistent prefix failed: %v", err)
	}
	if len(noneRefs) != 0 {
		t.Errorf("expected empty refs for nonexistent prefix, got: %v", noneRefs)
	}

	// Non-git directory should return error
	tempDir, err := os.MkdirTemp("", "not-git-refs")
	if err != nil {
		t.Fatalf("failed to create temp dir: %v", err)
	}
	defer func() { _ = os.RemoveAll(tempDir) }()

	_, err = ListRefs(tempDir, "")
	if err == nil {
		t.Error("expected error calling ListRefs in non-git directory")
	}
}

func TestGetStatus_StagedBinary(t *testing.T) {
	tempDir := t.TempDir()
	if _, err := RunGit(tempDir, "init", "-b", "main"); err != nil {
		t.Fatalf("git init failed: %v", err)
	}
	if _, err := RunGit(tempDir, "-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "--allow-empty", "-m", "init"); err != nil {
		t.Fatalf("initial commit failed: %v", err)
	}

	binPath := filepath.Join(tempDir, "sample.bin")
	if err := os.WriteFile(binPath, []byte{0x00, 0x01, 0x02, 0x03}, 0o644); err != nil {
		t.Fatalf("write binary file failed: %v", err)
	}

	if _, err := RunGit(tempDir, "add", "sample.bin"); err != nil {
		t.Fatalf("git add failed: %v", err)
	}

	files, err := GetStatus(tempDir, "")
	if err != nil {
		t.Fatalf("GetStatus failed: %v", err)
	}

	if len(files) != 1 {
		t.Fatalf("expected 1 file, got %d", len(files))
	}

	if !files[0].IsBinary {
		t.Errorf("expected staged binary file to have IsBinary=true, got false")
	}
}

func TestGetBatchContent(t *testing.T) {
	tempDir := t.TempDir()
	if _, err := RunGit(tempDir, "init", "-b", "main"); err != nil {
		t.Fatalf("git init failed: %v", err)
	}
	if _, err := RunGit(tempDir, "-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "--allow-empty", "-m", "init"); err != nil {
		t.Fatalf("initial commit failed: %v", err)
	}

	filePath := filepath.Join(tempDir, "hello.txt")
	if err := os.WriteFile(filePath, []byte("committed content\n"), 0o644); err != nil {
		t.Fatalf("write file failed: %v", err)
	}
	if _, err := RunGit(tempDir, "add", "hello.txt"); err != nil {
		t.Fatalf("git add failed: %v", err)
	}
	if _, err := RunGit(tempDir, "-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "-m", "add hello"); err != nil {
		t.Fatalf("commit failed: %v", err)
	}

	if err := os.WriteFile(filePath, []byte("disk content\n"), 0o644); err != nil {
		t.Fatalf("modify file failed: %v", err)
	}

	subDir := filepath.Join(tempDir, "subdir")
	if err := os.Mkdir(subDir, 0o755); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}

	reqs := []BlobRequest{
		{Path: "hello.txt", Revision: "HEAD"},
		{Path: "hello.txt", Revision: ""},
		{Path: "missing.txt", Revision: "HEAD"},
		{Path: "subdir", Revision: ""},
	}

	batch, err := GetBatchContent(tempDir, reqs)
	if err != nil {
		t.Fatalf("GetBatchContent failed: %v", err)
	}

	if string(batch[BlobRequest{Path: "hello.txt", Revision: "HEAD"}]) != "committed content\n" {
		t.Errorf("expected committed content, got %q", string(batch[BlobRequest{Path: "hello.txt", Revision: "HEAD"}]))
	}
	if string(batch[BlobRequest{Path: "hello.txt", Revision: ""}]) != "disk content\n" {
		t.Errorf("expected disk content, got %q", string(batch[BlobRequest{Path: "hello.txt", Revision: ""}]))
	}
	if batch[BlobRequest{Path: "missing.txt", Revision: "HEAD"}] != nil {
		t.Errorf("expected nil for missing file, got %q", string(batch[BlobRequest{Path: "missing.txt", Revision: "HEAD"}]))
	}
	if batch[BlobRequest{Path: "subdir", Revision: ""}] != nil {
		t.Errorf("expected nil for directory, got %q", string(batch[BlobRequest{Path: "subdir", Revision: ""}]))
	}
}

func TestMetadataCaching(t *testing.T) {
	tempDir := t.TempDir()
	ClearCache()

	if IsGitRepository(tempDir) {
		t.Errorf("expected not a git repo")
	}

	// Subsequent check verifies retrieval from cache without re-querying git.
	if IsGitRepository(tempDir) {
		t.Errorf("expected cached not a git repo")
	}

	ClearCache()
}

func TestIsNullOID(t *testing.T) {
	if !IsNullOID("0000000000000000000000000000000000000000") {
		t.Errorf("expected 40-zero string to be null OID")
	}
	if !IsNullOID("0000000000000000000000000000000000000000000000000000000000000000") {
		t.Errorf("expected 64-zero string to be null OID")
	}
	if IsNullOID("") {
		t.Errorf("expected empty string not to be null OID")
	}
	if IsNullOID("0000000000000000000000000000000000000001") {
		t.Errorf("expected non-zero string not to be null OID")
	}
	if IsNullOID("main") {
		t.Errorf("expected branch name not to be null OID")
	}
}

func TestIsValidRevision(t *testing.T) {
	ClearCache()
	defer ClearCache()

	tempDir := t.TempDir()
	if _, err := RunGit(tempDir, "init", "-b", "main"); err != nil {
		t.Fatalf("git init failed: %v", err)
	}
	testFile := filepath.Join(tempDir, "hello.txt")
	if err := os.WriteFile(testFile, []byte("hello world\n"), 0o644); err != nil {
		t.Fatalf("write test file failed: %v", err)
	}
	if _, err := RunGit(tempDir, "add", "hello.txt"); err != nil {
		t.Fatalf("git add failed: %v", err)
	}
	if _, err := RunGit(tempDir, "-c", "commit.gpgsign=false", "-c", "user.email=t@test.com", "-c", "user.name=test", "commit", "-m", "init"); err != nil {
		t.Fatalf("initial commit failed: %v", err)
	}

	if !IsValidRevision(tempDir, "HEAD") {
		t.Errorf("expected HEAD to be valid revision")
	}
	if !IsValidRevision(tempDir, "main") {
		t.Errorf("expected main to be valid revision")
	}
	if !IsValidRevision(tempDir, "HEAD:hello.txt") {
		t.Errorf("expected HEAD:hello.txt blob ref to be valid revision")
	}
	if IsValidRevision(tempDir, "HEAD:nonexistent.txt") {
		t.Errorf("expected HEAD:nonexistent.txt to not be valid revision")
	}
	if IsValidRevision(tempDir, "") {
		t.Errorf("expected empty string to not be valid revision")
	}
	if IsValidRevision(tempDir, "0000000000000000000000000000000000000000") {
		t.Errorf("expected 40-zero null hash to not be valid revision")
	}
	if IsValidRevision(tempDir, "nonexistent-branch-xyz") {
		t.Errorf("expected nonexistent branch to not be valid revision")
	}
}

func TestFindRepoRoot(t *testing.T) {
	tempDir := t.TempDir()
	if _, err := RunGit(tempDir, "init", "-b", "main"); err != nil {
		t.Fatalf("git init failed: %v", err)
	}

	// 1. Root directory itself
	got := FindRepoRoot(tempDir)
	// Resolve symlinks if any on macOS (/var vs /private/var)
	evalTemp, _ := filepath.EvalSymlinks(tempDir)
	evalGot, _ := filepath.EvalSymlinks(got)
	if evalGot != evalTemp {
		t.Errorf("FindRepoRoot(%q) = %q, want %q", tempDir, evalGot, evalTemp)
	}

	// 2. Nested subdirectories
	deepDir := filepath.Join(tempDir, "a", "b", "c")
	if err := os.MkdirAll(deepDir, 0o755); err != nil {
		t.Fatal(err)
	}
	gotDeep := FindRepoRoot(deepDir)
	evalGotDeep, _ := filepath.EvalSymlinks(gotDeep)
	if evalGotDeep != evalTemp {
		t.Errorf("FindRepoRoot(%q) = %q, want %q", deepDir, evalGotDeep, evalTemp)
	}

	// 3. Worktree / submodule simulated with a .git file
	wtDir := t.TempDir()
	gitFile := filepath.Join(wtDir, ".git")
	if err := os.WriteFile(gitFile, []byte("gitdir: /path/to/somewhere\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gotWt := FindRepoRoot(wtDir)
	evalWt, _ := filepath.EvalSymlinks(wtDir)
	evalGotWt, _ := filepath.EvalSymlinks(gotWt)
	if evalGotWt != evalWt {
		t.Errorf("FindRepoRoot(.git file) = %q, want %q", evalGotWt, evalWt)
	}

	// 4. Non-git directory
	notGit := t.TempDir()
	if got := FindRepoRoot(notGit); got != "" {
		t.Errorf("FindRepoRoot(notGit) = %q, want empty string", got)
	}
}

func TestCheckDiffAttr(t *testing.T) {
	ClearCache()
	defer ClearCache()

	t.Run("OutsideGitRepo", func(t *testing.T) {
		nonGit := t.TempDir()
		attrs := CheckDiffAttr(nonGit, "file.txt")
		if len(attrs) != 0 {
			t.Errorf("expected empty map outside git repo, got: %v", attrs)
		}
	})

	t.Run("GitAttributesParsingAndCaching", func(t *testing.T) {
		tempDir := t.TempDir()
		if _, err := RunGit(tempDir, "init", "-b", "main"); err != nil {
			t.Fatalf("git init failed: %v", err)
		}

		gitattrs := `*.min.js -diff
*.bin diff
*.pdf diff=pdfconv
*.png binary
`
		if err := os.WriteFile(filepath.Join(tempDir, ".gitattributes"), []byte(gitattrs), 0o644); err != nil {
			t.Fatalf("failed to write .gitattributes: %v", err)
		}

		paths := []string{
			"bundle.min.js",
			"data.bin",
			"manual.pdf",
			"logo.png",
			"code.go",
			"/dev/null",
			"",
		}

		attrs := CheckDiffAttr(tempDir, paths...)

		if got := attrs["bundle.min.js"]; got.Attr != DiffAttrBinary {
			t.Errorf("expected bundle.min.js to have DiffAttrBinary, got: %v", got)
		}

		if got := attrs["data.bin"]; got.Attr != DiffAttrText {
			t.Errorf("expected data.bin to have DiffAttrText, got: %v", got)
		}

		if got := attrs["manual.pdf"]; got.Driver != "pdfconv" || got.Attr != DiffAttrUnspecified {
			t.Errorf("expected manual.pdf to have Driver='pdfconv' and DiffAttrUnspecified, got: %v", got)
		}

		if got := attrs["logo.png"]; got.Attr != DiffAttrBinary {
			t.Errorf("expected logo.png to have DiffAttrBinary, got: %v", got)
		}

		if got := attrs["code.go"]; got.Attr != DiffAttrUnspecified || got.Driver != "" {
			t.Errorf("expected code.go to have DiffAttrUnspecified, got: %v", got)
		}

		// Subsequent calls should hit cache and match.
		cachedAttrs := CheckDiffAttr(tempDir, "bundle.min.js", "logo.png")
		if cachedAttrs["bundle.min.js"].Attr != DiffAttrBinary || cachedAttrs["logo.png"].Attr != DiffAttrBinary {
			t.Errorf("cached result mismatch: %v", cachedAttrs)
		}
	})
}
