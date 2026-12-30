package walkthrough

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const frontMatter = `---
title: Page
date: 2026-12-30
mode: Onboarding
depth: guided
repo: shop
branch: main
commit: None
worktree: clean
---
`

func page(body string) []byte {
	return []byte(frontMatter + body)
}

func citeRoot(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	write := func(name, content string) {
		path := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("internal/order/handler.go", "a\nb\nc\n")
	write("docs/bench.md", "x\n")
	return root
}

func mustRender(t *testing.T, src []byte, opts Options) Result {
	t.Helper()
	result, err := Render(src, opts)
	if err != nil {
		t.Fatalf("Render failed:\n%v", err)
	}
	return result
}

func wantProblem(t *testing.T, src []byte, opts Options, want string) {
	t.Helper()
	result, err := Render(src, opts)
	var problems *ProblemsError
	if !errors.As(err, &problems) {
		t.Fatalf("want a problem containing %q, got err=%v", want, err)
	}
	if len(result.HTML) != 0 {
		t.Fatalf("a page with problems must render nothing")
	}
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("want a problem containing %q, got:\n%v", want, err)
	}
}

func TestRenderExamplePage(t *testing.T) {
	src, err := os.ReadFile(filepath.Join("testdata", "example.md"))
	if err != nil {
		t.Fatal(err)
	}
	result := mustRender(t, src, Options{CiteRoot: citeRoot(t)})
	page := string(result.HTML)

	for _, want := range []string{
		`<html lang="zh-Hant">`,
		`<title>Order intake</title>`,
		`<h1>Order intake</h1>`,
		`<li><a href="#s1">重點摘要</a></li>`,
		`<section id="s1">`,
		`<details class="fold" id="s2" open>`,
		`<span class="tag stated">Stated</span> <code>qty: 0</code>`,
		`<span class="tag unverified">Unverified</span>`,
		`<code class="cite">internal/order/handler.go:3</code>`,
		`<li class="changed"><b>handler</b><span>驗證 body</span></li>`,
		`<article class="step changed">`,
		`<h3>1. handler：驗證 body</h3>`,
		`if req.Qty &lt; 0 {`,
		`<div class="table-wrap">`,
		`<rect class="node changed"`,
		`<path class="edge dashed"`,
		`<span class="bar" style="width:7.1%"></span>`,
		`<div class="bar-row hl"><span class="bar-label">persistence</span>`,
		`<span class="bar-value">42 ms</span>`,
		`來源: <code class="cite">docs/bench.md:1</code>`,
		`<dt>Diff 範圍</dt>`,
		`<a href="https://pkg.go.dev/net/http#ServeMux">Go net/http ServeMux</a>, 2026-12-30`,
		`id="quiz-data">[{"q":"qty 為 0 時 handler 回傳什麼？"`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("rendered page lacks %q", want)
		}
	}
	if strings.Contains(page, "{{") {
		t.Error("rendered page still holds a template action")
	}

	for _, want := range []string{
		"sections (6): [重點摘要] [背景脈絡] [邏輯流程] [變更語意] [各階段延遲] [自我檢查]",
		"claim tags: stated=1 inferred=1 unverified=1",
		"citations: 4, each checked",
		"  2. handler (changed): 驗證 body",
		"  edge handler -> backorder (dashed): 缺貨",
		"  persistence = 42 ms (highlighted)",
		"  source: docs/bench.md:1",
		"  1. qty 為 0 時 handler 回傳什麼？ -> 204 and a cancel",
	} {
		if !strings.Contains(result.Digest, want) {
			t.Errorf("digest lacks %q:\n%s", want, result.Digest)
		}
	}
}

func TestSectionOrderFollowsTheAuthor(t *testing.T) {
	result := mustRender(t, page("lead text\n\n## Second idea\n\nb\n\n## First idea\n\na\n"), Options{})
	page := string(result.HTML)
	second, first := strings.Index(page, `<section id="s1">`), strings.Index(page, `<section id="s2">`)
	if second < 0 || first < 0 || !strings.Contains(page[second:first], "Second idea") {
		t.Fatalf("sections are not in source order")
	}
	if !strings.Contains(page, "<div class=\"lead\">\n<p>lead text</p>") {
		t.Errorf("text before the first section is not rendered as the lead")
	}
}

func TestResearchTiersAreShownAsWritten(t *testing.T) {
	result := mustRender(t, page("## Findings\n\n- [Direct] one\n- [speculative] two\n\n| Claim | Tier |\n| --- | --- |\n| [Unknown] three | x |\n"), Options{})
	for _, want := range []string{
		`<span class="tag direct">Direct</span> one`,
		`<span class="tag speculative">Speculative</span> two`,
		`<td><span class="tag unknown">Unknown</span> three</td>`,
	} {
		if !strings.Contains(string(result.HTML), want) {
			t.Errorf("rendered page lacks %q", want)
		}
	}
}

