package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"html/template"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

const (
	defaultHeroWidth        = 120
	defaultHeroUnifiedWidth = 120
	defaultDocDiffWidth     = 120
)

type diffBlockSpec struct {
	OldPath string
	NewPath string
	Before  string
	After   string
	Ext     string
	Format  string
	Width   int
	Cmd     string
	KeepSBS bool
}

func isDiffmFence(info string) bool {
	return info == "diffm" || strings.HasPrefix(info, "diffm ") || strings.HasPrefix(info, "diffm\t")
}

type landingExample struct {
	Title           string
	Description     string
	GitDiffCommand  string
	GitDiffHTML     template.HTML
	Command         string
	UnifiedCommand  string
	DiffHTML        template.HTML
	DiffUnifiedHTML template.HTML
}

func renderLandingExamples(absIn string, opts buildOptions) ([]landingExample, error) {
	landingDir := filepath.Join(absIn, "testdata", "landing")
	if _, err := os.Stat(landingDir); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	bin, err := resolveDiffmBinary(absIn, opts.DiffmBin)
	if err != nil {
		return nil, err
	}

	defs := []struct {
		dir        string
		old        string
		new        string
		title      string
		desc       string
		compareGit bool
	}{
		{
			dir:        "move-edit",
			old:        "before.ts",
			new:        "after.ts",
			title:      "Moved and edited in one pass",
			desc:       "git diff treats the reordered lines as disconnected deletions and additions. diffm tracks the coupon guard moving up in cyan, while subtotal switches to cart.subtotal and \"10%\" updates to \"15%\" in yellow.",
			compareGit: true,
		},
		{
			dir:        "swap",
			old:        "before.rs",
			new:        "after.rs",
			title:      "2-color move tracking",
			desc:       "git diff turns the moved loop and hoisted tenant lookup into disconnected red deletions and green additions. diffm tracks the for loop moving down in cyan while highlighting let tenant hoisting out of the loop in magenta.",
			compareGit: true,
		},
		{
			dir:   "comments-strings",
			old:   "before.py",
			new:   "after.py",
			title: "Word-level comments and strings",
			desc:  "Only the edited words inside comments and string literals light up, instead of flagging the entire line.",
		},
	}

	examples := make([]landingExample, 0, len(defs))
	for _, d := range defs {
		exDir := filepath.Join(landingDir, d.dir)
		if err := verifyASTDiff(bin, exDir, d.old, d.new); err != nil {
			return nil, fmt.Errorf("verify landing example %s: %w", d.dir, err)
		}
		sbs, err := runDiffmHTMLInDir(bin, exDir, d.old, d.new, "side-by-side", defaultDocDiffWidth)
		if err != nil {
			return nil, fmt.Errorf("render landing example %s: %w", d.dir, err)
		}
		uni, err := runDiffmHTMLInDir(bin, exDir, d.old, d.new, "unified", defaultHeroUnifiedWidth)
		if err != nil {
			return nil, fmt.Errorf("render unified landing example %s: %w", d.dir, err)
		}
		ex := landingExample{
			Title:           d.title,
			Description:     d.desc,
			Command:         "diffm " + d.old + " " + d.new,
			UnifiedCommand:  "diffm -u " + d.old + " " + d.new,
			DiffHTML:        template.HTML(sbs),
			DiffUnifiedHTML: template.HTML(uni),
		}
		if d.compareGit {
			gitHTML, err := runGitDiffHTMLInDir(exDir, d.old, d.new)
			if err != nil {
				return nil, fmt.Errorf("render git diff for %s: %w", d.dir, err)
			}
			ex.GitDiffCommand = "git diff --no-index " + d.old + " " + d.new
			ex.GitDiffHTML = template.HTML(gitHTML)
		}
		examples = append(examples, ex)
	}
	return examples, nil
}

