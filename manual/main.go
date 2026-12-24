// Command manual builds Diffmantic's static HTML manual from Markdown sources.
package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	goast "go/ast"
	goparser "go/parser"
	"go/token"
	"html"
	"html/template"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
	"github.com/yuin/goldmark/renderer"
	gmhtml "github.com/yuin/goldmark/renderer/html"
	"github.com/yuin/goldmark/text"
	"github.com/yuin/goldmark/util"
)

type navManifest struct {
	Title    string       `json:"title"`
	Version  string       `json:"version"`
	RepoURL  string       `json:"repoUrl"`
	SiteURL  string       `json:"siteUrl"`
	Sections []navSection `json:"sections"`
}

type navSection struct {
	Title string   `json:"title"`
	Pages []string `json:"pages"`
}

type pageMeta struct {
	Slug        string
	Title       string
	Description string
	OGFile      string
	Body        template.HTML
	TOC         []tocItem
	SearchText  string
}

type tocItem struct {
	Level int
	ID    string
	Title string
}

type sidebarSection struct {
	Title     string
	HasActive bool
	Items     []sidebarItem
}

type sidebarItem struct {
	Slug   string
	Title  string
	Href   string
	Active bool
}

type pageLink struct {
	Title string
	Href  string
}

const siteName = "Diffmantic"

type landingData struct {
	SiteName        string
	Version         string
	RepoURL         string
	CanonicalURL    string
	OGImageURL      string
	WebSiteSchema   template.JS
	ManualHref      string
	InstallCmd      string
	BrewCmd         string
	HeroDiff        template.HTML
	HeroDiffUnified template.HTML
	Examples        []landingExample
	GitPagerExample *landingExample
}

type webSiteStructuredData struct {
	Context       string   `json:"@context"`
	Type          string   `json:"@type"`
	Name          string   `json:"name"`
	AlternateName []string `json:"alternateName,omitempty"`
	URL           string   `json:"url"`
}

type buildOptions struct {
	DiffmBin string
}

type templateData struct {
	SiteName     string
	SiteTitle    string
	Version      string
	RepoURL      string
	CanonicalURL string
	OGImageURL   string
	PageTitle    string
	Description  string
	RelRoot      string
	Sidebar      []sidebarSection
	TOC          []tocItem
	Content      template.HTML
	Prev         *pageLink
	Next         *pageLink
}

type codeBlockRenderer struct {
	absIn string
	opts  buildOptions
}

func (r *codeBlockRenderer) RegisterFuncs(reg renderer.NodeRendererFuncRegisterer) {
	reg.Register(ast.KindFencedCodeBlock, r.renderFencedCodeBlock)
}

func (r *codeBlockRenderer) renderFencedCodeBlock(
	w util.BufWriter,
	source []byte,
	node ast.Node,
	entering bool,
) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*ast.FencedCodeBlock)

	info := ""
	if n.Info != nil {
		info = strings.TrimSpace(string(n.Info.Segment.Value(source)))
	}

	var raw strings.Builder
	lines := n.Lines()
	for i := range lines.Len() {
		seg := lines.At(i)
		raw.Write(seg.Value(source))
	}
	rawStr := raw.String()

	if isDiffmFence(info) {
		rendered, err := renderDiffmBlock(r.absIn, r.opts, info, rawStr)
		if err != nil {
			return ast.WalkStop, err
		}
		_, _ = w.WriteString(rendered)
		return ast.WalkSkipChildren, nil
	}

	if info == "mermaid" {
		_, _ = w.WriteString(`<div class="mermaid-block"><pre class="mermaid">`)
		_, _ = w.WriteString(html.EscapeString(strings.TrimSpace(rawStr)))
		_, _ = w.WriteString(`</pre></div>`)
		return ast.WalkSkipChildren, nil
	}

	label := "code"
	if info != "" {
		label = info
	}
	copyPayload := strings.TrimRight(rawStr, "\r\n")

	_, _ = w.WriteString(`<div class="code-block">`)
	_, _ = w.WriteString(`<div class="code-head">`)
	_, _ = w.WriteString(`<span class="code-lang">`)
	_, _ = w.WriteString(html.EscapeString(label))
	_, _ = w.WriteString(`</span>`)
	_, _ = w.WriteString(`<button type="button" class="copy-btn" data-copy-text="`)
	_, _ = w.WriteString(html.EscapeString(copyPayload))
	_, _ = w.WriteString(`" aria-label="Copy code">`)
	_, _ = w.WriteString(`<svg class="copy-icon" width="13" height="13" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="square" aria-hidden="true"><rect x="9" y="9" width="13" height="13"></rect><path d="M5 15H4V4h11v1"></path></svg>`)
	_, _ = w.WriteString(`<span class="copy-label">COPY</span>`)
	_, _ = w.WriteString(`</button>`)
	_, _ = w.WriteString(`</div>`)
	_, _ = w.WriteString(`<pre><code>`)
	_, _ = w.WriteString(html.EscapeString(rawStr))
	_, _ = w.WriteString(`</code></pre></div>` + "\n")

	return ast.WalkSkipChildren, nil
}

