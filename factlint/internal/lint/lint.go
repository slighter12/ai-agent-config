// Package lint evaluates rules over facts. Facts are produced by a
// language front-end; this package never reads source code.
package lint

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
)

const format = 1

// Options selects the inputs of one run.
type Options struct {
	FactsPath     string
	RulesPath     string
	BaselinePath  string
	WriteBaseline bool
	Today         time.Time
}

type facts struct {
	Format   int `json:"format"`
	Frontend struct {
		Language  string `json:"language"`
		Precision string `json:"precision"`
		// Build is the build configuration the facts describe, in the
		// front-end's own terms; nothing here depends on it.
		Build json.RawMessage `json:"build"`
	} `json:"frontend"`
	// Packages are the packages whose function bodies the front-end
	// analyzed; FunctionCount is how many records it meant to write.
	Packages      []string   `json:"packages"`
	FunctionCount *int       `json:"function_count"`
	Functions     []function `json:"functions"`
	// Unrecorded are the functions that uses name and no record describes,
	// each with the package it belongs to.
	Unrecorded []unrecorded `json:"unrecorded"`
	Allows     []allow      `json:"allows"`
}

type unrecorded struct {
	ID  string `json:"id"`
	Pkg string `json:"pkg"`
}

type function struct {
	ID         string       `json:"id"`
	At         string       `json:"at"`
	Uses       []use        `json:"uses"`
	Unresolved []unresolved `json:"unresolved"`
}

type use struct {
	Target string `json:"target"`
	At     string `json:"at"`
	Kind   string `json:"kind"`
	Via    string `json:"via"`
}

type unresolved struct {
	At     string `json:"at"`
	Reason string `json:"reason"`
	// Target is the function without a body that a use at At names, if
	// that is the reason.
	Target string `json:"target"`
}

type allow struct {
	At     string `json:"at"`
	Covers string `json:"covers"`
	Rule   string `json:"rule"`
	Count  string `json:"count"`
	Until  string `json:"until"`
	By     string `json:"by"`
	Reason string `json:"reason"`
}

type rulesFile struct {
	Format int    `json:"format"`
	Rules  []rule `json:"rules"`
}

type rule struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"`
	Entry    string `json:"entry"`
	Target   string `json:"target"`
	Message  string `json:"message"`
	Evidence string `json:"evidence"`
}

type baseline struct {
	Format     int             `json:"format"`
	Violations []baselineEntry `json:"violations"`
	Unresolved []baselineEntry `json:"unresolved"`
}

type baselineEntry struct {
	Rule   string `json:"rule"`
	In     string `json:"in"`
	Target string `json:"target,omitempty"`
	Count  int    `json:"count"`
}

type site struct {
	rule, in, target, at, text string
}

// finding is one line of output. Its kind, never its text, decides how it is
// treated: the text carries rule messages, which are free text.
type finding struct {
	kind findingKind
	text string
}

type findingKind int

const (
	exceptionProblem findingKind = iota
	aboveBaseline
	belowBaseline
)

// Run checks the facts and returns the process exit code: 0 clean, 1 findings,
// 2 when an input is missing, malformed, or refers to something the facts do
// not contain.
func Run(opts Options, stdout, stderr io.Writer) int {
	findings, err := check(opts)
	if err != nil {
		fmt.Fprintf(stderr, "factlint: %v\n", err)
		return 2
	}
	for _, f := range findings {
		fmt.Fprintln(stdout, f.text)
	}
	if len(findings) > 0 {
		return 1
	}
	return 0
}