func renderGitPagerExample(absIn string, opts buildOptions) (*landingExample, error) {
	landingDir := filepath.Join(absIn, "testdata", "landing")
	if _, err := os.Stat(landingDir); errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}

	bin, err := resolveDiffmBinary(absIn, opts.DiffmBin)
	if err != nil {
		return nil, err
	}

	tmpDir, err := os.MkdirTemp("", "diffm-git-pager-*")
	if err != nil {
		return nil, fmt.Errorf("create temp git repo: %w", err)
	}
	defer func() { _ = os.RemoveAll(tmpDir) }()

	gitEnv := append(cleanDiffmEnv(defaultDocDiffWidth),
		"GIT_CONFIG_GLOBAL=/dev/null",
		"GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=Harsh Kapse",
		"GIT_AUTHOR_EMAIL=harshkapse.dev@gmail.com",
		"GIT_COMMITTER_NAME=Harsh Kapse",
		"GIT_COMMITTER_EMAIL=harshkapse.dev@gmail.com",
		"GIT_AUTHOR_DATE=2026-12-07T13:45:00+05:30",
		"GIT_COMMITTER_DATE=2026-12-07T13:45:00+05:30",
	)

	runGit := func(args ...string) ([]byte, error) {
		c := exec.Command("git", args...)
		c.Dir = tmpDir
		c.Env = gitEnv
		var out, errBuf bytes.Buffer
		c.Stdout = &out
		c.Stderr = &errBuf
		if err := c.Run(); err != nil {
			return nil, fmt.Errorf("git %s: %w (%s)", strings.Join(args, " "), err, strings.TrimSpace(errBuf.String()))
		}
		return out.Bytes(), nil
	}

	if _, err := runGit("init", "-q"); err != nil {
		return nil, err
	}
	filePath := filepath.Join(tmpDir, "handler.go")
	v1 := `package api

func HandleJob(w http.ResponseWriter, r *http.Request) {
	body, err := readBody(r.Body, 1<<20)
	if err != nil {
		http.Error(w, "invalid request payload", 400)
		return
	}
	var job JobPayload
	if err := json.Unmarshal(body, &job); err != nil {
		http.Error(w, "malformed json payload", 400)
		return
	}
	if !verifyToken(r.Header.Get("X-API-Key")) {
		metrics.Incr("auth.rejected", r.RemoteAddr)
		http.Error(w, "unauthorized request", 401)
		return
	}
	enqueueJob(r.Context(), job)
}
`
	if err := os.WriteFile(filePath, []byte(v1), 0o600); err != nil {
		return nil, err
	}
	if _, err := runGit("add", "handler.go"); err != nil {
		return nil, err
	}
	if _, err := runGit("commit", "-q", "-m", "api: initial job webhook handler"); err != nil {
		return nil, err
	}

	v2 := `package api

func HandleJob(w http.ResponseWriter, r *http.Request) {
	if !verifyToken(r.Header.Get("X-API-Key")) {
		metrics.Incr("auth.rejected", r.RemoteAddr)
		http.Error(w, "forbidden: invalid key", 403)
		return
	}
	body, err := readBody(r.Body, 2<<20)
	if err != nil {
		http.Error(w, "invalid request payload", 400)
		return
	}
	var job JobPayload
	if err := json.Unmarshal(body, &job); err != nil {
		http.Error(w, "malformed json payload", 400)
		return
	}
	enqueueJob(r.Context(), job)
}
`
	if err := os.WriteFile(filePath, []byte(v2), 0o600); err != nil {
		return nil, err
	}
	if _, err := runGit("add", "handler.go"); err != nil {
		return nil, err
	}
	if _, err := runGit("commit", "-q", "-m", "api: hoist token check before body read"); err != nil {
		return nil, err
	}

	patchStream, err := runGit("-c", "color.ui=always", "log", "-p", "-n", "1")
	if err != nil {
		return nil, err
	}

	runPager := func(format string, width int) (string, error) {
		c := exec.Command(bin, "-f", format, "--color=always")
		c.Dir = tmpDir
		c.Env = append(cleanDiffmEnv(width), "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_NOSYSTEM=1")
		c.Stdin = bytes.NewReader(patchStream)
		var out, errBuf bytes.Buffer
		c.Stdout = &out
		c.Stderr = &errBuf
		if err := c.Run(); err != nil {
			return "", fmt.Errorf("diffm stream (%s): %w (%s)", format, err, strings.TrimSpace(errBuf.String()))
		}
		return ansiToHTML(strings.TrimRight(out.String(), "\n")), nil
	}

	sbs, err := runPager("side-by-side", defaultDocDiffWidth)
	if err != nil {
		return nil, err
	}
	uni, err := runPager("unified", defaultHeroUnifiedWidth)
	if err != nil {
		return nil, err
	}

	return &landingExample{
		Title:           "Works with Git as pager",
		Description:     "Set diffm as your Git pager (or pipe git log -p | diffm) to keep commit metadata intact while replacing plain patch hunks with AST diffs.",
		Command:         "git log -p -n 1",
		UnifiedCommand:  "git log -p -n 1",
		DiffHTML:        template.HTML(sbs),
		DiffUnifiedHTML: template.HTML(uni),
	}, nil
}