func main() {
	inDir := flag.String("in", ".", "input directory containing nav.json, content/, templates/, static/")
	outDir := flag.String("out", "../dist", "output directory for generated HTML")
	diffmBin := flag.String("diffm", "", "path to diffm binary for rendering the landing hero diff")
	flag.Parse()

	if err := build(*inDir, *outDir, buildOptions{DiffmBin: *diffmBin}); err != nil {
		fmt.Fprintf(os.Stderr, "manual build failed: %v\n", err)
		os.Exit(1)
	}
}

func build(inDir, outDir string, opts buildOptions) error {
	absIn, err := filepath.Abs(inDir)
	if err != nil {
		return fmt.Errorf("resolve input dir: %w", err)
	}
	absOut, err := filepath.Abs(outDir)
	if err != nil {
		return fmt.Errorf("resolve output dir: %w", err)
	}
	if absOut == absIn || strings.HasPrefix(absIn, absOut+string(filepath.Separator)) {
		return errors.New("output directory must not overlap input directory")
	}

	manifest, err := loadManifest(filepath.Join(absIn, "nav.json"))
	if err != nil {
		return err
	}
	manifest.Version = resolveVersion(absIn, manifest.Version)

	tmpl, err := template.ParseFiles(filepath.Join(absIn, "templates", "layout.html"))
	if err != nil {
		return fmt.Errorf("parse layout template: %w", err)
	}

	landingPath := filepath.Join(absIn, "templates", "landing.html")
	var landingTmpl *template.Template
	if _, statErr := os.Stat(landingPath); statErr == nil {
		landingTmpl, err = template.ParseFiles(landingPath)
		if err != nil {
			return fmt.Errorf("parse landing template: %w", err)
		}
	}

	notFoundPath := filepath.Join(absIn, "templates", "404.html")
	var notFoundTmpl *template.Template
	if _, statErr := os.Stat(notFoundPath); statErr == nil {
		notFoundTmpl, err = template.ParseFiles(notFoundPath)
		if err != nil {
			return fmt.Errorf("parse 404 template: %w", err)
		}
	}

	orderedSlugs, err := collectSlugs(manifest)
	if err != nil {
		return err
	}
	if len(orderedSlugs) == 0 {
		return errors.New("nav.json defines no pages")
	}
	if err := checkOrphanPages(filepath.Join(absIn, "content"), orderedSlugs); err != nil {
		return err
	}

	if bin, err := resolveDiffmBinary(absIn, opts.DiffmBin); err == nil {
		opts.DiffmBin = bin
	}

	md := newMarkdownEngine(absIn, opts)
	pages := make(map[string]*pageMeta, len(orderedSlugs))
	for _, slug := range orderedSlugs {
		page, err := loadAndRenderPage(md, filepath.Join(absIn, "content"), slug, manifest.Version)
		if err != nil {
			return err
		}
		pages[slug] = page
	}

	if err := os.RemoveAll(absOut); err != nil {
		return fmt.Errorf("clean output dir: %w", err)
	}
	if err := os.MkdirAll(absOut, 0o755); err != nil {
		return fmt.Errorf("create output dir: %w", err)
	}

	staticSrc := filepath.Join(absIn, "static")
	if info, err := os.Stat(staticSrc); err == nil && info.IsDir() {
		if err := copyDir(staticSrc, filepath.Join(absOut, "static")); err != nil {
			return fmt.Errorf("copy static assets: %w", err)
		}
	}

	const siteVerificationFile = "google7c9af4a4dec988cf.html"
	if info, err := os.Stat(filepath.Join(absIn, siteVerificationFile)); err == nil && !info.IsDir() {
		if err := copyFile(filepath.Join(absIn, siteVerificationFile), filepath.Join(absOut, siteVerificationFile)); err != nil {
			return fmt.Errorf("copy site verification file: %w", err)
		}
	}

	pagePrefix := ""
	if landingTmpl != nil {
		pagePrefix = "manual/"
		heroDiff, err := renderHeroDiffWithFormat(absIn, opts, "side-by-side", defaultHeroWidth)
		if err != nil {
			return err
		}
		heroDiffUnified, err := renderHeroDiffWithFormat(absIn, opts, "unified", defaultHeroUnifiedWidth)
		if err != nil {
			return err
		}
		examples, err := renderLandingExamples(absIn, opts)
		if err != nil {
			return err
		}
		gitPagerEx, err := renderGitPagerExample(absIn, opts)
		if err != nil {
			return err
		}
		if err := writeLandingPage(landingTmpl, manifest, orderedSlugs[0], heroDiff, heroDiffUnified, examples, gitPagerEx, absOut); err != nil {
			return err
		}
	}

	if err := writeSearchIndex(manifest, pages, pagePrefix, absOut); err != nil {
		return err
	}

	for idx, slug := range orderedSlugs {
		ogPath := filepath.Join(staticSrc, "og", filepath.FromSlash(slug)+".png")
		ogFile := "og-manual.png"
		if info, err := os.Stat(ogPath); err == nil {
			if !info.IsDir() {
				ogFile = "og/" + slug + ".png"
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("stat %s: %w", ogPath, err)
		}
		pages[slug].OGFile = ogFile
		if err := writePage(tmpl, manifest, orderedSlugs, pages, idx, slug, pagePrefix, absOut); err != nil {
			return err
		}
	}
	if notFoundTmpl != nil {
		if err := write404Page(notFoundTmpl, manifest, pagePrefix+orderedSlugs[0]+".html", absOut); err != nil {
			return err
		}
	}
	if err := writeSitemap(manifest.SiteURL, landingTmpl != nil, orderedSlugs, pagePrefix, absOut); err != nil {
		return err
	}
	if err := writeRobotsTxt(manifest.SiteURL, absOut); err != nil {
		return err
	}
	if err := writeSecurityHeaders(absOut); err != nil {
		return err
	}
	return nil
}

func loadManifest(manifestPath string) (navManifest, error) {
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return navManifest{}, fmt.Errorf("read %s: %w", manifestPath, err)
	}
	var m navManifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return navManifest{}, fmt.Errorf("parse %s: %w", manifestPath, err)
	}
	if m.Title == "" {
		m.Title = "diffm manual"
	}
	return m, nil
}

