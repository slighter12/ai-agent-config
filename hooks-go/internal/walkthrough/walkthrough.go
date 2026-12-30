// Package walkthrough renders a walkthrough page written in Markdown into one
// offline HTML file. The author writes prose, lists, tables, and code as
// Markdown and figures as fenced blocks; this package owns every style,
// script, and coordinate, and refuses a page it cannot render faithfully.
package walkthrough

import (
	"bytes"
	_ "embed"
	"fmt"
	"html"
	"html/template"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/yuin/goldmark/v2/ast"
	"github.com/yuin/goldmark/v2/extension"
	extast "github.com/yuin/goldmark/v2/extension/ast"
	"github.com/yuin/goldmark/v2/parser"
	gmhtml "github.com/yuin/goldmark/v2/renderer/html"
)

//go:embed page.html.tmpl
var pageTemplateText string

var pageTemplate = template.Must(template.New("page").Parse(pageTemplateText))

// Options controls one render.
type Options struct {
	// CiteRoot is the directory that path:line citations are checked against.
	// Empty skips the check.
	CiteRoot string
}

// Result is a rendered page.
type Result struct {
	HTML []byte
	// Digest restates every figure and count as plain text, so the author
	// can compare what the page shows against their notes.
	Digest string
}

// ProblemsError lists everything wrong with a page. Nothing is rendered when
// it is returned.
type ProblemsError struct {
	Problems []string
}

func (e *ProblemsError) Error() string {
	return strings.Join(e.Problems, "\n")
}

type problems struct {
	list []string
}

func (p *problems) addf(line int, format string, args ...any) {
	message := fmt.Sprintf(format, args...)
	if line > 0 {
		message = fmt.Sprintf("line %d: %s", line, message)
	}
	p.list = append(p.list, message)
}

type source struct {
	Title    string
	URL      string
	Accessed string
}

type meta struct {
	Title    string
	Subtitle string
	Lang     string
	Date     string
	Mode     string
	Depth    string
	Repo     string
	Branch   string
	Commit   string
	Worktree string
	Range    string
	Sources  []source
}

type tocEntry struct {
	ID    string
	Title string
}

type pageData struct {
	Meta meta
	L    labels
	TOC  []tocEntry
	Lead template.HTML
	Body template.HTML
}

type labels struct {
	TOC, Theme, Stale, Generated, Mode, Repo, Branch, Commit, Worktree, Range, Sources string
	None, Source, Right, Wrong                                                         string
}

var labelSets = map[string]labels{
	"zh-Hant": {
		TOC: "目錄", Theme: "深色 / 淺色", Stale: "這是快照：內容只對應下方基準，不代表現況。",
		Generated: "產出日期", Mode: "模式", Repo: "Repository", Branch: "Branch", Commit: "Commit",
		Worktree: "Working tree", Range: "Diff 範圍", Sources: "外部來源",
		None: "無", Source: "來源", Right: "正確", Wrong: "不正確",
	},
	"en": {
		TOC: "Contents", Theme: "Light / Dark", Stale: "Snapshot. It describes the source at the baseline below, not the current state.",
		Generated: "Generated", Mode: "Mode", Repo: "Repository", Branch: "Branch", Commit: "Commit",
		Worktree: "Working tree", Range: "Diff range", Sources: "External sources",
		None: "None", Source: "Source", Right: "Correct", Wrong: "Incorrect",
	},
}

func labelsFor(lang string) labels {
	if set, ok := labelSets[lang]; ok {
		return set
	}
	return labelSets["en"]
}

type renderer struct {
	source   []byte
	lineBase int
	html     gmhtml.Renderer
	problems *problems
	opts     Options
	labels   labels
	digest   strings.Builder

	lineCounts  map[string]int
	citesSeen   int
	claimsSeen  map[string]int
	figureCount int
	quizSeen    bool
}

