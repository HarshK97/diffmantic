package main

import (
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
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

func TestOGImageURL(t *testing.T) {
	cases := []struct {
		siteURL  string
		relRoot  string
		filename string
		want     string
	}{
		{"https://diffmantic.harshkapse.me", "", "og-image.png", "https://diffmantic.harshkapse.me/static/og-image.png"},
		{"https://diffmantic.harshkapse.me/ ", "../", "og-manual.png", "https://diffmantic.harshkapse.me/static/og-manual.png"},
		{"", "", "og-image.png", "static/og-image.png"},
		{"  ", "../", "og-manual.png", "../static/og-manual.png"},
		{"", "../../", "og-manual.png", "../../static/og-manual.png"},
	}
	for _, tc := range cases {
		if got := ogImageURL(tc.siteURL, tc.relRoot, tc.filename); got != tc.want {
			t.Errorf("ogImageURL(%q, %q, %q) = %q, want %q", tc.siteURL, tc.relRoot, tc.filename, got, tc.want)
		}
	}
}

func TestCanonicalPageURL(t *testing.T) {
	cases := []struct {
		siteURL string
		relPath string
		want    string
	}{
		{"https://diffmantic.harshkapse.me", "", "https://diffmantic.harshkapse.me/"},
		{"https://diffmantic.harshkapse.me/ ", "/", "https://diffmantic.harshkapse.me/"},
		{"https://diffmantic.harshkapse.me", "index", "https://diffmantic.harshkapse.me/"},
		{"https://diffmantic.harshkapse.me", "/index", "https://diffmantic.harshkapse.me/"},
		{"https://diffmantic.harshkapse.me", "manual/index", "https://diffmantic.harshkapse.me/manual/"},
		{"https://diffmantic.harshkapse.me", "guides/git", "https://diffmantic.harshkapse.me/guides/git"},
		{"https://diffmantic.harshkapse.me", "guides/my-index", "https://diffmantic.harshkapse.me/guides/my-index"},
		{"", "manual/index", ""},
		{"  ", "guides/git", ""},
	}
	for _, tc := range cases {
		if got := canonicalPageURL(tc.siteURL, tc.relPath); got != tc.want {
			t.Errorf("canonicalPageURL(%q, %q) = %q, want %q", tc.siteURL, tc.relPath, got, tc.want)
		}
	}
}

var flagRegistrationMethods = map[string]bool{
	"String": true, "StringP": true,
	"Bool": true, "BoolP": true,
	"Int": true, "IntP": true,
	"Int64": true, "Int64P": true,
	"Uint": true, "UintP": true,
	"Float64": true, "Float64P": true,
	"Duration": true, "DurationP": true,
	"StringSlice": true, "StringSliceP": true,
	"StringArray": true, "StringArrayP": true,
}

// readCmdFlagNames extracts flag names registered through cobra/pflag calls
// such as rootCmd.Flags().StringP("format", ...) across the cmd package.
func readCmdFlagNames(cmdDir string) ([]string, error) {
	paths, err := filepath.Glob(filepath.Join(cmdDir, "*.go"))
	if err != nil {
		return nil, err
	}

	var names []string
	for _, path := range paths {
		if strings.HasSuffix(path, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return nil, err
		}

		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || !flagRegistrationMethods[sel.Sel.Name] {
				return true
			}
			recv, ok := sel.X.(*ast.CallExpr)
			if !ok {
				return true
			}
			recvSel, ok := recv.Fun.(*ast.SelectorExpr)
			if !ok || (recvSel.Sel.Name != "Flags" && recvSel.Sel.Name != "PersistentFlags") {
				return true
			}
			if len(call.Args) == 0 {
				return true
			}
			lit, ok := call.Args[0].(*ast.BasicLit)
			if !ok || lit.Kind != token.STRING {
				return true
			}
			name, err := strconv.Unquote(lit.Value)
			if err == nil {
				names = append(names, name)
			}
			return true
		})
	}

	slices.Sort(names)
	return names, nil
}