func collectSlugs(m navManifest) ([]string, error) {
	seen := make(map[string]bool)
	var slugs []string
	for _, sec := range m.Sections {
		for _, slug := range sec.Pages {
			clean := strings.TrimSuffix(path.Clean(strings.TrimPrefix(slug, "/")), ".md")
			if clean == ".." || strings.HasPrefix(clean, "../") {
				return nil, fmt.Errorf("invalid page slug %q in nav.json", slug)
			}
			if clean == "" || clean == "." || seen[clean] {
				continue
			}
			seen[clean] = true
			slugs = append(slugs, clean)
		}
	}
	return slugs, nil
}

func checkOrphanPages(contentDir string, slugs []string) error {
	listed := make(map[string]bool, len(slugs))
	for _, s := range slugs {
		listed[s] = true
	}
	return filepath.WalkDir(contentDir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || filepath.Ext(p) != ".md" {
			return nil
		}
		rel, err := filepath.Rel(contentDir, p)
		if err != nil {
			return err
		}
		slug := strings.TrimSuffix(filepath.ToSlash(rel), ".md")
		if !listed[slug] {
			return fmt.Errorf("content/%s.md is not listed in nav.json", slug)
		}
		return nil
	})
}

func newMarkdownEngine(absIn string, opts buildOptions) goldmark.Markdown {
	return goldmark.New(
		goldmark.WithExtensions(extension.GFM),
		goldmark.WithParserOptions(parser.WithAutoHeadingID()),
		goldmark.WithRendererOptions(
			gmhtml.WithUnsafe(),
			renderer.WithNodeRenderers(util.Prioritized(&codeBlockRenderer{absIn: absIn, opts: opts}, 100)),
		),
	)
}