// Render turns one Markdown page into HTML. It returns a *ProblemsError
// listing every problem when the page cannot be rendered faithfully.
func Render(src []byte, opts Options) (Result, error) {
	src = bytes.ReplaceAll(src, []byte("\r\n"), []byte("\n"))
	p := &problems{}
	m, body, lineBase := parseFrontMatter(src, p)

	mdParser := parser.New(parser.WithAttribute(), parser.WithExtensions(extension.NewTableParser()))
	r := &renderer{
		source:   body,
		lineBase: lineBase,
		html: gmhtml.New(
			gmhtml.WithLineBreakStrategy(gmhtml.SimpleEastAsianLineBreakStrategy),
			gmhtml.WithExtensions(extension.NewTableHTMLRenderer()),
		),
		problems:   p,
		opts:       opts,
		labels:     labelsFor(m.Lang),
		lineCounts: map[string]int{},
		claimsSeen: map[string]int{},
	}
	doc := mdParser.Parse(body)
	r.rejectUnsupported(doc)
	lead, sections, bodyTitle := r.buildSections(doc)

	switch {
	case m.Title != "" && bodyTitle != "":
		p.addf(0, "the title is given twice: keep either `title:` in the front matter or the leading `# ` heading")
	case m.Title == "" && bodyTitle == "":
		p.addf(0, "the page has no title: add `title:` to the front matter or start the body with one `# ` heading")
	case m.Title == "":
		m.Title = bodyTitle
	}
	if len(sections) == 0 {
		p.addf(0, "the page has no `## ` section")
	}
	if len(p.list) > 0 {
		return Result{}, &ProblemsError{Problems: p.list}
	}

	data := pageData{Meta: m, L: r.labels, Lead: template.HTML(lead)}
	var bodyHTML strings.Builder
	for _, s := range sections {
		data.TOC = append(data.TOC, tocEntry{ID: s.id, Title: s.titleText})
		bodyHTML.WriteString(s.html())
	}
	data.Body = template.HTML(bodyHTML.String())

	var out bytes.Buffer
	if err := pageTemplate.Execute(&out, data); err != nil {
		return Result{}, err
	}
	return Result{HTML: out.Bytes(), Digest: r.digestText(m, sections)}, nil
}

// RenderFile renders the Markdown page at path and writes the HTML beside
// it, with the extension replaced by .html. It returns the HTML path.
func RenderFile(path string, opts Options) (string, Result, error) {
	src, err := os.ReadFile(path)
	if err != nil {
		return "", Result{}, err
	}
	result, err := Render(src, opts)
	if err != nil {
		return "", Result{}, err
	}
	target := strings.TrimSuffix(path, filepath.Ext(path)) + ".html"
	if target == path {
		return "", Result{}, fmt.Errorf("the page must not already end in .html: %s", path)
	}
	if err := os.WriteFile(target, result.HTML, 0o644); err != nil {
		return "", Result{}, err
	}
	return target, result, nil
}

var (
	datePattern   = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	commitPattern = regexp.MustCompile(`^[0-9a-f]{40}$`)
	langPattern   = regexp.MustCompile(`^[A-Za-z]{2,3}(-[A-Za-z0-9]{2,8})*$`)
)

// parseFrontMatter reads the `---` block of `key: value` lines that opens a
// page. It returns the body and the number of lines before the body.
func parseFrontMatter(src []byte, p *problems) (meta, []byte, int) {
	m := meta{Lang: "zh-Hant"}
	lines := strings.Split(string(src), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		p.addf(1, "the page must open with a front matter block between two `---` lines")
		return m, src, 0
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		if strings.TrimSpace(lines[i]) == "---" {
			end = i
			break
		}
	}
	if end < 0 {
		p.addf(1, "the front matter block is not closed by a `---` line")
		return m, src, 0
	}

	seen := map[string]bool{}
	fields := map[string]*string{
		"title": &m.Title, "subtitle": &m.Subtitle, "lang": &m.Lang, "date": &m.Date,
		"mode": &m.Mode, "depth": &m.Depth, "repo": &m.Repo, "branch": &m.Branch,
		"commit": &m.Commit, "worktree": &m.Worktree, "range": &m.Range,
	}
	for i := 1; i < end; i++ {
		line := strings.TrimSpace(lines[i])
		if line == "" {
			continue
		}
		key, value, found := strings.Cut(line, ":")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		if !found || key == "" {
			p.addf(i+1, "front matter lines are `key: value`")
			continue
		}
		if key == "source" {
			parts := strings.Split(value, "|")
			if len(parts) != 3 {
				p.addf(i+1, "`source:` is `title | https://url | YYYY-MM-DD`")
				continue
			}
			s := source{Title: strings.TrimSpace(parts[0]), URL: strings.TrimSpace(parts[1]), Accessed: strings.TrimSpace(parts[2])}
			if s.Title == "" || !isWebURL(s.URL) || !validDate(s.Accessed) {
				p.addf(i+1, "`source:` needs a title, an http(s) URL, and an access date as YYYY-MM-DD")
				continue
			}
			m.Sources = append(m.Sources, s)
			continue
		}
		target, known := fields[key]
		if !known {
			p.addf(i+1, "unknown front matter key %q", key)
			continue
		}
		if seen[key] {
			p.addf(i+1, "front matter key %q is given twice", key)
			continue
		}
		seen[key] = true
		if value == "" {
			p.addf(i+1, "front matter key %q has no value", key)
			continue
		}
		*target = value
	}

	for _, key := range []string{"date", "mode", "depth", "repo", "branch", "commit", "worktree"} {
		if !seen[key] {
			p.addf(1, "front matter is missing %q", key)
		}
	}
	if seen["date"] && !validDate(m.Date) {
		p.addf(1, "`date:` must be a real date as YYYY-MM-DD")
	}
	if seen["mode"] && m.Mode != "Diff" && m.Mode != "Onboarding" {
		p.addf(1, "`mode:` must be Diff or Onboarding")
	}
	if seen["depth"] && m.Depth != "summary" && m.Depth != "guided" && m.Depth != "expert" {
		p.addf(1, "`depth:` must be summary, guided, or expert")
	}
	if seen["commit"] && m.Commit != "None" && !commitPattern.MatchString(m.Commit) {
		p.addf(1, "`commit:` must be the full 40-character hash, or None outside a git repository")
	}
	if m.Mode == "Diff" && !seen["range"] {
		p.addf(1, "Diff mode needs `range:` with the resolved commits")
	}
	if !langPattern.MatchString(m.Lang) {
		p.addf(1, "`lang:` must be a language tag such as zh-Hant or en")
	}

	body := strings.Join(lines[end+1:], "\n")
	return m, []byte(body), end + 1
}

