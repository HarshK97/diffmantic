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