func loadAndRenderPage(md goldmark.Markdown, contentDir, slug, version string) (*pageMeta, error) {
	srcPath := filepath.Join(contentDir, filepath.FromSlash(slug)+".md")
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return nil, fmt.Errorf("read page %s: %w", srcPath, err)
	}

	title, desc, body := parseFrontmatter(string(raw))
	if version != "" {
		body = strings.ReplaceAll(body, "{{.Version}}", version)
	}
	bodyBytes := []byte(body)
	doc := md.Parser().Parse(text.NewReader(bodyBytes))

	var toc []tocItem
	var firstH1 string
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		h, ok := n.(*ast.Heading)
		if !ok {
			return ast.WalkContinue, nil
		}
		headingText := strings.TrimSpace(extractNodeText(h, bodyBytes))
		if h.Level == 1 && firstH1 == "" {
			firstH1 = headingText
		}
		if h.Level == 2 || h.Level == 3 {
			idAttr, _ := h.AttributeString("id")
			idBytes, _ := idAttr.([]byte)
			if len(idBytes) > 0 && headingText != "" {
				toc = append(toc, tocItem{
					Level: h.Level,
					ID:    string(idBytes),
					Title: headingText,
				})
			}
		}
		return ast.WalkSkipChildren, nil
	})

	if title == "" {
		if firstH1 != "" {
			title = firstH1
		} else {
			title = path.Base(slug)
		}
	}

	var rendered bytes.Buffer
	if err := md.Renderer().Render(&rendered, bodyBytes, doc); err != nil {
		return nil, fmt.Errorf("render %s: %w", slug, err)
	}

	return &pageMeta{
		Slug:        slug,
		Title:       title,
		Description: desc,
		Body:        template.HTML(rendered.String()),
		TOC:         toc,
		SearchText:  extractSearchText(doc, bodyBytes),
	}, nil
}

func extractSearchText(doc ast.Node, src []byte) string {
	var buf strings.Builder
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch node := n.(type) {
		case *ast.Text:
			buf.Write(node.Segment.Value(src))
			buf.WriteByte(' ')
		case *ast.CodeSpan:
			buf.WriteString(extractNodeText(node, src))
			buf.WriteByte(' ')
			return ast.WalkSkipChildren, nil
		case *ast.FencedCodeBlock:
			info := ""
			if node.Info != nil {
				info = strings.TrimSpace(string(node.Info.Segment.Value(src)))
			}
			if !isDiffmFence(info) && info != "mermaid" {
				lines := node.Lines()
				for i := range lines.Len() {
					seg := lines.At(i)
					buf.Write(seg.Value(src))
					buf.WriteByte(' ')
				}
			}
			return ast.WalkSkipChildren, nil
		}
		return ast.WalkContinue, nil
	})
	return strings.Join(strings.Fields(buf.String()), " ")
}

func parseFrontmatter(src string) (title, description, body string) {
	normalized := strings.ReplaceAll(src, "\r\n", "\n")
	if !strings.HasPrefix(normalized, "---\n") {
		return "", "", src
	}
	rest := normalized[len("---\n"):]
	endIdx := strings.Index(rest, "\n---\n")
	if endIdx < 0 {
		return "", "", src
	}
	header := rest[:endIdx]
	body = strings.TrimLeft(rest[endIdx+len("\n---\n"):], "\n")

	for _, line := range strings.Split(header, "\n") {
		k, v, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		val := strings.TrimSpace(v)
		val = strings.Trim(val, `"'`)
		switch strings.TrimSpace(k) {
		case "title":
			title = val
		case "description":
			description = val
		}
	}
	return title, description, body
}

