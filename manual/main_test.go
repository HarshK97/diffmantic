package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseFrontmatter(t *testing.T) {
	src := "---\ntitle: \"Getting Started\"\ndescription: Quick install guide\n---\n\n# Heading\nBody"
	title, desc, body := parseFrontmatter(src)
	if title != "Getting Started" {
		t.Fatalf("got title %q, want %q", title, "Getting Started")
	}
	if desc != "Quick install guide" {
		t.Fatalf("got description %q, want %q", desc, "Quick install guide")
	}
	if body != "# Heading\nBody" {
		t.Fatalf("got body %q, want %q", body, "# Heading\nBody")
	}

	plain := "# No Frontmatter\nHello"
	title, desc, body = parseFrontmatter(plain)
	if title != "" || desc != "" || body != plain {
		t.Fatalf("unexpected parse for plain markdown: title=%q desc=%q body=%q", title, desc, body)
	}
}

func TestRelativeRoot(t *testing.T) {
	cases := []struct {
		slug string
		want string
	}{
		{"index", ""},
		{"git-integration", ""},
		{"formats/json", "../"},
		{"a/b/c", "../../"},
	}
	for _, tc := range cases {
		if got := relativeRoot(tc.slug); got != tc.want {
			t.Errorf("relativeRoot(%q) = %q, want %q", tc.slug, got, tc.want)
		}
	}
}