func validDate(value string) bool {
	if !datePattern.MatchString(value) {
		return false
	}
	_, err := time.Parse("2006-01-02", value)
	return err == nil
}

func isWebURL(value string) bool {
	return (strings.HasPrefix(value, "https://") || strings.HasPrefix(value, "http://")) && !strings.ContainsAny(value, " \"<>")
}

func (r *renderer) line(n ast.Node) int {
	pos := n.Pos()
	if pos < 0 || pos > len(r.source) {
		return 0
	}
	return r.lineBase + 1 + bytes.Count(r.source[:pos], []byte("\n"))
}

// rejectUnsupported reports content that would otherwise vanish or break an
// offline page: raw HTML, images, and figure blocks nested inside a list or
// quote, where they would render as plain code.
func (r *renderer) rejectUnsupported(doc ast.Node) {
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering {
			return ast.WalkContinue, nil
		}
		switch n.Kind() {
		case ast.KindHTMLBlock, ast.KindRawHTML:
			r.problems.addf(r.line(n), "raw HTML is not rendered: write it as Markdown, or put literal markup in a code span or code block")
		case ast.KindImage:
			r.problems.addf(r.line(n), "images are not supported in an offline page: describe the picture or draw it as a figure block")
		case ast.KindCodeBlock:
			if block, ok := n.(*ast.CodeBlock); ok && n.Parent() != doc {
				if lang, _ := block.Language(r.source); isFigureKind(lang) {
					r.problems.addf(r.line(n), "a `%s` block must sit at the top level, not inside a list or quote", lang)
				}
			}
		}
		return ast.WalkContinue, nil
	})
}

func isFigureKind(lang string) bool {
	switch lang {
	case "flow", "diagram", "bars", "quiz":
		return true
	}
	return false
}

type section struct {
	id        string
	titleHTML string
	titleText string
	fold      bool
	body      strings.Builder
	stepOpen  bool
}

func (s *section) closeStep() {
	if s.stepOpen {
		s.body.WriteString("</article>\n")
		s.stepOpen = false
	}
}

func (s *section) html() string {
	s.closeStep()
	if s.fold {
		return fmt.Sprintf("<details class=\"fold\" id=%q open>\n<summary><h2>%s</h2></summary>\n<div class=\"fold-body\">\n%s</div>\n</details>\n", s.id, s.titleHTML, s.body.String())
	}
	return fmt.Sprintf("<section id=%q>\n<h2>%s</h2>\n%s</section>\n", s.id, s.titleHTML, s.body.String())
}