func extractNodeText(n ast.Node, src []byte) string {
	var buf strings.Builder
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		switch node := c.(type) {
		case *ast.Text:
			buf.Write(node.Segment.Value(src))
		case *ast.CodeSpan:
			buf.WriteString(extractNodeText(node, src))
		default:
			if node.HasChildren() {
				buf.WriteString(extractNodeText(node, src))
			}
		}
	}
	return buf.String()
}

func ogImageURL(siteURL, relRoot, filename string) string {
	if base := strings.TrimRight(strings.TrimSpace(siteURL), "/"); base != "" {
		return base + "/static/" + filename
	}
	return relRoot + "static/" + filename
}

// canonicalPageURL builds a clean URL from an extensionless slug, matching
// Cloudflare Pages' trailing-slash redirects for index pages.
func canonicalPageURL(siteURL, relPath string) string {
	base := strings.TrimRight(strings.TrimSpace(siteURL), "/")
	if base == "" {
		return ""
	}
	trimmed := strings.TrimLeft(relPath, "/")
	if trimmed == "" || trimmed == "index" {
		return base + "/"
	}
	if dir, ok := strings.CutSuffix(trimmed, "/index"); ok {
		return base + "/" + dir + "/"
	}
	return base + "/" + trimmed
}

func buildWebSiteSchema(canonicalURL string) (template.JS, error) {
	if canonicalURL == "" {
		return "", nil
	}
	payload, err := json.Marshal(webSiteStructuredData{
		Context:       "https://schema.org",
		Type:          "WebSite",
		Name:          siteName,
		AlternateName: []string{"diffmantic", "diffm"},
		URL:           canonicalURL,
	})
	if err != nil {
		return "", fmt.Errorf("marshal website structured data: %w", err)
	}
	return template.JS(payload), nil
}

func writeLandingPage(tmpl *template.Template, manifest navManifest, firstSlug string, heroDiff, heroDiffUnified template.HTML, examples []landingExample, gitPagerEx *landingExample, outDir string) error {
	outPath := filepath.Join(outDir, "index.html")
	canonicalURL := canonicalPageURL(manifest.SiteURL, "")
	schema, err := buildWebSiteSchema(canonicalURL)
	if err != nil {
		return err
	}
	f, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("create %s: %w", outPath, err)
	}
	data := landingData{
		SiteName:        siteName,
		Version:         manifest.Version,
		RepoURL:         manifest.RepoURL,
		CanonicalURL:    canonicalURL,
		OGImageURL:      ogImageURL(manifest.SiteURL, "", "og-image.png"),
		WebSiteSchema:   schema,
		ManualHref:      "manual/" + firstSlug + ".html",
		InstallCmd:      "curl -fsSL https://raw.githubusercontent.com/HarshK97/diffmantic/main/install.sh | sh",
		BrewCmd:         "brew install HarshK97/tap/diffmantic",
		HeroDiff:        heroDiff,
		HeroDiffUnified: heroDiffUnified,
		Examples:        examples,
		GitPagerExample: gitPagerEx,
	}
	if err := tmpl.Execute(f, data); err != nil {
		_ = f.Close()
		return fmt.Errorf("execute landing template: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", outPath, err)
	}
	return nil
}

