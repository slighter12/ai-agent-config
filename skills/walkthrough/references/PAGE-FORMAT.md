# Page format

The page is Markdown with a front matter block and four kinds of figure block. `scripts/render.sh` rejects anything outside this format and names the line.

## Front matter

The page opens with `key: value` lines between two `---` lines.

| Key | Value |
| --- | --- |
| `title` | What the guide explains, as a plain title. Leave it out when the body starts with one `# ` heading, as a copied document usually does. |
| `subtitle` | Optional. One sentence: the target and the question the guide answers. |
| `lang` | Optional, `zh-Hant` by default. Set it when the guide is written in another language. |
| `date` | Today's date, `YYYY-MM-DD`. |
| `mode` | `Diff` or `Onboarding`. |
| `depth` | `summary`, `guided`, or `expert`. |
| `repo` | The repository name, or `None` outside a git repository. |
| `branch` | `git rev-parse --abbrev-ref HEAD`, or `None`. |
| `commit` | The full `git rev-parse HEAD`, or `None`. |
| `worktree` | `clean`, or `includes uncommitted changes (N files)` from `git status --porcelain`. Say whether the guide read those changes. |
| `range` | Diff mode only: the diff range as resolved commits, `<base-sha>...<head-sha>`. |
| `source` | One line per external source cited: `title | https://url | YYYY-MM-DD` with the access date. Repeat the key. |

Outside a git repository, name the files read in the subtitle.

## Body

- **Sections**: each `## ` heading opens a section and becomes a contents entry. Sections appear in the order you write them, under the titles you give them. Text before the first `## ` is the lead.
- **Folded section**: `## Background {.fold}` renders collapsible and open.
- **Steps**: `### 2. handler: validate the body {.step}` opens a step that runs to the next `### ` or `## `. Add `.changed` for a step a diff touches: `{.step .changed}`.
- **Claim tags**: start a list item, paragraph, or table cell with `[stated]`, `[inferred]`, or `[unverified]`. A copied research report keeps its own `[direct]`, `[supported]`, `[speculative]`, or `[unknown]`.
- **Citations**: a code span holding `path/to/file.go:42` or `path/to/file.go:42-50`. With `--cite-root`, the renderer fails on a file that does not exist or a line past its end.
- **Code and payloads**: a fenced block with its language. Tables are Markdown tables.
- **Empty section**: write `None`.
- **Refused**: raw HTML and images. Write markup you want shown inside a code span or block.

## Figures

A figure is a fenced block at the top level of the page. Lines starting with `@` are directives. Add a figure when it shows in one glance what the prose would need a paragraph for; a section with no figure is fine.

| The content is | Use |
| --- | --- |
| steps in one fixed order | `flow` |
| a flow that branches, fans out, or loops, or a system topology | `diagram` |
| a few numbers compared on one scale | `bars` |
| exact values, many rows, signed numbers, or dates | a Markdown table |

### `flow`

One `name: what it does` line per step, in execution order, 2 to 12 steps. A `*` after the name marks a step a diff touches. `@caption:` is optional.

````markdown
```flow
entry: POST /orders
handler*: validates the body
service: prices the order
```
````

### `diagram`

Place 2 to 12 nodes on a grid and connect them by id. The renderer draws the boxes, edges, arrowheads, and labels.

````markdown
```diagram
@caption: Order intake branches on stock
handler* 0,0 handler
reserve 1,0 reserve stock
back 1,1 backorder
handler -> reserve: in stock
handler --> back: out of stock
```
````

- A node is `id col,row label`: columns 0 to 3, rows 0 to 5, one node per cell. A `*` after the id marks a changed node.
- An edge is `id -> id`, or `id --> id` for a dependency or a rejected path, with an optional `: label`.
- `@caption:` is required: one sentence stating what the figure shows.
- The renderer fails on an edge that would run behind another node, and on a label too long for its box or for the gap between two boxes. Its message says which node to move or how short the label must be.

### `bars`

One `label: number` line per bar, 2 to 12 bars, all in one unit. Every bar starts at zero. A `*` after one label highlights the bar the caption is about.

````markdown
```bars
@caption: persistence takes most of the request
@unit: ms
@source: docs/bench.md:12
handler: 3
persistence*: 42
```
````

`@caption:` and `@source:` are required. `@source:` names where the numbers come from: a `path:line`, a URL, or a document title. Plot only numbers a source you opened states.

### `quiz`

Only with `quiz` on, as the last section. A JSON array; `answer` is the zero-based index of the correct choice.

````markdown
```quiz
[
  {
    "q": "What does the handler return when qty is 0?",
    "choices": ["400 with a body", "204 and a cancel", "500 and a retry"],
    "answer": 1,
    "why": "The handler treats qty 0 as a cancel: internal/order/handler.go:44."
  }
]
```
````