// buildSections walks the top-level blocks. A `## ` heading opens a section;
// blocks before the first one form the lead. It returns the lead HTML, the
// sections, and the text of a leading `# ` heading when there is one.
func (r *renderer) buildSections(doc ast.Node) (string, []*section, string) {
	lead := &section{}
	current := lead
	var sections []*section
	bodyTitle := ""
	first := true

	for n := range doc.Children() {
		isFirst := first
		first = false
		switch node := n.(type) {
		case *ast.Heading:
			classes, ok := r.headingClasses(node)
			if !ok {
				continue
			}
			inner := r.inlineHTML(node)
			switch node.Level {
			case 1:
				if !isFirst {
					r.problems.addf(r.line(n), "only one `# ` heading is allowed, as the first line of the body; sections start with `## `")
					continue
				}
				if len(classes) > 0 {
					r.problems.addf(r.line(n), "the title heading takes no class")
				}
				bodyTitle = plainText(inner)
			case 2:
				s := &section{id: fmt.Sprintf("s%d", len(sections)+1), titleHTML: inner, titleText: plainText(inner)}
				for _, class := range classes {
					if class != "fold" {
						r.problems.addf(r.line(n), "a `## ` heading takes only the class `.fold`, not %q", "."+class)
						continue
					}
					s.fold = true
				}
				if s.titleText == "" {
					r.problems.addf(r.line(n), "a section heading needs text")
				}
				sections = append(sections, s)
				current = s
			case 3:
				current.closeStep()
				step, changed := false, false
				for _, class := range classes {
					switch class {
					case "step":
						step = true
					case "changed":
						changed = true
					default:
						r.problems.addf(r.line(n), "a `### ` heading takes only the classes `.step` and `.changed`, not %q", "."+class)
					}
				}
				if changed && !step {
					r.problems.addf(r.line(n), "`.changed` marks a step: write `{.step .changed}`")
				}
				if step {
					class := "step"
					if changed {
						class = "step changed"
					}
					fmt.Fprintf(&current.body, "<article class=%q>\n<h3>%s</h3>\n", class, inner)
					current.stepOpen = true
				} else {
					fmt.Fprintf(&current.body, "<h3>%s</h3>\n", inner)
				}
			default:
				if len(classes) > 0 {
					r.problems.addf(r.line(n), "only `## ` and `### ` headings take a class")
				}
				fmt.Fprintf(&current.body, "<h%d>%s</h%d>\n", node.Level, inner, node.Level)
			}
		case *ast.CodeBlock:
			lang, _ := node.Language(r.source)
			if !isFigureKind(lang) {
				current.body.WriteString(r.blockHTML(n))
				continue
			}
			// The fence line holds the info string; the content starts on the next line.
			contentLine := r.line(n) + 1
			text := node.Value.Str(r.source)
			var figure string
			switch lang {
			case "flow":
				figure = r.flowFigure(text, contentLine)
			case "diagram":
				figure = r.diagramFigure(text, contentLine)
			case "bars":
				figure = r.barsFigure(text, contentLine)
			case "quiz":
				figure = r.quizBlock(text, contentLine)
			}
			current.body.WriteString(figure)
		default:
			rendered := r.decorate(r.blockHTML(n), r.line(n))
			if n.Kind() == extast.KindTable {
				rendered = "<div class=\"table-wrap\">\n" + rendered + "</div>\n"
			}
			current.body.WriteString(rendered)
		}
	}
	lead.closeStep()
	return lead.body.String(), sections, bodyTitle
}

// headingClasses returns the classes of a heading attribute block. It
// reports any other attribute as a problem.
func (r *renderer) headingClasses(h *ast.Heading) ([]string, bool) {
	var classes []string
	ok := true
	for _, attr := range h.Attributes() {
		if attr.Name != "class" {
			r.problems.addf(r.line(h), "headings take classes only, such as `{.fold}`; remove %q", attr.Name)
			ok = false
			continue
		}
		classes = append(classes, strings.Fields(attr.Value.Value(r.source))...)
	}
	return classes, ok
}

func (r *renderer) blockHTML(n ast.Node) string {
	var buf bytes.Buffer
	if err := r.html.Render(&buf, r.source, n); err != nil {
		r.problems.addf(r.line(n), "could not render this block: %v", err)
	}
	return buf.String()
}

func (r *renderer) inlineHTML(n ast.Node) string {
	var buf bytes.Buffer
	for child := range n.Children() {
		if err := r.html.Render(&buf, r.source, child); err != nil {
			r.problems.addf(r.line(n), "could not render this heading: %v", err)
		}
	}
	return strings.TrimSpace(buf.String())
}

var tagPattern = regexp.MustCompile(`<[^>]*>`)

func plainText(fragment string) string {
	return strings.TrimSpace(html.UnescapeString(tagPattern.ReplaceAllString(fragment, "")))
}