func TestMarkupInTextIsEscapedOrRefused(t *testing.T) {
	result := mustRender(t, page("## S\n\nUse `<script>` & [a link](javascript:alert(1)).\n\n```flow\na: x <b>\nb: y\n```\n"), Options{})
	page := string(result.HTML)
	if !strings.Contains(page, "<code>&lt;script&gt;</code> &amp;") || !strings.Contains(page, "<span>x &lt;b&gt;</span>") {
		t.Errorf("markup in text is not escaped")
	}
	if strings.Contains(page, "javascript:") {
		t.Errorf("a javascript: link survived")
	}
}

func TestDiagramGeometry(t *testing.T) {
	body := "## S\n\n```diagram\n@caption: c\na 0,0 A\nb 1,0 預留庫存並寫入稽核紀錄\na -> b: go\nb --> a\n```\n"
	page := string(mustRender(t, page(body), Options{}).HTML)
	for _, want := range []string{
		`<svg viewBox="0 0 420 72" role="img" aria-label="c" style="min-width:315px">`,
		// The two directions between one pair are shifted to opposite sides.
		`<path class="edge" d="M160 44 L260 44"/>`,
		`<path class="edge dashed" d="M260 28 L160 28"/>`,
		// A long CJK label wraps onto two lines inside its box.
		`<text x="335" y="32.5" text-anchor="middle">預留庫存並寫入稽核</text>`,
		`<text x="335" y="48.5" text-anchor="middle">紀錄</text>`,
		`<text class="dim" x="210" y="48.5" text-anchor="middle">go</text>`,
	} {
		if !strings.Contains(page, want) {
			t.Errorf("diagram lacks %q", want)
		}
	}
}

func TestCitationsAreCheckedAgainstTheRoot(t *testing.T) {
	root := citeRoot(t)
	mustRender(t, page("## S\n\nSee `internal/order/handler.go:1-3` and `localhost:8080`.\n"), Options{CiteRoot: root})
	wantProblem(t, page("## S\n\nSee `internal/order/handler.go:4`.\n"), Options{CiteRoot: root}, "line 13: citation `internal/order/handler.go:4` is out of range: the file has 3 lines")
	wantProblem(t, page("## S\n\nSee `internal/order/missing.go:1`.\n"), Options{CiteRoot: root}, "names no file under the cite root")
	wantProblem(t, page("## S\n\nSee `../secret.txt:1`.\n"), Options{CiteRoot: root}, "must be a path relative to the repository root")
	// Without a root the same citations render and are reported as unchecked.
	result := mustRender(t, page("## S\n\nSee `internal/order/missing.go:1`.\n"), Options{})
	if !strings.Contains(result.Digest, "citations: 1, not checked against any files") {
		t.Errorf("digest does not say the citations were unchecked:\n%s", result.Digest)
	}
}