func writePage(
	tmpl *template.Template,
	manifest navManifest,
	orderedSlugs []string,
	pages map[string]*pageMeta,
	idx int,
	slug string,
	pagePrefix string,
	outDir string,
) error {
	relManual := relativeRoot(slug)
	fullSlug := pagePrefix + slug
	relRoot := relativeRoot(fullSlug)
	page := pages[slug]

	sidebar := make([]sidebarSection, 0, len(manifest.Sections))
	for _, sec := range manifest.Sections {
		items := make([]sidebarItem, 0, len(sec.Pages))
		hasActive := false
		for _, s := range sec.Pages {
			p := pages[s]
			if p == nil {
				continue
			}
			active := s == slug
			if active {
				hasActive = true
			}
			items = append(items, sidebarItem{
				Slug:   s,
				Title:  p.Title,
				Href:   relManual + s + ".html",
				Active: active,
			})
		}
		sidebar = append(sidebar, sidebarSection{
			Title:     sec.Title,
			HasActive: hasActive,
			Items:     items,
		})
	}

	var prev, next *pageLink
	if idx > 0 {
		p := pages[orderedSlugs[idx-1]]
		prev = &pageLink{Title: p.Title, Href: relManual + p.Slug + ".html"}
	}
	if idx+1 < len(orderedSlugs) {
		p := pages[orderedSlugs[idx+1]]
		next = &pageLink{Title: p.Title, Href: relManual + p.Slug + ".html"}
	}

	data := templateData{
		SiteName:     siteName,
		SiteTitle:    manifest.Title,
		Version:      manifest.Version,
		RepoURL:      manifest.RepoURL,
		CanonicalURL: canonicalPageURL(manifest.SiteURL, fullSlug),
		OGImageURL:   ogImageURL(manifest.SiteURL, relRoot, page.OGFile),
		PageTitle:    page.Title,
		Description:  page.Description,
		RelRoot:      relRoot,
		Sidebar:      sidebar,
		TOC:          page.TOC,
		Content:      page.Body,
		Prev:         prev,
		Next:         next,
	}

	outPath := filepath.Join(outDir, filepath.FromSlash(fullSlug)+".html")
	if err := os.MkdirAll(filepath.Dir(outPath), 0o755); err != nil {
		return fmt.Errorf("create dir for %s: %w", outPath, err)
	}
	f, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("create %s: %w", outPath, err)
	}

	if err := tmpl.Execute(f, data); err != nil {
		_ = f.Close()
		return fmt.Errorf("execute template for %s: %w", slug, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", outPath, err)
	}
	return nil
}