func TestBuildEndToEnd(t *testing.T) {
	tmp := t.TempDir()
	inDir := filepath.Join(tmp, "in")
	outDir := filepath.Join(tmp, "out")

	for _, dir := range []string{
		filepath.Join(inDir, "content", "guides"),
		filepath.Join(inDir, "templates"),
		filepath.Join(inDir, "static"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	mustWrite := func(rel, content string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(inDir, rel), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	mustWrite("nav.json", `{
		"title": "diffm manual",
		"sections": [
			{"title": "Start", "pages": ["index", "guides/git"]}
		]
	}`)
	mustWrite("templates/layout.html", `<!doctype html>
<html>
<head><title>{{.PageTitle}}</title><link rel="stylesheet" href="{{.RelRoot}}static/style.css"></head>
<body>
<nav>{{range .Sidebar}}{{range .Items}}<a href="{{.Href}}"{{if .Active}} aria-current="page"{{end}}>{{.Title}}</a>{{end}}{{end}}</nav>
<main>{{.Content}}</main>
<aside>{{range .TOC}}<a href="#{{.ID}}">{{.Title}}</a>{{end}}</aside>
<footer>{{if .Prev}}<a rel="prev" href="{{.Prev.Href}}">{{.Prev.Title}}</a>{{end}}{{if .Next}}<a rel="next" href="{{.Next.Href}}">{{.Next.Title}}</a>{{end}}</footer>
</body>
</html>`)
	mustWrite("static/style.css", "body{margin:0}")
	mustWrite("content/index.md", "---\ntitle: Overview\n---\n\n# Overview\n\n## Why AST Diffs\n\n```shell\ndiffm old.go new.go\n```\n")
	mustWrite("content/guides/git.md", "# Git Setup\n\n## Pager Mode\n\nUse `diffm`.\n")

	if err := build(inDir, outDir); err != nil {
		t.Fatalf("build failed: %v", err)
	}

	indexHTML, err := os.ReadFile(filepath.Join(outDir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	gotIndex := string(indexHTML)
	for _, want := range []string{
		`<title>Overview</title>`,
		`href="static/style.css"`,
		`<a href="index.html" aria-current="page">Overview</a>`,
		`<a href="#why-ast-diffs">Why AST Diffs</a>`,
		`<a rel="next" href="guides/git.html">Git Setup</a>`,
		`<span class="code-lang">shell</span>`,
		`data-copy-text="diffm old.go new.go"`,
	} {
		if !strings.Contains(gotIndex, want) {
			t.Errorf("index.html missing %q\ngot:\n%s", want, gotIndex)
		}
	}

	gitHTML, err := os.ReadFile(filepath.Join(outDir, "guides", "git.html"))
	if err != nil {
		t.Fatal(err)
	}
	gotGit := string(gitHTML)
	for _, want := range []string{
		`<title>Git Setup</title>`,
		`href="../static/style.css"`,
		`<a rel="prev" href="../index.html">Overview</a>`,
		`<a href="../guides/git.html" aria-current="page">Git Setup</a>`,
	} {
		if !strings.Contains(gotGit, want) {
			t.Errorf("guides/git.html missing %q\ngot:\n%s", want, gotGit)
		}
	}

	if _, err := os.Stat(filepath.Join(outDir, "static", "style.css")); err != nil {
		t.Fatalf("static asset missing: %v", err)
	}
}

func TestBuildRejectsOrphanMarkdown(t *testing.T) {
	tmp := t.TempDir()
	inDir := filepath.Join(tmp, "in")
	outDir := filepath.Join(tmp, "out")

	for _, dir := range []string{
		filepath.Join(inDir, "content"),
		filepath.Join(inDir, "templates"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(inDir, "nav.json"), []byte(`{"sections":[{"title":"S","pages":["index"]}]}`), 0o644)
	_ = os.WriteFile(filepath.Join(inDir, "templates", "layout.html"), []byte(`{{.Content}}`), 0o644)
	_ = os.WriteFile(filepath.Join(inDir, "content", "index.md"), []byte(`# Hi`), 0o644)
	_ = os.WriteFile(filepath.Join(inDir, "content", "orphan.md"), []byte(`# Forgotten`), 0o644)

	err := build(inDir, outDir)
	if err == nil || !strings.Contains(err.Error(), "orphan.md") {
		t.Fatalf("expected orphan error, got %v", err)
	}
}

func TestBuildLandingAndVersion(t *testing.T) {
	tmp := t.TempDir()
	cmdDir := filepath.Join(tmp, "cmd")
	inDir := filepath.Join(tmp, "manual")
	outDir := filepath.Join(tmp, "dist")

	for _, dir := range []string{
		cmdDir,
		filepath.Join(inDir, "content", "guides"),
		filepath.Join(inDir, "templates"),
		filepath.Join(inDir, "static"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	mustWrite := func(path, content string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	mustWrite(filepath.Join(cmdDir, "root.go"), `package cmd
var rootCmd = &cobra.Command{
	Use: "diffm",
	Version: "0.18.0",
}
`)
	mustWrite(filepath.Join(inDir, "nav.json"), `{
		"title": "diffm manual",
		"repoUrl": "https://github.com/HarshK97/diffmantic",
		"sections": [{"title": "Manual", "pages": ["index", "guides/git"]}]
	}`)
	mustWrite(filepath.Join(inDir, "templates", "landing.html"), `<title>Landing</title><span class="v">{{.Version}}</span><code>{{.InstallCmd}}</code><a href="{{.ManualHref}}">Get started</a><a href="{{.RepoURL}}">Star</a>`)
	mustWrite(filepath.Join(inDir, "templates", "layout.html"), `<link href="{{.RelRoot}}static/style.css"><a href="{{.RelRoot}}index.html">Home</a><span class="v">{{.Version}}</span><nav>{{range .Sidebar}}{{range .Items}}<a href="{{.Href}}">{{.Title}}</a>{{end}}{{end}}</nav><main>{{.Content}}</main>`)
	mustWrite(filepath.Join(inDir, "static", "style.css"), "body{background:#000}")
	mustWrite(filepath.Join(inDir, "content", "index.md"), "# Getting started\n")
	mustWrite(filepath.Join(inDir, "content", "guides", "git.md"), "# Git\n")

	if err := build(inDir, outDir); err != nil {
		t.Fatalf("build failed: %v", err)
	}

	landingRaw, err := os.ReadFile(filepath.Join(outDir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	landing := string(landingRaw)
	for _, want := range []string{
		`<span class="v">v0.18.0</span>`,
		`<code>brew install HarshK97/tap/diffmantic</code>`,
		`href="manual/index.html"`,
	} {
		if !strings.Contains(landing, want) {
			t.Errorf("dist/index.html missing %q\ngot:\n%s", want, landing)
		}
	}

	manualRaw, err := os.ReadFile(filepath.Join(outDir, "manual", "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	manualHTML := string(manualRaw)
	for _, want := range []string{
		`href="../static/style.css"`,
		`href="../index.html"`,
		`<span class="v">v0.18.0</span>`,
		`href="guides/git.html"`,
	} {
		if !strings.Contains(manualHTML, want) {
			t.Errorf("dist/manual/index.html missing %q\ngot:\n%s", want, manualHTML)
		}
	}

	gitRaw, err := os.ReadFile(filepath.Join(outDir, "manual", "guides", "git.html"))
	if err != nil {
		t.Fatal(err)
	}
	gitHTML := string(gitRaw)
	for _, want := range []string{
		`href="../../static/style.css"`,
		`href="../../index.html"`,
		`href="../index.html"`,
	} {
		if !strings.Contains(gitHTML, want) {
			t.Errorf("dist/manual/guides/git.html missing %q\ngot:\n%s", want, gitHTML)
		}
	}
}
