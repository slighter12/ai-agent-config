package walkthrough

import (
	"bytes"
	"encoding/json"
	"fmt"
	"html"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// figureLines splits a figure block into its `@key: value` directives and its
// content lines, each content line carrying its source line number.
type figureLine struct {
	text string
	line int
}

func (r *renderer) figureLines(text string, firstLine int, allowed ...string) (map[string]string, []figureLine) {
	directives := map[string]string{}
	var lines []figureLine
	for i, raw := range strings.Split(strings.TrimRight(text, "\n"), "\n") {
		line := strings.TrimSpace(raw)
		if line == "" {
			continue
		}
		if !strings.HasPrefix(line, "@") {
			lines = append(lines, figureLine{text: line, line: firstLine + i})
			continue
		}
		key, value, found := strings.Cut(line[1:], ":")
		key, value = strings.TrimSpace(key), strings.TrimSpace(value)
		known := false
		for _, name := range allowed {
			if name == key {
				known = true
			}
		}
		switch {
		case !found || !known:
			r.problems.addf(firstLine+i, "unknown directive %q; this figure takes %s", "@"+key, directiveList(allowed))
		case value == "":
			r.problems.addf(firstLine+i, "directive %q has no value", "@"+key)
		case directives[key] != "":
			r.problems.addf(firstLine+i, "directive %q is given twice", "@"+key)
		default:
			directives[key] = value
		}
	}
	return directives, lines
}

func directiveList(names []string) string {
	quoted := make([]string, len(names))
	for i, name := range names {
		quoted[i] = "`@" + name + ":`"
	}
	return strings.Join(quoted, ", ")
}

func (r *renderer) startFigure(kind, caption string) {
	r.figureCount++
	fmt.Fprintf(&r.digest, "figure %d (%s): %s\n", r.figureCount, kind, caption)
}

var flowLinePattern = regexp.MustCompile(`^([^:*]+?)(\*)?\s*:\s*(.+)$`)

// flowFigure renders a linear flow: one box per `name: description` line, in
// order. A `*` after the name marks a step a diff touches.
func (r *renderer) flowFigure(text string, firstLine int) string {
	directives, lines := r.figureLines(text, firstLine, "caption")
	if len(lines) < 2 {
		r.problems.addf(firstLine, "a `flow` needs at least two steps; write each as `name: what it does`")
	}
	if len(lines) > maxFigureItems {
		r.problems.addf(firstLine, "a `flow` holds at most %d steps; split it or use a `diagram`", maxFigureItems)
	}
	r.startFigure("flow", directives["caption"])
	var b strings.Builder
	b.WriteString("<figure class=\"flowfig\">\n<ol class=\"flow\">\n")
	for i, line := range lines {
		groups := flowLinePattern.FindStringSubmatch(line.text)
		if groups == nil {
			r.problems.addf(line.line, "a flow step is `name: what it does`, with `*` after the name for a changed step")
			continue
		}
		name, changed, description := strings.TrimSpace(groups[1]), groups[2] == "*", groups[3]
		class := ""
		mark := ""
		if changed {
			class = ` class="changed"`
			mark = " (changed)"
		}
		fmt.Fprintf(&b, "<li%s><b>%s</b><span>%s</span></li>\n", class, html.EscapeString(name), html.EscapeString(description))
		fmt.Fprintf(&r.digest, "  %d. %s%s: %s\n", i+1, name, mark, description)
	}
	b.WriteString("</ol>\n")
	if caption := directives["caption"]; caption != "" {
		fmt.Fprintf(&b, "<figcaption>%s</figcaption>\n", html.EscapeString(caption))
	}
	b.WriteString("</figure>\n")
	return b.String()
}

const (
	maxFigureItems = 12

	diagramColumns = 4
	diagramRows    = 6
	cellWidth      = 250.0
	cellHeight     = 100.0
	boxWidth       = 150.0
	boxHeight      = 52.0
	diagramMargin  = 10.0
	labelUnits     = 18  // width units that fit on one line of a node box
	unitPixels     = 7.0 // approximate width of one unit at the diagram font size
	labelLineGap   = 16.0
	reverseOffset  = 8.0
)

type diagramNode struct {
	id      string
	label   string
	lines   []string
	col     int
	row     int
	changed bool
	line    int
}

func (n diagramNode) center() (float64, float64) {
	return diagramMargin + float64(n.col)*cellWidth + boxWidth/2, diagramMargin + float64(n.row)*cellHeight + boxHeight/2
}

type diagramEdge struct {
	from, to string
	label    string
	dashed   bool
	line     int
}

type rect struct {
	x, y, w, h float64
}

func (a rect) overlaps(b rect) bool {
	return a.x < b.x+b.w && b.x < a.x+a.w && a.y < b.y+b.h && b.y < a.y+a.h
}

var (
	diagramEdgePattern = regexp.MustCompile(`^([\w.-]+)\s+(-->|->)\s+([\w.-]+)\s*(?::\s*(.+))?$`)
	diagramNodePattern = regexp.MustCompile(`^([\w.-]+)(\*)?\s+(\d+)\s*,\s*(\d+)\s+(.+)$`)
)

// diagramFigure renders a branching flow or topology. The author places
// nodes on a grid and names edges by node id; the coordinates, edge paths,
// and label positions are computed here, and a layout that would hide or
// overlap something is refused.
func (r *renderer) diagramFigure(text string, firstLine int) string {
	directives, lines := r.figureLines(text, firstLine, "caption")
	caption := directives["caption"]
	if caption == "" {
		r.problems.addf(firstLine, "a `diagram` needs `@caption:` with one sentence stating what the figure shows")
	}
	r.startFigure("diagram", caption)

	var nodes []diagramNode
	var edges []diagramEdge
	byID := map[string]int{}
	cells := map[[2]int]string{}
	for _, line := range lines {
		if groups := diagramEdgePattern.FindStringSubmatch(line.text); groups != nil {
			edges = append(edges, diagramEdge{from: groups[1], to: groups[3], dashed: groups[2] == "-->", label: strings.TrimSpace(groups[4]), line: line.line})
			continue
		}
		groups := diagramNodePattern.FindStringSubmatch(line.text)
		if groups == nil {
			r.problems.addf(line.line, "a diagram line is a node `id col,row label` or an edge `id -> id: label` (`-->` for a dashed edge)")
			continue
		}
		col, _ := strconv.Atoi(groups[3])
		row, _ := strconv.Atoi(groups[4])
		node := diagramNode{id: groups[1], changed: groups[2] == "*", col: col, row: row, label: groups[5], line: line.line}
		if _, dup := byID[node.id]; dup {
			r.problems.addf(line.line, "node id %q is defined twice", node.id)
			continue
		}
		if col >= diagramColumns || row >= diagramRows {
			r.problems.addf(line.line, "node %q is outside the grid: columns are 0 to %d and rows 0 to %d", node.id, diagramColumns-1, diagramRows-1)
			continue
		}
		if other, taken := cells[[2]int{col, row}]; taken {
			r.problems.addf(line.line, "nodes %q and %q share cell %d,%d", other, node.id, col, row)
			continue
		}
		wrapped, err := wrapLabel(node.label, labelUnits, 2)
		if err != nil {
			r.problems.addf(line.line, "label of node %q %v", node.id, err)
			continue
		}
		node.lines = wrapped
		cells[[2]int{col, row}] = node.id
		byID[node.id] = len(nodes)
		nodes = append(nodes, node)
	}
	if len(nodes) < 2 {
		r.problems.addf(firstLine, "a `diagram` needs at least two nodes")
	}
	if len(nodes) > maxFigureItems {
		r.problems.addf(firstLine, "a `diagram` holds at most %d nodes; split a larger picture into two figures", maxFigureItems)
	}

	maxCol, maxRow := 0, 0
	for _, node := range nodes {
		maxCol, maxRow = max(maxCol, node.col), max(maxRow, node.row)
	}
	width := 2*diagramMargin + float64(maxCol)*cellWidth + boxWidth
	height := 2*diagramMargin + float64(maxRow)*cellHeight + boxHeight

	var b strings.Builder
	fmt.Fprintf(&b, "<figure class=\"diagram\">\n<svg viewBox=\"0 0 %s %s\" role=\"img\" aria-label=\"%s\" style=\"min-width:%spx\">\n",
		num(width), num(height), html.EscapeString(caption), num(width*0.75))

	seen := map[[2]string]bool{}
	var labelBoxes []rect
	var labelOwners []string
	var labelSVG strings.Builder
	for _, edge := range edges {
		name := fmt.Sprintf("%s -> %s", edge.from, edge.to)
		fromIndex, okFrom := byID[edge.from]
		toIndex, okTo := byID[edge.to]
		if !okFrom || !okTo {
			r.problems.addf(edge.line, "edge %s names a node that is not defined", name)
			continue
		}
		if edge.from == edge.to {
			r.problems.addf(edge.line, "edge %s loops onto its own node; say it in the node label or the step text", name)
			continue
		}
		if seen[[2]string{edge.from, edge.to}] {
			r.problems.addf(edge.line, "edge %s is given twice", name)
			continue
		}
		seen[[2]string{edge.from, edge.to}] = true

		from, to := nodes[fromIndex], nodes[toIndex]
		fx, fy := from.center()
		tx, ty := to.center()
		x1, y1 := clipToBox(fx, fy, tx, ty)
		x2, y2 := clipToBox(tx, ty, fx, fy)
		if hasReverse(edges, edge) {
			// Shift each direction to its own side so both arrows stay visible.
			length := math.Hypot(x2-x1, y2-y1)
			ox, oy := -(y2-y1)/length*reverseOffset, (x2-x1)/length*reverseOffset
			x1, y1, x2, y2 = x1+ox, y1+oy, x2+ox, y2+oy
		}
		blocked := false
		for _, other := range nodes {
			if other.id == from.id || other.id == to.id {
				continue
			}
			cx, cy := other.center()
			if segmentHitsRect(x1, y1, x2, y2, rect{cx - boxWidth/2 - 4, cy - boxHeight/2 - 4, boxWidth + 8, boxHeight + 8}) {
				r.problems.addf(edge.line, "edge %s would run behind node %q; move a node so the line is clear, or go through %q with two edges", name, other.id, other.id)
				blocked = true
			}
		}
		if blocked {
			continue
		}
		class := "edge"
		if edge.dashed {
			class = "edge dashed"
		}
		fmt.Fprintf(&b, "<path class=%q d=\"M%s %s L%s %s\"/>\n", class, num(x1), num(y1), num(x2), num(y2))
		style := "solid"
		if edge.dashed {
			style = "dashed"
		}
		fmt.Fprintf(&r.digest, "  edge %s -> %s (%s)", from.label, to.label, style)
		if edge.label == "" {
			r.digest.WriteString("\n")
			continue
		}
		fmt.Fprintf(&r.digest, ": %s\n", edge.label)

		mx, my := (x1+x2)/2, (y1+y2)/2
		labelWidth := float64(textUnits(edge.label))*unitPixels + 8
		box := rect{mx - labelWidth/2, my - 9, labelWidth, 18}
		if box.x < 0 || box.x+box.w > width {
			r.problems.addf(edge.line, "label of edge %s does not fit inside the figure; shorten it", name)
			continue
		}
		clear := true
		for _, node := range nodes {
			cx, cy := node.center()
			if box.overlaps(rect{cx - boxWidth/2, cy - boxHeight/2, boxWidth, boxHeight}) {
				r.problems.addf(edge.line, "label of edge %s would cover node %q; shorten it to about %d characters (half that for CJK) or move the nodes apart",
					name, node.id, int(math.Max(1, (math.Hypot(x2-x1, y2-y1)-12)/unitPixels)))
				clear = false
				break
			}
		}
		for i, other := range labelBoxes {
			if clear && box.overlaps(other) {
				r.problems.addf(edge.line, "label of edge %s would cover the label of edge %s; shorten one or move the nodes apart", name, labelOwners[i])
				clear = false
			}
		}
		if !clear {
			continue
		}
		labelBoxes = append(labelBoxes, box)
		labelOwners = append(labelOwners, name)
		fmt.Fprintf(&labelSVG, "<text class=\"dim\" x=%q y=%q text-anchor=\"middle\">%s</text>\n", num(mx), num(my+4.5), html.EscapeString(edge.label))
	}

	for _, node := range nodes {
		cx, cy := node.center()
		class := "node"
		mark := ""
		if node.changed {
			class = "node changed"
			mark = " (changed)"
		}
		fmt.Fprintf(&b, "<rect class=%q x=%q y=%q width=%q height=%q/>\n", class, num(cx-boxWidth/2), num(cy-boxHeight/2), num(boxWidth), num(boxHeight))
		top := cy + 4.5 - labelLineGap*float64(len(node.lines)-1)/2
		for i, line := range node.lines {
			fmt.Fprintf(&b, "<text x=%q y=%q text-anchor=\"middle\">%s</text>\n", num(cx), num(top+labelLineGap*float64(i)), html.EscapeString(line))
		}
		fmt.Fprintf(&r.digest, "  node %s%s at column %d, row %d\n", node.label, mark, node.col, node.row)
	}
	b.WriteString(labelSVG.String())
	b.WriteString("</svg>\n")
	fmt.Fprintf(&b, "<figcaption>%s</figcaption>\n</figure>\n", html.EscapeString(caption))
	return b.String()
}

func hasReverse(edges []diagramEdge, edge diagramEdge) bool {
	for _, other := range edges {
		if other.from == edge.to && other.to == edge.from {
			return true
		}
	}
	return false
}

// clipToBox returns the point where the line from a node center towards a
// target leaves the node box.
func clipToBox(cx, cy, tx, ty float64) (float64, float64) {
	dx, dy := tx-cx, ty-cy
	t := math.Inf(1)
	if dx != 0 {
		t = boxWidth / 2 / math.Abs(dx)
	}
	if dy != 0 {
		t = math.Min(t, boxHeight/2/math.Abs(dy))
	}
	if math.IsInf(t, 1) {
		return cx, cy
	}
	return cx + dx*t, cy + dy*t
}

// segmentHitsRect reports whether the segment touches the rectangle
// (Liang–Barsky clipping).
func segmentHitsRect(x1, y1, x2, y2 float64, box rect) bool {
	t0, t1 := 0.0, 1.0
	dx, dy := x2-x1, y2-y1
	for _, edge := range [4][2]float64{
		{-dx, x1 - box.x}, {dx, box.x + box.w - x1},
		{-dy, y1 - box.y}, {dy, box.y + box.h - y1},
	} {
		p, q := edge[0], edge[1]
		if p == 0 {
			if q < 0 {
				return false
			}
			continue
		}
		t := q / p
		if p < 0 {
			if t > t1 {
				return false
			}
			t0 = math.Max(t0, t)
		} else {
			if t < t0 {
				return false
			}
			t1 = math.Min(t1, t)
		}
	}
	return true
}

// runeUnits is 2 for a wide East Asian character and 1 otherwise.
func runeUnits(r rune) int {
	switch {
	case r >= 0x1100 && r <= 0x115F,
		r >= 0x2E80 && r <= 0xA4CF,
		r >= 0xAC00 && r <= 0xD7A3,
		r >= 0xF900 && r <= 0xFAFF,
		r >= 0xFE30 && r <= 0xFE4F,
		r >= 0xFF00 && r <= 0xFF60,
		r >= 0xFFE0 && r <= 0xFFE6,
		r >= 0x20000 && r <= 0x3FFFD:
		return 2
	}
	return 1
}

func textUnits(text string) int {
	units := 0
	for _, r := range text {
		units += runeUnits(r)
	}
	return units
}

// wrapLabel breaks a label into lines of at most maxUnits. It breaks at
// spaces and between wide characters, never inside a Latin word.
func wrapLabel(label string, maxUnits, maxLines int) ([]string, error) {
	type atom struct {
		text        string
		spaceBefore bool
	}
	var atoms []atom
	var word strings.Builder
	space := false
	flush := func() {
		if word.Len() > 0 {
			atoms = append(atoms, atom{text: word.String(), spaceBefore: space})
			word.Reset()
			space = false
		}
	}
	for _, r := range label {
		switch {
		case r == ' ' || r == '\t':
			flush()
			space = true
		case runeUnits(r) == 2:
			flush()
			atoms = append(atoms, atom{text: string(r), spaceBefore: space})
			space = false
		default:
			word.WriteRune(r)
		}
	}
	flush()

	var lines []string
	current := ""
	for _, a := range atoms {
		if textUnits(a.text) > maxUnits {
			return nil, fmt.Errorf("has a word wider than the box (%q); shorten it", a.text)
		}
		candidate := current + a.text
		if current != "" && a.spaceBefore {
			candidate = current + " " + a.text
		}
		if current != "" && textUnits(candidate) > maxUnits {
			lines = append(lines, current)
			current = a.text
			continue
		}
		current = candidate
	}
	if current != "" {
		lines = append(lines, current)
	}
	if len(lines) == 0 {
		return nil, fmt.Errorf("is empty")
	}
	if len(lines) > maxLines {
		return nil, fmt.Errorf("is too long for the box: keep it within about %d characters (half that for CJK)", maxUnits*maxLines)
	}
	return lines, nil
}

func num(value float64) string {
	return strconv.FormatFloat(math.Round(value*10)/10, 'f', -1, 64)
}

var barLinePattern = regexp.MustCompile(`^(.+?)(\*)?\s*:\s*(\S+)$`)

// barsFigure renders a horizontal bar comparison. Every bar starts at zero
// and its length is computed from its number, so proportions cannot drift
// from the data.
func (r *renderer) barsFigure(text string, firstLine int) string {
	directives, lines := r.figureLines(text, firstLine, "caption", "unit", "source")
	caption, unit, sourceText := directives["caption"], directives["unit"], directives["source"]
	if caption == "" {
		r.problems.addf(firstLine, "`bars` needs `@caption:` with the one point the comparison makes")
	}
	if sourceText == "" {
		r.problems.addf(firstLine, "`bars` needs `@source:` naming where the numbers come from (a `path:line`, a URL, or a document)")
	}
	if len(lines) < 2 {
		r.problems.addf(firstLine, "`bars` needs at least two `label: number` lines")
	}
	if len(lines) > maxFigureItems {
		r.problems.addf(firstLine, "`bars` holds at most %d bars; use a table for more", maxFigureItems)
	}
	r.startFigure("bars", caption)

	type bar struct {
		label, written string
		value          float64
		highlight      bool
	}
	var bars []bar
	largest := 0.0
	highlights := 0
	for _, line := range lines {
		groups := barLinePattern.FindStringSubmatch(line.text)
		if groups == nil {
			r.problems.addf(line.line, "a bar is `label: number`, with `*` after the label for the one to highlight")
			continue
		}
		value, err := strconv.ParseFloat(groups[3], 64)
		if err != nil || math.IsNaN(value) || math.IsInf(value, 0) {
			r.problems.addf(line.line, "bar value %q is not a number; write the unit once in `@unit:`", groups[3])
			continue
		}
		if value < 0 {
			r.problems.addf(line.line, "bar value %q is negative; bars start at zero, so use a table for signed values", groups[3])
			continue
		}
		item := bar{label: strings.TrimSpace(groups[1]), written: groups[3], value: value, highlight: groups[2] == "*"}
		if item.highlight {
			highlights++
		}
		largest = math.Max(largest, value)
		bars = append(bars, item)
	}
	if highlights > 1 {
		r.problems.addf(firstLine, "`bars` highlights at most one bar")
	}

	var b strings.Builder
	b.WriteString("<figure class=\"bars\">\n")
	for _, item := range bars {
		width := 0.0
		if largest > 0 {
			width = item.value / largest * 100
		}
		class := "bar-row"
		mark := ""
		if item.highlight {
			class = "bar-row hl"
			mark = " (highlighted)"
		}
		shown := item.written
		if unit != "" {
			shown += " " + unit
		}
		fmt.Fprintf(&b, "<div class=%q><span class=\"bar-label\">%s</span><span class=\"bar-track\"><span class=\"bar\" style=\"width:%s%%\"></span></span><span class=\"bar-value\">%s</span></div>\n",
			class, html.EscapeString(item.label), num(width), html.EscapeString(shown))
		fmt.Fprintf(&r.digest, "  %s = %s%s\n", item.label, shown, mark)
	}
	fmt.Fprintf(&b, "<figcaption>%s <span class=\"src\">%s: %s</span></figcaption>\n</figure>\n",
		html.EscapeString(caption), html.EscapeString(r.labels.Source), r.sourceHTML(sourceText, firstLine))
	fmt.Fprintf(&r.digest, "  source: %s\n", sourceText)
	return b.String()
}

// sourceHTML shows a figure source as a checked citation, a link, or text.
func (r *renderer) sourceHTML(text string, line int) string {
	escaped := html.EscapeString(text)
	switch {
	case isWebURL(text):
		return fmt.Sprintf("<a href=\"%s\">%s</a>", escaped, escaped)
	case !strings.ContainsAny(text, " \t") && r.isCitation(text, line):
		return `<code class="cite">` + escaped + `</code>`
	}
	return escaped
}

type quizItem struct {
	Q       string   `json:"q"`
	Choices []string `json:"choices"`
	Answer  *int     `json:"answer"`
	Why     string   `json:"why"`
}

// quizBlock validates the quiz questions and embeds them for the page
// script, which renders the buttons.
func (r *renderer) quizBlock(text string, firstLine int) string {
	if r.quizSeen {
		r.problems.addf(firstLine, "a page holds one `quiz` block")
		return ""
	}
	r.quizSeen = true
	var items []quizItem
	decoder := json.NewDecoder(strings.NewReader(text))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&items); err != nil {
		r.problems.addf(firstLine, "the `quiz` block is not a JSON array of {q, choices, answer, why}: %v", err)
		return ""
	}
	if len(items) == 0 {
		r.problems.addf(firstLine, "the `quiz` block is empty; leave the block out when there is no quiz")
	}
	r.startFigure("quiz", fmt.Sprintf("%d questions", len(items)))
	for i, item := range items {
		switch {
		case strings.TrimSpace(item.Q) == "":
			r.problems.addf(firstLine, "quiz question %d has no `q`", i+1)
		case len(item.Choices) < 2 || len(item.Choices) > 6:
			r.problems.addf(firstLine, "quiz question %d needs 2 to 6 `choices`", i+1)
		case item.Answer == nil || *item.Answer < 0 || *item.Answer >= len(item.Choices):
			r.problems.addf(firstLine, "quiz question %d: `answer` must be the zero-based index of a choice", i+1)
		case strings.TrimSpace(item.Why) == "":
			r.problems.addf(firstLine, "quiz question %d has no `why`", i+1)
		default:
			fmt.Fprintf(&r.digest, "  %d. %s -> %s\n", i+1, item.Q, item.Choices[*item.Answer])
		}
	}
	var encoded bytes.Buffer
	encoder := json.NewEncoder(&encoded) // escapes <, >, and & so the data cannot close the script element
	if err := encoder.Encode(items); err != nil {
		r.problems.addf(firstLine, "could not encode the quiz: %v", err)
		return ""
	}
	return fmt.Sprintf("<div id=\"quiz-body\" data-right=\"%s\" data-wrong=\"%s\"></div>\n<script type=\"application/json\" id=\"quiz-data\">%s</script>\n",
		html.EscapeString(r.labels.Right), html.EscapeString(r.labels.Wrong), strings.TrimSpace(encoded.String()))
}