func TestCLIFlagsDocumented(t *testing.T) {
	flags, err := readCmdFlagNames(filepath.Join("..", "cmd"))
	if err != nil {
		t.Fatalf("read flags from cmd: %v", err)
	}
	if len(flags) == 0 {
		t.Fatal("no flags discovered in cmd")
	}

	raw, err := os.ReadFile(filepath.Join("content", "cli-flags.md"))
	if err != nil {
		t.Fatalf("read content/cli-flags.md: %v", err)
	}
	doc := string(raw)

	defined := make(map[string]bool, len(flags))
	for _, name := range flags {
		defined[name] = true
		token := "--" + name
		if !strings.Contains(doc, token) {
			t.Errorf("%s is defined in cmd/ but missing from content/cli-flags.md", token)
		}
	}

	// The reverse direction catches stale docs after a flag is renamed or removed.
	docFlagRe := regexp.MustCompile(`--[a-z0-9][a-z0-9-]*`)
	for _, token := range docFlagRe.FindAllString(doc, -1) {
		name := strings.TrimPrefix(token, "--")
		if !defined[name] {
			t.Errorf("%s is documented in content/cli-flags.md but not defined in cmd/", token)
		}
	}
}

func TestVerifyASTDiffRejectsFallback(t *testing.T) {
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "fake-diffm.sh")
	script := `#!/bin/sh
printf '{"fallback_reason":"parse_error"}'
`
	if err := os.WriteFile(bin, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}

	err := verifyASTDiff(bin, "", "old.go", "new.go")
	if err == nil || !strings.Contains(err.Error(), "parse_error") {
		t.Fatalf("expected fallback error, got %v", err)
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

	if err := build(inDir, outDir, buildOptions{}); err != nil {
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
	for name, content := range map[string]string{
		"nav.json":              `{"sections":[{"title":"S","pages":["index"]}]}`,
		"templates/layout.html": `{{.Content}}`,
		"content/index.md":      `# Hi`,
		"content/orphan.md":     `# Forgotten`,
	} {
		if err := os.WriteFile(filepath.Join(inDir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	err := build(inDir, outDir, buildOptions{})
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
		filepath.Join(inDir, "static", "og", "guides"),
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
		"siteUrl": "https://diffmantic.harshkapse.me/",
		"sections": [{"title": "Manual", "pages": ["index", "guides/git"]}]
	}`)
	mustWrite(filepath.Join(inDir, "templates", "landing.html"), `<link rel="canonical" href="{{.CanonicalURL}}"><meta name="application-name" content="{{.SiteName}}"><meta property="og:site_name" content="{{.SiteName}}">{{if .WebSiteSchema}}<script type="application/ld+json">{{.WebSiteSchema}}</script>{{end}}<meta property="og:image" content="{{.OGImageURL}}"><title>Landing</title><span class="v">{{.Version}}</span><code>{{.InstallCmd}}</code><a href="{{.ManualHref}}">Get started</a><a href="{{.RepoURL}}">Star</a>`)
	mustWrite(filepath.Join(inDir, "templates", "layout.html"), `<link rel="canonical" href="{{.CanonicalURL}}"><meta name="application-name" content="{{.SiteName}}"><meta property="og:site_name" content="{{.SiteName}}"><meta property="og:image" content="{{.OGImageURL}}"><link href="{{.RelRoot}}static/style.css"><a href="{{.RelRoot}}index.html">Home</a><span class="v">{{.Version}}</span><nav>{{range .Sidebar}}{{range .Items}}<a href="{{.Href}}">{{.Title}}</a>{{end}}{{end}}</nav><main>{{.Content}}</main>`)
	mustWrite(filepath.Join(inDir, "templates", "404.html"), `<title>404</title><a href="{{.ManualHref}}">Manual</a>`)
	mustWrite(filepath.Join(inDir, "static", "style.css"), "body{background:#000}")
	mustWrite(filepath.Join(inDir, "static", "og", "guides", "git.png"), "png")
	mustWrite(filepath.Join(inDir, "content", "index.md"), "# Getting started\n\nInstall {{.Version}}.\n")
	mustWrite(filepath.Join(inDir, "content", "guides", "git.md"), "# Git\n")

	if err := build(inDir, outDir, buildOptions{}); err != nil {
		t.Fatalf("build failed: %v", err)
	}

	landingRaw, err := os.ReadFile(filepath.Join(outDir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	landing := string(landingRaw)
	for _, want := range []string{
		`<link rel="canonical" href="https://diffmantic.harshkapse.me/">`,
		`<meta name="application-name" content="Diffmantic">`,
		`<meta property="og:site_name" content="Diffmantic">`,
		`<script type="application/ld+json">{"@context":"https://schema.org","@type":"WebSite","name":"Diffmantic","alternateName":["diffmantic","diffm"],"url":"https://diffmantic.harshkapse.me/"}</script>`,
		`<meta property="og:image" content="https://diffmantic.harshkapse.me/static/og-image.png">`,
		`<span class="v">v0.18.0</span>`,
		`<code>curl -fsSL https://raw.githubusercontent.com/HarshK97/diffmantic/main/install.sh | sh</code>`,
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
		`<link rel="canonical" href="https://diffmantic.harshkapse.me/manual/">`,
		`<meta name="application-name" content="Diffmantic">`,
		`<meta property="og:site_name" content="Diffmantic">`,
		`<meta property="og:image" content="https://diffmantic.harshkapse.me/static/og-manual.png">`,
		`href="../static/style.css"`,
		`href="../index.html"`,
		`<span class="v">v0.18.0</span>`,
		`Install v0.18.0.`,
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
		`<link rel="canonical" href="https://diffmantic.harshkapse.me/manual/guides/git">`,
		`<meta property="og:image" content="https://diffmantic.harshkapse.me/static/og/guides/git.png">`,
		`href="../../static/style.css"`,
		`href="../../index.html"`,
		`href="../index.html"`,
	} {
		if !strings.Contains(gitHTML, want) {
			t.Errorf("dist/manual/guides/git.html missing %q\ngot:\n%s", want, gitHTML)
		}
	}

	for _, tc := range []struct {
		file string
		want []string
	}{
		{
			file: "404.html",
			want: []string{`<title>404</title>`, `href="/manual/index.html"`},
		},
		{
			file: "sitemap.xml",
			want: []string{
				`<loc>https://diffmantic.harshkapse.me/</loc>`,
				`<loc>https://diffmantic.harshkapse.me/manual/</loc>`,
				`<loc>https://diffmantic.harshkapse.me/manual/guides/git</loc>`,
			},
		},
		{
			file: "robots.txt",
			want: []string{`Allow: /`, `Sitemap: https://diffmantic.harshkapse.me/sitemap.xml`},
		},
		{
			file: "_headers",
			want: []string{
				`X-Content-Type-Options: nosniff`,
				`X-Frame-Options: DENY`,
				`Content-Security-Policy: default-src 'self'; script-src 'self' https://cdn.jsdelivr.net;`,
			},
		},
	} {
		raw, err := os.ReadFile(filepath.Join(outDir, tc.file))
		if err != nil {
			t.Fatalf("reading %s: %v", tc.file, err)
		}
		got := string(raw)
		for _, w := range tc.want {
			if !strings.Contains(got, w) {
				t.Errorf("dist/%s missing %q\ngot:\n%s", tc.file, w, got)
			}
		}
	}
}

func TestAnsiToHTML(t *testing.T) {
	in := "\x1b[1;94m@@ -5,9 +5,16 @@\x1b[0m\n" +
		"\x1b[90m 8 \x1b[0m\x1b[1m\x1b[36mfunc f() <T> {\x1b[0m\x1b[2m\x1b[3m\x1b[36m ↳ L22\x1b[0m\n" +
		"\x1b[1m\x1b[33m30\x1b[0m \x1b[32m+added\x1b[39m \x1b[31m-del\x1b[0m \x1b[1m\x1b[4m\x1b[33mupd\x1b[0m \x1b[35mswap\x1b[0m"

	got := ansiToHTML(in)
	for _, want := range []string{
		`<span class="diff-hdr diff-bold">@@ -5,9 +5,16 @@</span>`,
		`<span class="diff-muted"> 8 </span>`,
		`<span class="diff-move diff-bold">func f() &lt;T&gt; {</span>`,
		`<span class="diff-move diff-dim diff-italic"> ↳ L22</span>`,
		`<span class="diff-update diff-bold">30</span>`,
		`<span class="diff-insert">+added</span>`,
		`<span class="diff-delete">-del</span>`,
		`<span class="diff-update diff-bold diff-underline">upd</span>`,
		`<span class="diff-move-alt">swap</span>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("ansiToHTML output missing %q\ngot:\n%s", want, got)
		}
	}

	if strings.Count(got, "<span ") != strings.Count(got, "</span>") {
		t.Fatalf("unbalanced span tags in:\n%s", got)
	}
}

func TestBuildWithHeroDiff(t *testing.T) {
	tmp := t.TempDir()
	inDir := filepath.Join(tmp, "manual")
	outDir := filepath.Join(tmp, "dist")
	binPath := filepath.Join(tmp, "fake-diffm.sh")

	for _, dir := range []string{
		filepath.Join(inDir, "content"),
		filepath.Join(inDir, "templates"),
		filepath.Join(inDir, "static"),
		filepath.Join(inDir, "testdata", "hero"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	mustWrite := func(path, content string, perm os.FileMode) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), perm); err != nil {
			t.Fatal(err)
		}
	}

	mustWrite(filepath.Join(inDir, "nav.json"), `{"sections":[{"title":"Manual","pages":["index"]}]}`, 0o644)
	mustWrite(filepath.Join(inDir, "templates", "layout.html"), `<main>{{.Content}}</main>`, 0o644)
	mustWrite(filepath.Join(inDir, "templates", "landing.html"), `<pre><code>{{.HeroDiff}}</code></pre>`, 0o644)
	mustWrite(filepath.Join(inDir, "static", "style.css"), "body{background:#000}", 0o644)
	mustWrite(filepath.Join(inDir, "content", "index.md"), "# Start\n", 0o644)
	mustWrite(filepath.Join(inDir, "testdata", "hero", "before.go"), "package p\n", 0o644)
	mustWrite(filepath.Join(inDir, "testdata", "hero", "after.go"), "package p\n", 0o644)
	mustWrite(binPath, `#!/bin/sh
for arg in "$@"; do
  if [ "$arg" = "json" ]; then
    printf '{"version":"v1"}'
    exit 0
  fi
done
printf '\033[1;94m@@ -1 +1 @@\033[0m\n\033[32m+ok\033[0m\n'
`, 0o755)

	if err := build(inDir, outDir, buildOptions{DiffmBin: binPath}); err != nil {
		t.Fatalf("build failed: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(outDir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	want := `<pre><code><span class="diff-hdr diff-bold">@@ -1 +1 @@</span>` + "\n" + `<span class="diff-insert">+ok</span></code></pre>`
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestParseDiffmBlock(t *testing.T) {
	fileSpec, err := parseDiffmBlock("diffm", "old: testdata/hero/before.go\nnew: testdata/hero/after.go\nformat: unified\nwidth: 84\ncmd: diffm -u a.go b.go\n")
	if err != nil {
		t.Fatalf("parseDiffmBlock file pair failed: %v", err)
	}
	if fileSpec.OldPath != "testdata/hero/before.go" || fileSpec.NewPath != "testdata/hero/after.go" ||
		fileSpec.Format != "unified" || fileSpec.Width != 84 || fileSpec.Cmd != "diffm -u a.go b.go" {
		t.Fatalf("unexpected fileSpec: %+v", fileSpec)
	}

	inlineSpec, err := parseDiffmBlock(`diffm lang=go format=unified cmd="diffm -u old.go new.go"`, "func a() {}\n===\nfunc b() {}\n")
	if err != nil {
		t.Fatalf("parseDiffmBlock inline failed: %v", err)
	}
	if inlineSpec.Ext != "go" || inlineSpec.Format != "unified" || inlineSpec.Cmd != "diffm -u old.go new.go" {
		t.Fatalf("unexpected inlineSpec: %+v", inlineSpec)
	}
	if inlineSpec.Before != "func a() {}\n" || inlineSpec.After != "func b() {}\n" {
		t.Fatalf("unexpected inline snippets: %q / %q", inlineSpec.Before, inlineSpec.After)
	}

	if _, err := parseDiffmBlock("diffm", "func a() {}\n===\nfunc b() {}\n"); err == nil {
		t.Fatal("expected error when inline diffm block omits lang")
	}
	if _, err := parseDiffmBlock("diffm", "old: a.go\nformat: json\n"); err == nil {
		t.Fatal("expected error for unsupported diffm format")
	}
	if _, err := parseDiffmBlock("diffm keep-sbs=invalid", "old: a.go\nnew: b.go\n"); err == nil {
		t.Fatal("expected error for invalid keep-sbs value")
	}
}

func TestBuildMarkdownDiffmBlocks(t *testing.T) {
	tmp := t.TempDir()
	inDir := filepath.Join(tmp, "manual")
	outDir := filepath.Join(tmp, "dist")
	binPath := filepath.Join(tmp, "fake-diffm.sh")

	for _, dir := range []string{
		filepath.Join(inDir, "content"),
		filepath.Join(inDir, "templates"),
		filepath.Join(inDir, "static"),
		filepath.Join(inDir, "testdata", "pair"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	mustWrite := func(path, content string, perm os.FileMode) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), perm); err != nil {
			t.Fatal(err)
		}
	}

	mustWrite(filepath.Join(inDir, "nav.json"), `{"sections":[{"title":"Manual","pages":["index"]}]}`, 0o644)
	mustWrite(filepath.Join(inDir, "templates", "layout.html"), `<main>{{.Content}}</main>`, 0o644)
	mustWrite(filepath.Join(inDir, "static", "style.css"), "body{background:#000}", 0o644)
	mustWrite(filepath.Join(inDir, "testdata", "pair", "old.go"), "package p\n", 0o644)
	mustWrite(filepath.Join(inDir, "testdata", "pair", "new.go"), "package p\n", 0o644)
	mustWrite(binPath, `#!/bin/sh
for arg in "$@"; do
  if [ "$arg" = "json" ]; then
    printf '{"version":"v1"}'
    exit 0
  fi
done
printf '\033[36mMOVED %s -> %s (%s)\033[0m\n' "$2" "$(basename "$4")" "$(basename "$5")"
`, 0o755)
	mustWrite(filepath.Join(inDir, "content", "index.md"), `# Examples

`+"```diffm"+`
old: testdata/pair/old.go
new: testdata/pair/new.go
`+"```"+`

`+"```diffm lang=go format=unified cmd=\"diffm -u ex.go\""+`
func oldName() {}
===
func newName() {}
`+"```"+`

`+"```diffm lang=go keep-sbs=true cmd=\"diffm -f sbs keep.go\""+`
func keepOld() {}
===
func keepNew() {}
`+"```"+`
`, 0o644)

	if err := build(inDir, outDir, buildOptions{DiffmBin: binPath}); err != nil {
		t.Fatalf("build failed: %v", err)
	}

	raw, err := os.ReadFile(filepath.Join(outDir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	for _, want := range []string{
		`<div class="diffm-block diffm-block-sbs" role="region" aria-label="Diff preview: diffm old.go new.go">`,
		`<div class="diffm-cmd"><span class="diffm-prompt" aria-hidden="true">$</span> diffm old.go new.go</div>`,
		`<pre class="diffm-pre"><code><span class="diff-move">MOVED side-by-side -&gt; old.go (new.go)</span></code></pre>`,
		`<div class="diffm-block diffm-block-unified" role="region" aria-label="Diff preview: diffm -u old.go new.go">`,
		`<div class="diffm-cmd"><span class="diffm-prompt" aria-hidden="true">$</span> diffm -u old.go new.go</div>`,
		`<pre class="diffm-pre"><code><span class="diff-move">MOVED unified -&gt; old.go (new.go)</span></code></pre>`,
		`<div class="diffm-block" role="region" aria-label="Diff preview: diffm -u ex.go">`,
		`<div class="diffm-cmd"><span class="diffm-prompt" aria-hidden="true">$</span> diffm -u ex.go</div>`,
		`<pre class="diffm-pre"><code><span class="diff-move">MOVED unified -&gt; before.go (after.go)</span></code></pre>`,
		`<div class="diffm-cmd"><span class="diffm-prompt" aria-hidden="true">$</span> diffm -f sbs keep.go</div>`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("index.html missing %q\ngot:\n%s", want, got)
		}
	}
	if strings.Contains(got, `diffm -u keep.go`) {
		t.Errorf("keep-sbs=true block unexpectedly emitted unified fallback:\n%s", got)
	}
}

func TestBuildWithHeroDiffUnifiedAndSearchIndex(t *testing.T) {
	tmp := t.TempDir()
	inDir := filepath.Join(tmp, "manual")
	outDir := filepath.Join(tmp, "dist")
	binPath := filepath.Join(tmp, "fake-diffm.sh")

	for _, dir := range []string{
		filepath.Join(inDir, "content"),
		filepath.Join(inDir, "templates"),
		filepath.Join(inDir, "static"),
		filepath.Join(inDir, "testdata", "hero"),
	} {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
	}

	mustWrite := func(path, content string, perm os.FileMode) {
		t.Helper()
		if err := os.WriteFile(path, []byte(content), perm); err != nil {
			t.Fatal(err)
		}
	}

	mustWrite(filepath.Join(inDir, "nav.json"), `{"sections":[{"title":"Guide","pages":["intro"]}]}`, 0o644)
	mustWrite(filepath.Join(inDir, "templates", "layout.html"), `<main>{{.Content}}</main>`, 0o644)
	mustWrite(filepath.Join(inDir, "templates", "landing.html"), `<div class="sbs">{{.HeroDiff}}</div><div class="uni">{{.HeroDiffUnified}}</div>`, 0o644)
	mustWrite(filepath.Join(inDir, "static", "style.css"), "body{background:#000}", 0o644)
	mustWrite(filepath.Join(inDir, "content", "intro.md"), "# Introduction\n\n## Move Detection\n\nTracks structural moves.\n", 0o644)
	mustWrite(filepath.Join(inDir, "testdata", "hero", "before.go"), "package p\n", 0o644)
	mustWrite(filepath.Join(inDir, "testdata", "hero", "after.go"), "package p\n", 0o644)
	mustWrite(binPath, `#!/bin/sh
for arg in "$@"; do
  if [ "$arg" = "json" ]; then
    printf '{"version":"v1"}'
    exit 0
  fi
done
printf '%s:%s:%s' "$2" "$4" "$5"
`, 0o755)

	if err := build(inDir, outDir, buildOptions{DiffmBin: binPath}); err != nil {
		t.Fatalf("build failed: %v", err)
	}

	landingRaw, err := os.ReadFile(filepath.Join(outDir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	wantLanding := `<div class="sbs">side-by-side:before.go:after.go</div><div class="uni">unified:before.go:after.go</div>`
	if string(landingRaw) != wantLanding {
		t.Fatalf("landing got:\n%s\nwant:\n%s", string(landingRaw), wantLanding)
	}

	searchRaw, err := os.ReadFile(filepath.Join(outDir, "search-index.js"))
	if err != nil {
		t.Fatal(err)
	}
	searchStr := string(searchRaw)
	for _, want := range []string{
		`window.__DIFFM_SEARCH_INDEX__=`,
		`"title":"Introduction"`,
		`"section":"Guide"`,
		`"href":"manual/intro.html"`,
		`"id":"move-detection"`,
		`Tracks structural moves.`,
	} {
		if !strings.Contains(searchStr, want) {
			t.Errorf("search-index.js missing %q\ngot:\n%s", want, searchStr)
		}
	}
}

func TestContentNavAndLinksIntegrity(t *testing.T) {
	navRaw, err := os.ReadFile("nav.json")
	if err != nil {
		t.Fatalf("read nav.json: %v", err)
	}
	var nav navManifest
	if err := json.Unmarshal(navRaw, &nav); err != nil {
		t.Fatalf("parse nav.json: %v", err)
	}

	knownHTML := map[string]bool{
		"index.html":    true,
		"../index.html": true,
	}
	for _, sec := range nav.Sections {
		for _, slug := range sec.Pages {
			mdPath := filepath.Join("content", slug+".md")
			if _, err := os.Stat(mdPath); err != nil {
				t.Errorf("nav.json references %q, but %s is missing: %v", slug, mdPath, err)
			}
			knownHTML[slug+".html"] = true
		}
	}

	mdFiles, err := filepath.Glob(filepath.Join("content", "*.md"))
	if err != nil {
		t.Fatalf("glob content/*.md: %v", err)
	}
	if len(mdFiles) == 0 {
		t.Fatal("expected markdown files in content/")
	}

	linkRe := regexp.MustCompile(`\]\(([^)\s]+)\)`)
	for _, mdPath := range mdFiles {
		raw, err := os.ReadFile(mdPath)
		if err != nil {
			t.Fatalf("read %s: %v", mdPath, err)
		}
		for _, m := range linkRe.FindAllStringSubmatch(string(raw), -1) {
			href := m[1]
			if strings.HasPrefix(href, "http://") || strings.HasPrefix(href, "https://") || strings.HasPrefix(href, "#") {
				continue
			}
			target, _, _ := strings.Cut(href, "#")
			if strings.HasSuffix(target, ".html") && !knownHTML[target] {
				t.Errorf("%s has broken internal link %q", mdPath, href)
			}
		}
	}
}
