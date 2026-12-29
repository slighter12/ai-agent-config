# HTML sections

Markup for each `{{SLOT}}` in `html-template.html`. The template owns every style, color, label, and script: write only the markup shown here, with no `style` attribute, no `<style>`, and no `<script>`. Section headings and interface labels are filled by the template from `<html lang>`; leave `lang="zh-Hant"` unless the guide is written in another language, then set that language's tag.

Escape `<`, `>`, and `&` in all text and code you insert.

## Snapshot header

| Slot | Value |
| --- | --- |
| `{{TITLE}}` | What the guide explains, as a plain title. |
| `{{SUBTITLE}}` | One sentence: the target and the question the guide answers. |
| `{{SNAP_DATE}}` | Today's date, `YYYY-MM-DD`. |
| `{{SNAP_MODE}}` | Mode and depth, for example `Diff · guided`. |
| `{{SNAP_REPO}}` | The repository name, or `None` outside a git repository. |
| `{{SNAP_BRANCH}}` | `git rev-parse --abbrev-ref HEAD`. |
| `{{SNAP_COMMIT}}` | The full `git rev-parse HEAD`. |
| `{{SNAP_DIRTY}}` | `clean`, or `includes uncommitted changes (N files)` from `git status --porcelain`. Say whether the guide read those changes. |
| `{{SNAP_RANGE}}` | The diff range as resolved commits, `<base-sha>...<head-sha>`. |
| `{{SNAP_SOURCES}}` | `<ul><li><a href="URL">title</a>, accessed YYYY-MM-DD</li></ul>`, or `None`. |

Outside a git repository, write `None` for branch and commit and name the files read in the subtitle.

## Inline pieces

- A citation: `<code class="cite">path/to/file.go:42</code>`.
- A claim tag, placed before the claim: `<span class="tag stated">Stated</span>`, `<span class="tag inferred">Inferred</span>`, `<span class="tag unverified">Unverified</span>`.
- An empty section: `<p class="none">None</p>`.

## `{{TAKEAWAYS}}`

A `<ul>` of 3 to 5 items, each one sentence a reader could repeat, each with a citation.

## `{{BACKGROUND}}`

Two to five short paragraphs or a short list: purpose, core principles, trade-offs. Tag each trade-off Stated or Inferred.

## `{{FLOW_DIAGRAM}}`

A linear flow uses the flow list. Each box is one step in execution order; `class="changed"` marks a step a diff touches.

```html
<ol class="flow">
  <li><b>entry</b><span>POST /orders</span></li>
  <li class="changed"><b>handler</b><span>validates the body</span></li>
  <li><b>service</b><span>prices the order</span></li>
  <li><b>persistence</b><span>writes orders</span></li>
</ol>
```

A flow that branches, fans out, loops, or is a system topology uses one inline SVG instead. Keep it to 12 nodes or fewer; split a larger picture into two figures.

```html
<figure class="diagram">
  <svg viewBox="0 0 520 160" role="img" aria-label="Order intake branches on stock">
    <rect class="node" x="10" y="60" width="120" height="40"/>
    <text x="70" y="85" text-anchor="middle">handler</text>
    <rect class="node changed" x="200" y="10" width="120" height="40"/>
    <text x="260" y="35" text-anchor="middle">reserve stock</text>
    <rect class="node" x="200" y="110" width="120" height="40"/>
    <text x="260" y="135" text-anchor="middle">backorder</text>
    <path class="edge" d="M130 80 L200 30"/>
    <path class="edge dashed" d="M130 80 L200 130"/>
    <text class="dim" x="160" y="45" text-anchor="end">in stock</text>
  </svg>
  <figcaption>One sentence stating what the figure shows.</figcaption>
</figure>
```

SVG rules: use only the classes `node`, `changed`, `edge`, `dashed`, and `dim`. Set no `fill`, `stroke`, or color attribute and define no marker; the template colors every class from its theme variables and adds the arrowhead to every `edge`, so the figure follows the light and dark themes. Always set `viewBox`, and never `width` or `height` on the `<svg>`. Place every edge label in empty space, clear of each node rectangle. Draw a dependency or a rejected path as `edge dashed`. Diagrams are data flow or topology only: no ASCII art, no decorative figure.

## `{{FLOW_STEPS}}`

One `<article>` per step, in the diagram's order. In `summary` depth, replace the articles with one `<ol>` of one-line steps.

```html
<article class="step changed">
  <h3>2. handler: validate the body</h3>
  <p>What this step does and what it hands to the next one. <code class="cite">internal/order/handler.go:31</code></p>
  <pre><code>{"sku": "A-1", "qty": 2}  →  Order{SKU: "A-1", Qty: 2, Status: "new"}</code></pre>
</article>
```

The `<pre>` holds the toy payload at this step: its input and its output. Reuse the same payload through every step.

## `{{DELTA}}`

Diff mode only. One row per changed step, in flow order.

```html
<table>
  <thead><tr><th>Step</th><th>Before</th><th>After</th><th>Reaches</th></tr></thead>
  <tbody>
    <tr><td>handler</td><td>rejected qty 0</td><td>accepts qty 0 as a cancel</td><td><code class="cite">internal/billing/invoice.go:88</code> reads qty</td></tr>
  </tbody>
</table>
```

`Reaches` names code outside the diff that the change affects, or `None`. In `expert` depth, follow the table with the failure scenarios as a list.

## `{{INTENT}}`

A `<ul>`, every item starting with a Stated or Inferred tag. A Stated item quotes its source in `<q>` and cites it. An Inferred item says what the inference rests on.

## `{{ASSUMPTIONS}}`

A table. `Level` is `pointed` when a `path:line` shows the assumption and `stated` when no line does; this guide never claims more than `pointed`.

```html
<table>
  <thead><tr><th>Assumption or suspicion</th><th>Breaks when</th><th>Blast radius</th><th>Level</th><th>Check that would settle it</th></tr></thead>
  <tbody>
    <tr><td>Order IDs are unique per tenant <code class="cite">db/schema.sql:14</code></td><td>two tenants share an import file</td><td>invoices, exports</td><td>pointed</td><td>a test that inserts the same ID for two tenants</td></tr>
  </tbody>
</table>
```

## `{{OPEN_QUESTIONS}}`

A `<ul>`: each item is one question, what was searched, and who or what could answer it.

## Quiz data

With quiz on, replace the `[]` inside `<script type="application/json" id="quiz-data">` with a JSON array. `answer` is the zero-based index of the correct choice. Write `</` as `<\/` inside any string.

```json
[
  {
    "q": "What does the handler return when qty is 0?",
    "choices": ["400 with a body", "204 and a cancel", "500 and a retry"],
    "answer": 1,
    "why": "The handler treats qty 0 as a cancel: internal/order/handler.go:44."
  }
]
```

The template renders the questions as text, shows the quiz section only when the array is non-empty, and shows an error line in that section when the JSON does not parse or an entry lacks a field.