func check(opts Options) ([]finding, error) {
	var fc facts
	if err := load(opts.FactsPath, &fc); err != nil {
		return nil, fmt.Errorf("facts: %w", err)
	}
	var rf rulesFile
	if err := load(opts.RulesPath, &rf); err != nil {
		return nil, fmt.Errorf("rules: %w", err)
	}
	if fc.Format != format || rf.Format != format {
		return nil, fmt.Errorf("unsupported format: facts %d, rules %d, want %d", fc.Format, rf.Format, format)
	}
	var base baseline
	baseExists := true
	if err := load(opts.BaselinePath, &base); errors.Is(err, fs.ErrNotExist) {
		baseExists = false
	} else if err != nil {
		return nil, fmt.Errorf("baseline: %w", err)
	} else if base.Format != format {
		return nil, fmt.Errorf("baseline: unsupported format %d", base.Format)
	}

	// The front-end counts its records before it writes them, so a writer
	// that loses or repeats one is found out here.
	if fc.FunctionCount == nil {
		return nil, errors.New("facts: function_count is missing")
	}
	if len(fc.Functions) != *fc.FunctionCount {
		return nil, fmt.Errorf("facts: %d function records, but the front-end counted %d", len(fc.Functions), *fc.FunctionCount)
	}
	byID := map[string]*function{}
	known := map[string]bool{}
	for i := range fc.Functions {
		f := &fc.Functions[i]
		if byID[f.ID] != nil {
			return nil, fmt.Errorf("facts: duplicate function %q", f.ID)
		}
		byID[f.ID] = f
		known[f.ID] = true
		for _, u := range f.Uses {
			known[u.Target] = true
		}
	}
	// A use whose target has no record ends a path. That is right for a
	// function of a dependency, whose body was never analyzed, and the facts
	// list every such function with its package. A function of an analyzed
	// package has a record, unless it has no body and its use is unresolved
	// for that reason; anything else is a record that was lost.
	// Facts that name no analyzed package would let every lost record pass
	// for a function of a dependency.
	if len(fc.Packages) == 0 {
		return nil, errors.New("facts: packages is missing or empty")
	}
	analyzed := map[string]bool{}
	for _, p := range fc.Packages {
		analyzed[p] = true
	}
	pkgOf := map[string]string{}
	for _, n := range fc.Unrecorded {
		if _, listed := pkgOf[n.ID]; listed {
			return nil, fmt.Errorf("facts: %q is listed as unrecorded twice", n.ID)
		}
		if byID[n.ID] != nil {
			return nil, fmt.Errorf("facts: %q has a record and is listed as unrecorded", n.ID)
		}
		pkgOf[n.ID] = n.Pkg
	}
	for i := range fc.Functions {
		f := &fc.Functions[i]
		for _, u := range f.Uses {
			if byID[u.Target] != nil {
				continue
			}
			pkg, listed := pkgOf[u.Target]
			if !listed {
				return nil, fmt.Errorf("facts: %s uses %q, which has no record and is not listed as unrecorded; the front-end left it out", f.ID, u.Target)
			}
			if analyzed[pkg] && !slices.ContainsFunc(f.Unresolved, func(n unresolved) bool { return n.Target == u.Target && n.At == u.At }) {
				return nil, fmt.Errorf("facts: %s uses %q of the analyzed package %q, which has no record and is not unresolved there; the front-end left it out", f.ID, u.Target, pkg)
			}
		}
	}

	ruleIDs := map[string]bool{}
	var violations, unresolvedSites []site
	for _, r := range rf.Rules {
		if r.ID == "" || r.Message == "" || r.Evidence == "" {
			return nil, fmt.Errorf("rule %q: id, message, and evidence are required", r.ID)
		}
		if ruleIDs[r.ID] {
			return nil, fmt.Errorf("rule %q: duplicate id", r.ID)
		}
		ruleIDs[r.ID] = true
		if r.Kind != "forbid-reach" {
			return nil, fmt.Errorf("rule %q: unknown kind %q", r.ID, r.Kind)
		}
		if fc.Frontend.Precision != "typed" {
			return nil, fmt.Errorf("rule %q: forbid-reach needs typed facts, but the %s front-end reports %q", r.ID, fc.Frontend.Language, fc.Frontend.Precision)
		}
		if byID[r.Entry] == nil {
			return nil, fmt.Errorf("rule %q: entry %q is not in the facts; if it was renamed or removed, update the rule", r.ID, r.Entry)
		}
		if !known[r.Target] {
			return nil, fmt.Errorf("rule %q: target %q is not in the facts; if it was renamed or removed, update the rule", r.ID, r.Target)
		}

		parent := map[string]string{r.Entry: ""}
		queue := []string{r.Entry}
		for len(queue) > 0 {
			id := queue[0]
			queue = queue[1:]
			f := byID[id]
			var path []string
			for p := id; p != ""; p = parent[p] {
				path = append([]string{p}, path...)
			}
			for _, u := range f.Uses {
				if u.Target == r.Target {
					violations = append(violations, site{r.ID, id, u.Target, u.At,
						fmt.Sprintf("%s: %s: %s [%s -> %s]", where(u.At, f), r.ID, r.Message, strings.Join(path, " -> "), u.Target)})
				}
				if _, seen := parent[u.Target]; !seen && byID[u.Target] != nil {
					parent[u.Target] = id
					queue = append(queue, u.Target)
				}
			}
			for _, u := range f.Unresolved {
				unresolvedSites = append(unresolvedSites, site{r.ID, id, "", u.At,
					fmt.Sprintf("%s: %s: cannot tell what is called here (%s), so the rule cannot be proven [%s]", where(u.At, f), r.ID, u.Reason, strings.Join(path, " -> "))})
			}
		}
	}

	// An exception excuses as many violations of its rule on its line as its
	// count says, the first ones in the order of the facts; the rest stay
	// findings. A violation without a position is on no line, so no
	// exception excuses it.
	var findings []finding
	room := make([]int, len(fc.Allows))
	for i, a := range fc.Allows {
		if allowProblem(a, ruleIDs, opts.Today) == "" {
			room[i], _ = excuses(a)
		}
	}
	excused := make([]int, len(fc.Allows))
	kept := violations[:0]
	for _, v := range violations {
		suppressed, full := false, -1
		for i, a := range fc.Allows {
			if suppressed || v.at == "" || room[i] == 0 || a.Rule != v.rule || a.Covers != line(v.at) {
				continue
			}
			if excused[i] == room[i] {
				full = i
				continue
			}
			excused[i]++
			suppressed = true
		}
		if !suppressed {
			if full >= 0 {
				v.text += fmt.Sprintf(" (the exception at %s excuses %d on this line)", fc.Allows[full].At, room[full])
			}
			kept = append(kept, v)
		}
	}
	violations = kept
	for i, a := range fc.Allows {
		switch p := allowProblem(a, ruleIDs, opts.Today); {
		case p != "":
			findings = append(findings, finding{exceptionProblem, fmt.Sprintf("%s: invalid exception: %s", a.At, p)})
		case excused[i] == 0:
			findings = append(findings, finding{exceptionProblem, fmt.Sprintf("%s: unused exception for %s: remove it", a.At, a.Rule)})
		case excused[i] < room[i]:
			findings = append(findings, finding{exceptionProblem, fmt.Sprintf("%s: exception for %s excuses %d violations but its line has only %d: lower count= to %d", a.At, a.Rule, room[i], excused[i], excused[i])})
		}
	}

	next := baseline{Format: format, Violations: []baselineEntry{}, Unresolved: []baselineEntry{}}
	ratcheted := ratchet("violation", violations, base.Violations, baseExists, &next.Violations)
	ratcheted = append(ratcheted, ratchet("unresolved call", unresolvedSites, base.Unresolved, baseExists, &next.Unresolved)...)

	if opts.WriteBaseline {
		out, err := json.MarshalIndent(next, "", "  ")
		if err != nil {
			return nil, err
		}
		if err := os.WriteFile(opts.BaselinePath, append(out, '\n'), 0o644); err != nil {
			return nil, fmt.Errorf("baseline: %w", err)
		}
		// The write records everything when it creates the file and locks in
		// improvements when it updates one; growth past an existing baseline
		// is never written, so it stays a finding.
		kept := ratcheted[:0]
		for _, f := range ratcheted {
			if baseExists && f.kind == aboveBaseline {
				kept = append(kept, f)
			}
		}
		ratcheted = kept
	}
	findings = append(findings, ratcheted...)
	sort.Slice(findings, func(i, j int) bool { return findings[i].text < findings[j].text })
	return findings, nil
}