// claimWords are the tags a claim may open with. The first three are the
// walkthrough's own; the rest are the confidence tiers of a research report,
// shown as written.
var claimWords = map[string]string{
	"stated": "Stated", "inferred": "Inferred", "unverified": "Unverified",
	"direct": "Direct", "supported": "Supported", "speculative": "Speculative", "unknown": "Unknown",
}

var (
	claimPattern = regexp.MustCompile(`(?i)(<(?:li|p|td)(?: [^>]*)?>)\[(stated|inferred|unverified|direct|supported|speculative|unknown)\]\s*`)
	codePattern  = regexp.MustCompile(`<code>([^<\s]+)</code>`)
	citePattern  = regexp.MustCompile(`^(.+?):(\d+)(?:-(\d+))?$`)
)

// decorate turns a leading [claim] word into a tag and a `path:line` code
// span into a citation, checking the citation when a root is set.
func (r *renderer) decorate(fragment string, line int) string {
	fragment = claimPattern.ReplaceAllStringFunc(fragment, func(match string) string {
		groups := claimPattern.FindStringSubmatch(match)
		word := strings.ToLower(groups[2])
		r.claimsSeen[word]++
		return fmt.Sprintf("%s<span class=\"tag %s\">%s</span> ", groups[1], word, claimWords[word])
	})
	return codePattern.ReplaceAllStringFunc(fragment, func(match string) string {
		content := codePattern.FindStringSubmatch(match)[1]
		if !r.isCitation(html.UnescapeString(content), line) {
			return match
		}
		return `<code class="cite">` + content + `</code>`
	})
}

// isCitation reports whether a code span reads as `path:line`. With a cite
// root it also checks that the file exists and holds that line.
func (r *renderer) isCitation(text string, line int) bool {
	groups := citePattern.FindStringSubmatch(text)
	if groups == nil {
		return false
	}
	path := groups[1]
	if !strings.ContainsAny(path, "/.") || strings.Contains(path, "://") {
		return false
	}
	r.citesSeen++
	if r.opts.CiteRoot == "" {
		return true
	}
	from, _ := strconv.Atoi(groups[2])
	to := from
	if groups[3] != "" {
		to, _ = strconv.Atoi(groups[3])
	}
	if !filepath.IsLocal(filepath.FromSlash(path)) {
		r.problems.addf(line, "citation `%s` must be a path relative to the repository root", text)
		return true
	}
	count, ok := r.lineCount(path)
	switch {
	case !ok:
		r.problems.addf(line, "citation `%s` names no file under the cite root; fix the path, or write a non-citation without code formatting", text)
	case from < 1 || to < from || to > count:
		r.problems.addf(line, "citation `%s` is out of range: the file has %d lines", text, count)
	}
	return true
}

func (r *renderer) lineCount(path string) (int, bool) {
	if count, ok := r.lineCounts[path]; ok {
		return count, count >= 0
	}
	data, err := os.ReadFile(filepath.Join(r.opts.CiteRoot, filepath.FromSlash(path)))
	if err != nil {
		r.lineCounts[path] = -1
		return 0, false
	}
	count := bytes.Count(data, []byte("\n"))
	if len(data) > 0 && data[len(data)-1] != '\n' {
		count++
	}
	r.lineCounts[path] = count
	return count, true
}

func (r *renderer) digestText(m meta, sections []*section) string {
	var b strings.Builder
	fmt.Fprintf(&b, "title: %s\n", m.Title)
	fmt.Fprintf(&b, "sections (%d):", len(sections))
	for _, s := range sections {
		fmt.Fprintf(&b, " [%s]", s.titleText)
	}
	b.WriteString("\n")
	if len(r.claimsSeen) > 0 {
		b.WriteString("claim tags:")
		for _, word := range []string{"stated", "inferred", "unverified", "direct", "supported", "speculative", "unknown"} {
			if r.claimsSeen[word] > 0 {
				fmt.Fprintf(&b, " %s=%d", word, r.claimsSeen[word])
			}
		}
		b.WriteString("\n")
	}
	if r.opts.CiteRoot != "" {
		fmt.Fprintf(&b, "citations: %d, each checked for an existing file and line under %s\n", r.citesSeen, r.opts.CiteRoot)
	} else {
		fmt.Fprintf(&b, "citations: %d, not checked against any files\n", r.citesSeen)
	}
	b.WriteString(r.digest.String())
	return b.String()
}