func renderHeroDiffWithFormat(absIn string, opts buildOptions, format string, width int) (template.HTML, error) {
	heroDir := filepath.Join(absIn, "testdata", "hero")
	oldPath := filepath.Join(heroDir, "before.go")
	newPath := filepath.Join(heroDir, "after.go")
	if _, err := os.Stat(oldPath); errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if _, err := os.Stat(newPath); err != nil {
		return "", fmt.Errorf("hero diff pair incomplete: %w", err)
	}

	bin, err := resolveDiffmBinary(absIn, opts.DiffmBin)
	if err != nil {
		return "", err
	}

	if err := verifyASTDiff(bin, heroDir, "before.go", "after.go"); err != nil {
		return "", err
	}

	out, err := runDiffmHTMLInDir(bin, heroDir, "before.go", "after.go", format, width)
	if err != nil {
		return "", err
	}
	return template.HTML(out), nil
}

func renderDiffmBlock(absIn string, opts buildOptions, info, body string) (string, error) {
	spec, err := parseDiffmBlock(info, body)
	if err != nil {
		return "", err
	}

	bin, err := resolveDiffmBinary(absIn, opts.DiffmBin)
	if err != nil {
		return "", err
	}

	oldPath, newPath, cleanup, err := prepareDiffmInputs(absIn, spec)
	if err != nil {
		return "", err
	}
	defer cleanup()

	if err := verifyASTDiff(bin, "", oldPath, newPath); err != nil {
		return "", err
	}

	diffHTML, err := runDiffmHTMLInDir(bin, "", oldPath, newPath, spec.Format, spec.Width)
	if err != nil {
		return "", err
	}

	cmdLabel := spec.Cmd
	if cmdLabel == "" {
		flagPart := ""
		if spec.Format == "unified" {
			flagPart = "-u "
		}
		cmdLabel = "diffm " + flagPart + filepath.Base(oldPath) + " " + filepath.Base(newPath)
	}

	writeBlock := func(b *strings.Builder, extraClass, cmd, bodyHTML string) {
		b.WriteString(`<div class="diffm-block`)
		if extraClass != "" {
			b.WriteByte(' ')
			b.WriteString(extraClass)
		}
		b.WriteString(`" role="region" aria-label="Diff preview: `)
		b.WriteString(html.EscapeString(cmd))
		b.WriteString(`">`)
		b.WriteString(`<div class="diffm-cmd"><span class="diffm-prompt" aria-hidden="true">$</span> `)
		b.WriteString(html.EscapeString(cmd))
		b.WriteString(`</div>`)
		b.WriteString(`<pre class="diffm-pre"><code>`)
		b.WriteString(bodyHTML)
		b.WriteString(`</code></pre></div>` + "\n")
	}

	var b strings.Builder
	if spec.Format == "side-by-side" && !spec.KeepSBS {
		uniHTML, err := runDiffmHTMLInDir(bin, "", oldPath, newPath, "unified", defaultHeroUnifiedWidth)
		if err != nil {
			return "", err
		}
		uniCmd := "diffm -u " + filepath.Base(oldPath) + " " + filepath.Base(newPath)
		if spec.Cmd != "" {
			uniCmd = spec.Cmd
			for _, flag := range []string{"-f sbs", "-f side-by-side", "--format=sbs", "--format=side-by-side", "--format sbs", "--format side-by-side"} {
				if replaced, ok := strings.CutPrefix(uniCmd, "diffm "+flag+" "); ok {
					uniCmd = "diffm -u " + replaced
					break
				}
			}
			if uniCmd == spec.Cmd && strings.HasPrefix(uniCmd, "diffm ") && !strings.Contains(uniCmd, " -u") {
				uniCmd = "diffm -u " + strings.TrimPrefix(uniCmd, "diffm ")
			}
		}
		writeBlock(&b, "diffm-block-sbs", cmdLabel, diffHTML)
		writeBlock(&b, "diffm-block-unified", uniCmd, uniHTML)
		return b.String(), nil
	}

	writeBlock(&b, "", cmdLabel, diffHTML)
	return b.String(), nil
}

