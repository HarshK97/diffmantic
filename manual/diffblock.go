package main

import (
	"bytes"
	"errors"
	"fmt"
	"html"
	"html/template"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

const (
	defaultHeroWidth        = 128
	defaultHeroUnifiedWidth = 72
	defaultDocDiffWidth     = 92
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
}

func isDiffmFence(info string) bool {
	return info == "diffm" || strings.HasPrefix(info, "diffm ") || strings.HasPrefix(info, "diffm\t")
}

func renderHeroDiff(absIn string, opts buildOptions) (template.HTML, error) {
	width := opts.HeroWidth
	if width <= 0 {
		width = defaultHeroWidth
	}
	return renderHeroDiffWithFormat(absIn, opts, "side-by-side", width)
}

func renderHeroDiffUnified(absIn string, opts buildOptions) (template.HTML, error) {
	return renderHeroDiffWithFormat(absIn, opts, "unified", defaultHeroUnifiedWidth)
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

	diffHTML, err := runDiffmHTML(bin, oldPath, newPath, spec.Format, spec.Width)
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

	var b strings.Builder
	b.WriteString(`<div class="diffm-block">`)
	b.WriteString(`<div class="diffm-cmd"><span class="diffm-prompt" aria-hidden="true">$</span> `)
	b.WriteString(html.EscapeString(cmdLabel))
	b.WriteString(`</div>`)
	b.WriteString(`<pre class="diffm-pre"><code>`)
	b.WriteString(diffHTML)
	b.WriteString(`</code></pre></div>` + "\n")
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
	default:
		return fmt.Errorf("unknown diffm attribute %q", k)
	}
	return nil
}

func splitInlineDiff(body string) (before, after string, ok bool) {
	lines := strings.Split(body, "\n")
	for i, line := range lines {
		if line == "===" {
			return ensureTrailingNewline(strings.Join(lines[:i], "\n")),
				ensureTrailingNewline(strings.Join(lines[i+1:], "\n")),
				true
		}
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

func runDiffmHTML(bin, oldPath, newPath, format string, width int) (string, error) {
	return runDiffmHTMLInDir(bin, "", oldPath, newPath, format, width)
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