func TestProblemsAreReported(t *testing.T) {
	diagram := func(lines string) []byte {
		return page("## S\n\n```diagram\n@caption: c\n" + lines + "```\n")
	}
	cases := []struct {
		name string
		src  []byte
		want string
	}{
		{"no front matter", []byte("## S\n\ntext\n"), "line 1: the page must open with a front matter block"},
		{"missing key", []byte(strings.Replace(frontMatter, "branch: main\n", "", 1) + "## S\n\nx\n"), `front matter is missing "branch"`},
		{"unknown key", []byte(strings.Replace(frontMatter, "branch: main\n", "branch: main\nauthor: me\n", 1) + "## S\n\nx\n"), `line 8: unknown front matter key "author"`},
		{"short commit", []byte(strings.Replace(frontMatter, "commit: None", "commit: abc1234", 1) + "## S\n\nx\n"), "`commit:` must be the full 40-character hash"},
		{"diff without range", []byte(strings.Replace(frontMatter, "mode: Onboarding", "mode: Diff", 1) + "## S\n\nx\n"), "Diff mode needs `range:`"},
		{"bad date", []byte(strings.Replace(frontMatter, "2026-12-30", "2026-13-40", 1) + "## S\n\nx\n"), "`date:` must be a real date"},
		{"title twice", page("# Again\n\n## S\n\nx\n"), "the title is given twice"},
		{"no section", page("just text\n"), "the page has no `## ` section"},
		{"late h1", page("## S\n\n# Late\n"), "line 13: only one `# ` heading is allowed"},
		{"raw html block", page("## S\n\n<div>x</div>\n"), "line 13: raw HTML is not rendered"},
		{"raw html inline", page("## S\n\ntext <b>x</b>\n"), "raw HTML is not rendered"},
		{"image", page("## S\n\n![alt](a.png)\n"), "images are not supported"},
		{"nested figure", page("## S\n\n- item\n\n  ```bars\n  a: 1\n  ```\n"), "a `bars` block must sit at the top level"},
		{"heading class", page("## S {.wide}\n\nx\n"), "takes only the class `.fold`"},
		{"changed without step", page("## S\n\n### A {.changed}\n\nx\n"), "`.changed` marks a step"},
		{"flow too short", page("## S\n\n```flow\nonly: one\n```\n"), "a `flow` needs at least two steps"},
		{"flow line", page("## S\n\n```flow\na: x\nno separator here\n```\n"), "line 15: a flow step is `name: what it does`"},
		{"unknown directive", page("## S\n\n```flow\n@title: x\na: x\nb: y\n```\n"), `line 14: unknown directive "@title"`},
		{"diagram caption", page("## S\n\n```diagram\na 0,0 A\nb 1,0 B\n```\n"), "a `diagram` needs `@caption:`"},
		{"dangling edge", diagram("a 0,0 A\nb 1,0 B\na -> c\n"), "line 17: edge a -> c names a node that is not defined"},
		{"shared cell", diagram("a 0,0 A\nb 0,0 B\n"), `nodes "a" and "b" share cell 0,0`},
		{"outside grid", diagram("a 0,0 A\nb 4,0 B\n"), `node "b" is outside the grid`},
		{"edge behind node", diagram("a 0,0 A\nb 1,0 B\nc 2,0 C\na -> c: skip\n"), `edge a -> c would run behind node "b"`},
		{"label too long", diagram("a 0,0 預留庫存並寫入稽核紀錄後再通知下游的所有服務\nb 1,0 B\n"), `label of node "a" is too long for the box`},
		{"edge label covers node", diagram("a 0,0 A\nb 1,0 B\na -> b: a label far too long to fit between two boxes\n"), "label of edge a -> b would cover node"},
		{"self loop", diagram("a 0,0 A\nb 1,0 B\na -> a\n"), "loops onto its own node"},
		{"too many nodes", diagram("n1 0,0 A\nn2 1,0 A\nn3 2,0 A\nn4 3,0 A\nn5 0,1 A\nn6 1,1 A\nn7 2,1 A\nn8 3,1 A\nn9 0,2 A\nn10 1,2 A\nn11 2,2 A\nn12 3,2 A\nn13 0,3 A\n"), "holds at most 12 nodes"},
		{"bars source", page("## S\n\n```bars\n@caption: c\na: 1\nb: 2\n```\n"), "`bars` needs `@source:`"},
		{"bars value", page("## S\n\n```bars\n@caption: c\n@source: notes\na: 12ms\nb: 2\n```\n"), `line 16: bar value "12ms" is not a number`},
		{"bars negative", page("## S\n\n```bars\n@caption: c\n@source: notes\na: -1\nb: 2\n```\n"), "is negative"},
		{"bars two highlights", page("## S\n\n```bars\n@caption: c\n@source: notes\na*: 1\nb*: 2\n```\n"), "highlights at most one bar"},
		{"quiz json", page("## S\n\n```quiz\nnot json\n```\n"), "the `quiz` block is not a JSON array"},
		{"quiz answer", page("## S\n\n```quiz\n[{\"q\":\"x\",\"choices\":[\"a\",\"b\"],\"answer\":2,\"why\":\"y\"}]\n```\n"), "`answer` must be the zero-based index of a choice"},
		{"quiz field", page("## S\n\n```quiz\n[{\"q\":\"x\",\"choices\":[\"a\",\"b\"],\"answer\":0,\"why\":\"y\",\"hint\":\"z\"}]\n```\n"), `unknown field "hint"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wantProblem(t, tc.src, Options{}, tc.want)
		})
	}
}

func TestEveryProblemIsListedAtOnce(t *testing.T) {
	_, err := Render(page("## S\n\n<div>x</div>\n\n![a](b.png)\n\n```flow\nonly: one\n```\n"), Options{})
	var problems *ProblemsError
	if !errors.As(err, &problems) || len(problems.Problems) != 3 {
		t.Fatalf("want three problems in one report, got %v", err)
	}
}

func TestRenderFileWritesBesideThePage(t *testing.T) {
	dir := t.TempDir()
	good := filepath.Join(dir, "guide.md")
	if err := os.WriteFile(good, page("## S\n\ntext\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	target, _, err := RenderFile(good, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if target != filepath.Join(dir, "guide.html") {
		t.Fatalf("unexpected target %s", target)
	}
	written, err := os.ReadFile(target)
	if err != nil || !strings.Contains(string(written), "<h2>S</h2>") {
		t.Fatalf("the HTML file was not written: %v", err)
	}

	bad := filepath.Join(dir, "broken.md")
	if err := os.WriteFile(bad, page("no section\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := RenderFile(bad, Options{}); err == nil {
		t.Fatal("want an error for a page with problems")
	}
	if _, err := os.Stat(filepath.Join(dir, "broken.html")); !os.IsNotExist(err) {
		t.Fatal("a page with problems must leave no HTML file")
	}
}