func prepareDiffmInputs(absIn string, spec diffBlockSpec) (oldPath, newPath string, cleanup func(), err error) {
	noop := func() {}
	if spec.Ext != "" {
		tmpDir, mkErr := os.MkdirTemp("", "diffm-manual-*")
		if mkErr != nil {
			return "", "", noop, fmt.Errorf("create temp dir for diffm block: %w", mkErr)
		}
		cleanup = func() { _ = os.RemoveAll(tmpDir) }
		oldPath = filepath.Join(tmpDir, "before."+spec.Ext)
		newPath = filepath.Join(tmpDir, "after."+spec.Ext)
		if wErr := os.WriteFile(oldPath, []byte(spec.Before), 0o600); wErr != nil {
			cleanup()
			return "", "", noop, fmt.Errorf("write inline before snippet: %w", wErr)
		}
		if wErr := os.WriteFile(newPath, []byte(spec.After), 0o600); wErr != nil {
			cleanup()
			return "", "", noop, fmt.Errorf("write inline after snippet: %w", wErr)
		}
		return oldPath, newPath, cleanup, nil
	}

	oldPath, err = resolveManualPath(absIn, spec.OldPath)
	if err != nil {
		return "", "", noop, fmt.Errorf("invalid old path: %w", err)
	}
	newPath, err = resolveManualPath(absIn, spec.NewPath)
	if err != nil {
		return "", "", noop, fmt.Errorf("invalid new path: %w", err)
	}
	return oldPath, newPath, noop, nil
}

func resolveManualPath(absIn, rel string) (string, error) {
	if filepath.IsAbs(rel) {
		return "", fmt.Errorf("path %q must be relative to manual directory", rel)
	}
	joined := filepath.Clean(filepath.Join(absIn, filepath.FromSlash(rel)))
	check, err := filepath.Rel(absIn, joined)
	if err != nil || check == "." || strings.HasPrefix(check, "..") {
		return "", fmt.Errorf("path %q escapes manual directory", rel)
	}
	return joined, nil
}

func parseDiffmBlock(info, body string) (diffBlockSpec, error) {
	spec := diffBlockSpec{
		Format: "side-by-side",
		Width:  defaultDocDiffWidth,
	}

	attrs := parseFenceAttrs(info)
	for k, v := range attrs {
		if err := applyDiffmAttr(&spec, k, v); err != nil {
			return diffBlockSpec{}, err
		}
	}

	normalized := strings.ReplaceAll(body, "\r\n", "\n")
	if before, after, ok := splitInlineDiff(normalized); ok {
		if spec.Ext == "" {
			return diffBlockSpec{}, errors.New("inline diffm block requires lang=<ext> (for example ```diffm lang=go)")
		}
		spec.Before = before
		spec.After = after
		return spec, nil
	}

	for _, line := range strings.Split(normalized, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		k, v, ok := strings.Cut(trimmed, ":")
		if !ok {
			return diffBlockSpec{}, fmt.Errorf("invalid diffm block line %q (expected key: value or === separator)", trimmed)
		}
		if err := applyDiffmAttr(&spec, strings.TrimSpace(k), strings.TrimSpace(v)); err != nil {
			return diffBlockSpec{}, err
		}
	}

	if spec.OldPath == "" || spec.NewPath == "" {
		return diffBlockSpec{}, errors.New("diffm block requires old and new paths (or inline snippets separated by ===)")
	}
	return spec, nil
}

func applyDiffmAttr(spec *diffBlockSpec, k, v string) error {
	switch k {
	case "old":
		spec.OldPath = v
	case "new":
		spec.NewPath = v
	case "lang", "ext":
		ext := strings.TrimPrefix(strings.TrimSpace(v), ".")
		if ext == "" || strings.ContainsAny(ext, `/\ `) {
			return fmt.Errorf("invalid diffm lang %q", v)
		}
		spec.Ext = ext
	case "format":
		switch v {
		case "side-by-side", "unified":
			spec.Format = v
		default:
			return fmt.Errorf("unsupported diffm format %q (want side-by-side or unified)", v)
		}
	case "width":
		n, err := strconv.Atoi(v)
		if err != nil || n <= 0 {
			return fmt.Errorf("invalid diffm width %q", v)
		}
		spec.Width = n
	case "cmd":
		spec.Cmd = v
	case "keep-sbs":
		b, err := strconv.ParseBool(v)
		if err != nil {
			return fmt.Errorf("invalid diffm keep-sbs %q", v)
		}
		spec.KeepSBS = b
	default:
		return fmt.Errorf("unknown diffm attribute %q", k)
	}
	return nil
}

func splitInlineDiff(body string) (before, after string, ok bool) {
	lines := strings.Split(body, "\n")
	if i := slices.Index(lines, "==="); i >= 0 {
		return ensureTrailingNewline(strings.Join(lines[:i], "\n")),
			ensureTrailingNewline(strings.Join(lines[i+1:], "\n")),
			true
	}
	return "", "", false
}

func ensureTrailingNewline(s string) string {
	if s == "" || strings.HasSuffix(s, "\n") {
		return s
	}
	return s + "\n"
}