// ratchet compares current sites with the baseline. Counts above the baseline
// are findings; counts below it are findings too, so the baseline can only
// shrink. next receives the baseline a write would store: never more than the
// old one when it exists.
func ratchet(what string, sites []site, old []baselineEntry, oldExists bool, next *[]baselineEntry) []finding {
	key := func(rule, in, target string) string { return rule + "\x00" + in + "\x00" + target }
	current := map[string][]site{}
	var order []string
	for _, s := range sites {
		k := key(s.rule, s.in, s.target)
		if current[k] == nil {
			order = append(order, k)
		}
		current[k] = append(current[k], s)
	}
	sort.Strings(order)
	allowed := map[string]int{}
	var findings []finding
	for _, e := range old {
		k := key(e.Rule, e.In, e.Target)
		allowed[k] = e.Count
		if n := len(current[k]); n < e.Count {
			findings = append(findings, finding{belowBaseline, fmt.Sprintf("%s in %s: baseline is stale: %d %s(s) recorded, %d remain; run with -write-baseline to lock in the improvement", e.Rule, e.In, e.Count, what, n)})
		}
	}
	for _, k := range order {
		ss := current[k]
		n := len(ss)
		if oldExists && n > allowed[k] {
			n = allowed[k]
		}
		if n > 0 {
			*next = append(*next, baselineEntry{Rule: ss[0].rule, In: ss[0].in, Target: ss[0].target, Count: n})
		}
		if len(ss) > allowed[k] {
			for _, s := range ss {
				text := s.text
				if allowed[k] > 0 {
					text += " (baseline allows " + strconv.Itoa(allowed[k]) + " here, found " + strconv.Itoa(len(ss)) + ")"
				}
				findings = append(findings, finding{aboveBaseline, text})
			}
		}
	}
	return findings
}