func write404Page(tmpl *template.Template, manifest navManifest, manualHref, outDir string) error {
	outPath := filepath.Join(outDir, "404.html")
	f, err := os.Create(outPath)
	if err != nil {
		return fmt.Errorf("create %s: %w", outPath, err)
	}
	data := struct {
		SiteTitle  string
		ManualHref string
	}{
		SiteTitle:  manifest.Title,
		ManualHref: "/" + strings.TrimLeft(manualHref, "/"),
	}
	if err := tmpl.Execute(f, data); err != nil {
		_ = f.Close()
		return fmt.Errorf("execute 404 template: %w", err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("close %s: %w", outPath, err)
	}
	return nil
}

func writeSitemap(siteURL string, hasLanding bool, slugs []string, pagePrefix, outDir string) error {
	base := strings.TrimRight(strings.TrimSpace(siteURL), "/")
	if base == "" {
		return nil
	}
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8"?>` + "\n")
	b.WriteString(`<urlset xmlns="http://www.sitemaps.org/schemas/sitemap/0.9">` + "\n")
	if hasLanding {
		b.WriteString("  <url><loc>" + html.EscapeString(base+"/") + "</loc></url>\n")
	}
	for _, slug := range slugs {
		loc := canonicalPageURL(base, pagePrefix+slug)
		b.WriteString("  <url><loc>" + html.EscapeString(loc) + "</loc></url>\n")
	}
	b.WriteString("</urlset>\n")
	return os.WriteFile(filepath.Join(outDir, "sitemap.xml"), []byte(b.String()), 0o644)
}

func writeRobotsTxt(siteURL, outDir string) error {
	var b strings.Builder
	b.WriteString("User-agent: *\nAllow: /\n")
	if base := strings.TrimRight(strings.TrimSpace(siteURL), "/"); base != "" {
		b.WriteString("\nSitemap: " + base + "/sitemap.xml\n")
	}
	return os.WriteFile(filepath.Join(outDir, "robots.txt"), []byte(b.String()), 0o644)
}

func writeSecurityHeaders(outDir string) error {
	headers := `/*
  X-Content-Type-Options: nosniff
  Referrer-Policy: strict-origin-when-cross-origin
  X-Frame-Options: DENY
  Permissions-Policy: camera=(), microphone=(), geolocation=()
  Content-Security-Policy: default-src 'self'; script-src 'self' https://cdn.jsdelivr.net; style-src 'self' 'unsafe-inline' https://fonts.googleapis.com; img-src 'self' data:; font-src 'self' https://fonts.gstatic.com; connect-src 'self' https://cdn.jsdelivr.net; base-uri 'self'; form-action 'self'; frame-ancestors 'none'; object-src 'none'
`
	return os.WriteFile(filepath.Join(outDir, "_headers"), []byte(headers), 0o644)
}

type searchIndexEntry struct {
	Title       string          `json:"title"`
	Section     string          `json:"section"`
	Href        string          `json:"href"`
	Description string          `json:"description,omitempty"`
	Headings    []searchHeading `json:"headings,omitempty"`
	Text        string          `json:"text,omitempty"`
}

type searchHeading struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

func writeSearchIndex(manifest navManifest, pages map[string]*pageMeta, pagePrefix, outDir string) error {
	var entries []searchIndexEntry
	seen := make(map[string]bool)
	for _, sec := range manifest.Sections {
		for _, s := range sec.Pages {
			p := pages[s]
			if p == nil || seen[s] {
				continue
			}
			seen[s] = true
			headings := make([]searchHeading, 0, len(p.TOC))
			for _, h := range p.TOC {
				headings = append(headings, searchHeading{ID: h.ID, Title: h.Title})
			}
			entries = append(entries, searchIndexEntry{
				Title:       p.Title,
				Section:     sec.Title,
				Href:        pagePrefix + s + ".html",
				Description: p.Description,
				Headings:    headings,
				Text:        p.SearchText,
			})
		}
	}
	payload, err := json.Marshal(entries)
	if err != nil {
		return fmt.Errorf("marshal search index: %w", err)
	}
	outPath := filepath.Join(outDir, "search-index.js")
	content := "window.__DIFFM_SEARCH_INDEX__=" + string(payload) + ";\n"
	if err := os.WriteFile(outPath, []byte(content), 0o644); err != nil {
		return fmt.Errorf("write %s: %w", outPath, err)
	}
	return nil
}

func resolveVersion(absIn, fallback string) string {
	if fallback != "" {
		return formatVersion(fallback)
	}
	rootGo := filepath.Join(filepath.Dir(absIn), "cmd", "root.go")
	v, err := readRootCmdVersion(rootGo)
	if err != nil {
		return ""
	}
	return formatVersion(v)
}

func formatVersion(v string) string {
	v = strings.TrimSpace(v)
	if v == "" {
		return ""
	}
	if strings.HasPrefix(v, "v") {
		return v
	}
	return "v" + v
}

func readRootCmdVersion(path string) (string, error) {
	fset := token.NewFileSet()
	file, err := goparser.ParseFile(fset, path, nil, 0)
	if err != nil {
		return "", err
	}
	for _, decl := range file.Decls {
		gen, ok := decl.(*goast.GenDecl)
		if !ok || gen.Tok != token.VAR {
			continue
		}
		for _, spec := range gen.Specs {
			vs, ok := spec.(*goast.ValueSpec)
			if !ok {
				continue
			}
			for i, name := range vs.Names {
				if name.Name != "rootCmd" || i >= len(vs.Values) {
					continue
				}
				lit := unwrapCompositeLit(vs.Values[i])
				if lit == nil {
					continue
				}
				for _, elt := range lit.Elts {
					kv, ok := elt.(*goast.KeyValueExpr)
					if !ok {
						continue
					}
					key, ok := kv.Key.(*goast.Ident)
					if !ok || key.Name != "Version" {
						continue
					}
					val, ok := kv.Value.(*goast.BasicLit)
					if !ok || val.Kind != token.STRING {
						continue
					}
					return strconv.Unquote(val.Value)
				}
			}
		}
	}
	return "", errors.New("rootCmd Version not found")
}

func unwrapCompositeLit(expr goast.Expr) *goast.CompositeLit {
	if unary, ok := expr.(*goast.UnaryExpr); ok && unary.Op == token.AND {
		expr = unary.X
	}
	lit, _ := expr.(*goast.CompositeLit)
	return lit
}

func relativeRoot(slug string) string {
	depth := strings.Count(slug, "/")
	if depth == 0 {
		return ""
	}
	return strings.Repeat("../", depth)
}

func copyDir(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		if d.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		return copyFile(p, target)
	})
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer func() { _ = in.Close() }()

	out, err := os.Create(dst)
	if err != nil {
		return err
	}

	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