func parseFenceAttrs(info string) map[string]string {
	attrs := make(map[string]string)
	rest := strings.TrimSpace(strings.TrimPrefix(info, "diffm"))
	for rest != "" {
		eq := strings.IndexByte(rest, '=')
		if eq <= 0 {
			break
		}
		key := strings.TrimSpace(rest[:eq])
		rest = rest[eq+1:]
		var val string
		if len(rest) > 0 && (rest[0] == '"' || rest[0] == '\'') {
			quote := rest[0]
			end := strings.IndexByte(rest[1:], quote)
			if end >= 0 {
				val = rest[1 : 1+end]
				rest = strings.TrimSpace(rest[2+end:])
			} else {
				val = rest[1:]
				rest = ""
			}
		} else {
			sp := strings.IndexAny(rest, " \t")
			if sp >= 0 {
				val = rest[:sp]
				rest = strings.TrimSpace(rest[sp+1:])
			} else {
				val = rest
				rest = ""
			}
		}
		if key != "" {
			attrs[key] = val
		}
	}
	return attrs
}

// astDiffCheck is the minimal JSON envelope needed to detect a line-diff fallback.
type astDiffCheck struct {
	FallbackReason string `json:"fallback_reason"`
}

// verifyASTDiff ensures the example actually exercised AST diffing. A snippet
// that silently falls back to a line diff would make the rendered output
// disagree with the prose around it, so treat any fallback as a build error.
func verifyASTDiff(bin, dir, oldPath, newPath string) error {
	cmd := exec.Command(bin, "-f", "json", oldPath, newPath)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = cleanDiffmEnv(defaultDocDiffWidth)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("verify AST diff: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}

	var check astDiffCheck
	if err := json.Unmarshal(stdout.Bytes(), &check); err != nil {
		return fmt.Errorf("verify AST diff: decode JSON: %w", err)
	}
	if check.FallbackReason != "" {
		return fmt.Errorf(
			"diffm fell back to line diff (%s); the example must exercise AST diffing",
			check.FallbackReason,
		)
	}
	return nil
}

func runDiffmHTMLInDir(bin, dir, oldPath, newPath, format string, width int) (string, error) {
	cmd := exec.Command(bin, "-f", format, "--color=always", oldPath, newPath)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = cleanDiffmEnv(width)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("run diffm: %w (%s)", err, strings.TrimSpace(stderr.String()))
	}

	rendered := strings.TrimRight(stdout.String(), "\n")
	return ansiToHTML(rendered), nil
}

func runGitDiffHTMLInDir(dir, oldPath, newPath string) (string, error) {
	cmd := exec.Command("git", "-c", "color.diff=always", "diff", "--no-index", "--", oldPath, newPath)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = cleanDiffmEnv(defaultDocDiffWidth)

	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		var exitErr *exec.ExitError
		if !errors.As(err, &exitErr) || exitErr.ExitCode() != 1 {
			return "", fmt.Errorf("run git diff: %w (%s)", err, strings.TrimSpace(stderr.String()))
		}
	}

	raw := strings.TrimRight(stdout.String(), "\n")
	// Strip the 4-line git diff --no-index file header so the preview starts at @@.
	if idx := strings.Index(raw, "@@"); idx >= 0 {
		if lineStart := strings.LastIndex(raw[:idx], "\n"); lineStart >= 0 {
			raw = raw[lineStart+1:]
		} else {
			raw = raw[idx:]
		}
	}
	return ansiToHTML(raw), nil
}

func resolveDiffmBinary(absIn, explicit string) (string, error) {
	if explicit != "" {
		if filepath.IsAbs(explicit) {
			return explicit, nil
		}
		if _, err := os.Stat(explicit); err == nil {
			return filepath.Abs(explicit)
		}
		return filepath.Join(absIn, explicit), nil
	}

	exeName := "diffm"
	if runtime.GOOS == "windows" {
		exeName = "diffm.exe"
	}
	localBin := filepath.Join(filepath.Dir(absIn), exeName)
	if info, err := os.Stat(localBin); err == nil && !info.IsDir() {
		return localBin, nil
	}
	if pathBin, err := exec.LookPath("diffm"); err == nil {
		return pathBin, nil
	}
	return "", errors.New("diffm binary not found; run 'make build' or pass -diffm")
}

func cleanDiffmEnv(columns int) []string {
	var env []string
	for _, kv := range os.Environ() {
		k, _, ok := strings.Cut(kv, "=")
		if !ok {
			continue
		}
		if strings.HasPrefix(k, "DIFFM_") {
			continue
		}
		switch k {
		case "NO_COLOR", "CLICOLOR", "CLICOLOR_FORCE", "COLUMNS", "PAGER", "GIT_PAGER":
			continue
		}
		env = append(env, kv)
	}
	return append(env, "COLUMNS="+strconv.Itoa(columns))
}