// where picks the best location for a finding: compiler-generated code has
// no position of its own.
func where(at string, f *function) string {
	switch {
	case at != "":
		return at
	case f.At != "":
		return f.At
	}
	return f.ID
}

// line strips the column from a file:line:column position, leaving the
// file:line form in which an exception names the line it covers.
func line(at string) string {
	return at[:max(strings.LastIndexByte(at, ':'), 0)]
}

func allowProblem(a allow, ruleIDs map[string]bool, today time.Time) string {
	switch {
	case !ruleIDs[a.Rule]:
		return fmt.Sprintf("unknown rule %q", a.Rule)
	case a.By == "" || a.Reason == "":
		return "by= and reason= are required"
	case a.Covers == "":
		return "the facts do not say which line it covers"
	}
	if _, ok := excuses(a); !ok {
		return "count= must be a whole number, 1 or more"
	}
	until, err := time.Parse("2006-01-02", a.Until)
	if err != nil {
		return "until= must be a date like 2027-01-31"
	}
	if today.After(until.AddDate(0, 0, 1)) {
		return fmt.Sprintf("expired on %s; fix the code or renew with human approval", a.Until)
	}
	return ""
}

// excuses returns how many violations a excuses: one unless it carries a count.
func excuses(a allow) (int, bool) {
	if a.Count == "" {
		return 1, true
	}
	n, err := strconv.Atoi(a.Count)
	return n, err == nil && n >= 1
}

func load(path string, into any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(into); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	// The file is one value: anything after it would otherwise go unread.
	if _, err := dec.Token(); err != io.EOF {
		return fmt.Errorf("%s: unexpected data after the JSON value", path)
	}
	return nil
}
