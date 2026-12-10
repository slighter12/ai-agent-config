// Package lint evaluates rules over facts. Facts are produced by a
// language front-end; this package never reads source code.
package lint

import (
	"bytes"
	"cmp"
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
	"unicode"
	"unicode/utf8"
)

// The facts are of format 3; rules and baselines are still of format 1.
const (
	format      = 1
	factsFormat = 3
)

// vias are the kinds of use the facts tell apart. The source writes two of
// them: a call of, or a reference to, a function it names (static), and
// the same of the method of an interface (interface). The front-end makes
// the others: the methods an interface call may run (impl), the methods a
// value carries into an interface (convert), the functions a call through a
// function value may run (funcvalue), the package initializer (init), and
// the instances of a generic function (instance).
var vias = []string{"static", "interface", "impl", "convert", "funcvalue", "init", "instance"}

// written reports whether the source of the using function writes u.
func written(u use) bool {
	return u.Via == "static" || u.Via == "interface"
}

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
	// Declared are the functions that exist to be named, used or not: those
	// the analyzed packages declare, and those with an exported name that
	// the other loaded packages declare. A rule may name one that nothing
	// uses.
	Declared []string `json:"declared"`
	// Embedded are the methods that the interfaces those packages declare
	// by name have from the interfaces they embed, each with the method as
	// declared, which a use names. Of a package that was not analyzed, only
	// methods with an exported name are listed.
	Embedded []embedded `json:"embedded"`
	// Aliases are the names that the source can give a method through
	// another name of its type, each with the method as declared, which is
	// the name the facts use.
	Aliases []embedded `json:"aliases"`
	Allows  []allow    `json:"allows"`
}

type embedded struct {
	ID        string `json:"id"`
	StandsFor string `json:"stands_for"`
}

type unrecorded struct {
	ID  string `json:"id"`
	Pkg string `json:"pkg"`
	// StandsFor is the generic function that an instance without a record
	// stands for.
	StandsFor string `json:"stands_for"`
}

type function struct {
	ID string `json:"id"`
	// Pkg is the package whose source writes the body. A body the compiler
	// makes, such as a wrapper or an instance of a generic function, has
	// none.
	Pkg string `json:"pkg"`
	// Parent is the function between whose braces the source writes this
	// one: that around a function literal.
	Parent string `json:"parent"`
	// StandsFor is the declared function that a body the compiler makes
	// stands for, when there is one.
	StandsFor string `json:"stands_for"`
	At        string `json:"at"`
	// Dynamic counts the calls in the body through an interface or a
	// function value: those whose callee the type checker does not know.
	Dynamic int `json:"dynamic_calls"`
	// Reflective counts the calls in the body that reflection makes.
	Reflective int          `json:"reflective_calls"`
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
	ID   string `json:"id"`
	Kind string `json:"kind"`
	// Entry is where a forbid-reach or forbid-static-reach rule starts.
	Entry string `json:"entry"`
	// Package or Function is the scope of a forbid-use rule: a package by
	// its import path, with /... for the packages below it too, or one
	// function by its id.
	Package  string `json:"package"`
	Function string `json:"function"`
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
// not contain. Findings go to stdout; errors and notes go to stderr.
func Run(opts Options, stdout, stderr io.Writer) int {
	findings, notes, err := check(opts)
	if err != nil {
		fmt.Fprintf(stderr, "factlint: %v\n", err)
		return 2
	}
	for _, n := range notes {
		fmt.Fprintf(stderr, "factlint: note: %s\n", n)
	}
	for _, f := range findings {
		fmt.Fprintln(stdout, f.text)
	}
	if len(findings) > 0 {
		return 1
	}
	return 0
}

// check returns the findings and, for each rule that cannot see everything
// it would have to, a note that says how much it did not see.
func check(opts Options) (findings []finding, notes []string, err error) {
	var fc facts
	if err := load(opts.FactsPath, &fc); err != nil {
		return nil, nil, fmt.Errorf("facts: %w", err)
	}
	var rf rulesFile
	if err := load(opts.RulesPath, &rf); err != nil {
		return nil, nil, fmt.Errorf("rules: %w", err)
	}
	if fc.Format != factsFormat || rf.Format != format {
		return nil, nil, fmt.Errorf("unsupported format: facts %d (want %d), rules %d (want %d)", fc.Format, factsFormat, rf.Format, format)
	}
	// A file without a rule checks nothing: it would pass like one whose
	// rules all hold.
	if len(rf.Rules) == 0 {
		return nil, nil, errors.New("rules: the file holds no rule")
	}
	var base baseline
	baseExists := true
	if err := load(opts.BaselinePath, &base); errors.Is(err, fs.ErrNotExist) {
		baseExists = false
	} else if err != nil {
		return nil, nil, fmt.Errorf("baseline: %w", err)
	} else if base.Format != format {
		return nil, nil, fmt.Errorf("baseline: unsupported format %d", base.Format)
	}

	// The front-end counts its records before it writes them, so a writer
	// that loses or repeats one is found out here.
	if fc.FunctionCount == nil {
		return nil, nil, errors.New("facts: function_count is missing")
	}
	if len(fc.Functions) != *fc.FunctionCount {
		return nil, nil, fmt.Errorf("facts: %d function records, but the front-end counted %d", len(fc.Functions), *fc.FunctionCount)
	}
	byID := map[string]*function{}
	known := map[string]bool{}
	for i := range fc.Functions {
		f := &fc.Functions[i]
		if byID[f.ID] != nil {
			return nil, nil, fmt.Errorf("facts: duplicate function %q", f.ID)
		}
		byID[f.ID] = f
		known[f.ID] = true
		for _, u := range f.Uses {
			// A kind of use that is not known would pass for one the
			// source does not write.
			if !slices.Contains(vias, u.Via) {
				return nil, nil, fmt.Errorf("facts: %s uses %q via %q, which is no kind of use factlint knows", f.ID, u.Target, u.Via)
			}
			// A use is a call or a reference; facts that say anything else
			// are not the facts this factlint reads.
			if u.Kind != "call" && u.Kind != "ref" {
				return nil, nil, fmt.Errorf("facts: %s uses %q as a %q, which is neither a call nor a ref", f.ID, u.Target, u.Kind)
			}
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
		return nil, nil, errors.New("facts: packages is missing or empty")
	}
	analyzed := map[string]bool{}
	for _, p := range fc.Packages {
		analyzed[p] = true
	}
	declared := map[string]bool{}
	for _, id := range fc.Declared {
		known[id] = true
		declared[id] = true
	}
	// writes holds the names that the source of some function writes a use
	// of. A body the compiler makes for an instance of a generic function
	// writes, at a place of the generic body, the interface over a type
	// argument where the source writes it over the type parameter:
	// instanced says, for such a name that no source writes, what the
	// generic body writes there instead. It is worked out when a rule needs
	// it.
	writes := map[string]bool{}
	for i := range fc.Functions {
		if f := &fc.Functions[i]; f.Pkg != "" {
			for _, u := range f.Uses {
				if written(u) {
					writes[u.Target] = true
				}
			}
		}
	}
	var instancedOf map[string][]string
	instanced := func(id string) []string {
		if instancedOf == nil {
			instancedOf = map[string][]string{}
			at := map[string]map[string][]use{}
			for i := range fc.Functions {
				f := &fc.Functions[i]
				origin := byID[f.StandsFor]
				if f.Pkg != "" || origin == nil {
					continue
				}
				if at[origin.ID] == nil {
					at[origin.ID] = map[string][]use{}
					for _, u := range origin.Uses {
						if written(u) && u.At != "" {
							at[origin.ID][u.At] = append(at[origin.ID][u.At], u)
						}
					}
				}
				for _, u := range f.Uses {
					if !written(u) || writes[u.Target] {
						continue
					}
					for _, o := range at[origin.ID][u.At] {
						if o.Via == u.Via && o.Target != u.Target && !slices.Contains(instancedOf[u.Target], o.Target) {
							instancedOf[u.Target] = append(instancedOf[u.Target], o.Target)
						}
					}
				}
			}
		}
		return instancedOf[id]
	}
	pkgOf := map[string]string{}
	instanceOf := map[string]string{}
	for _, n := range fc.Unrecorded {
		if _, listed := pkgOf[n.ID]; listed {
			return nil, nil, fmt.Errorf("facts: %q is listed as unrecorded twice", n.ID)
		}
		if byID[n.ID] != nil {
			return nil, nil, fmt.Errorf("facts: %q has a record and is listed as unrecorded", n.ID)
		}
		pkgOf[n.ID] = n.Pkg
		if n.StandsFor != "" {
			instanceOf[n.ID] = n.StandsFor
		}
	}
	for i := range fc.Functions {
		f := &fc.Functions[i]
		// A function scope holds what is written inside the function, so
		// the way out of every function must end at one that has a record.
		for g, steps := f, 0; g.Parent != ""; g, steps = byID[g.Parent], steps+1 {
			if byID[g.Parent] == nil {
				return nil, nil, fmt.Errorf("facts: %s is written inside %q, which has no record", g.ID, g.Parent)
			}
			if steps == len(fc.Functions) {
				return nil, nil, fmt.Errorf("facts: %s is written inside itself", f.ID)
			}
		}
		for _, u := range f.Uses {
			if byID[u.Target] != nil {
				continue
			}
			pkg, listed := pkgOf[u.Target]
			if !listed {
				return nil, nil, fmt.Errorf("facts: %s uses %q, which has no record and is not listed as unrecorded; the front-end left it out", f.ID, u.Target)
			}
			if analyzed[pkg] && !slices.ContainsFunc(f.Unresolved, func(n unresolved) bool { return n.Target == u.Target && n.At == u.At }) {
				return nil, nil, fmt.Errorf("facts: %s uses %q of the analyzed package %q, which has no record and is not unresolved there; the front-end left it out", f.ID, u.Target, pkg)
			}
		}
	}

	// A rule that names what the facts do not hold is an error. The source
	// can name a method through an alias of its type, and the facts never
	// do: the error then says which name to write. Any other name is
	// answered with the names of its kind in the facts that are most like
	// it, which is how a rule finds the one spelling the facts have for an
	// interface without a name.
	aliases := map[string]string{}
	for _, a := range fc.Aliases {
		aliases[a.ID] = a.StandsFor
	}
	missing := func(rule, what, id, problem string, among func(yield func(string) bool)) error {
		if as, ok := aliases[id]; ok {
			return fmt.Errorf("rule %q: %s %q names a method through an alias of its type, and the facts name a method by the type itself; name %q", rule, what, id, as)
		}
		if near := nearest(id, among); len(near) > 0 {
			problem += "; the names most like it in the facts: " + strings.Join(near, ", ")
		}
		return fmt.Errorf("rule %q: %s %q %s", rule, what, id, problem)
	}
	// A name is offered for a target only if every kind of rule takes it:
	// no function the compiler makes, and no name that only the bodies it
	// makes write.
	targets := func(yield func(string) bool) {
		for id := range known {
			rec := byID[id]
			takes := rec != nil && rec.Pkg != "" || rec == nil && instanceOf[id] == "" && (writes[id] || declared[id] && len(instanced(id)) == 0)
			if takes && !yield(id) {
				return
			}
		}
	}
	records := func(yield func(string) bool) {
		for i := range fc.Functions {
			if !yield(fc.Functions[i].ID) {
				return
			}
		}
	}

	ruleIDs := map[string]bool{}
	var violations, unresolvedSites []site
	for _, r := range rf.Rules {
		if r.ID == "" || r.Message == "" || r.Evidence == "" {
			return nil, nil, fmt.Errorf("rule %q: id, message, and evidence are required", r.ID)
		}
		if ruleIDs[r.ID] {
			return nil, nil, fmt.Errorf("rule %q: duplicate id", r.ID)
		}
		ruleIDs[r.ID] = true
		if !slices.Contains([]string{"forbid-use", "forbid-static-reach", "forbid-reach"}, r.Kind) {
			return nil, nil, fmt.Errorf("rule %q: unknown kind %q", r.ID, r.Kind)
		}
		if r.Kind == "forbid-use" && (r.Target == "" || r.Entry != "" || (r.Package == "") == (r.Function == "")) {
			return nil, nil, fmt.Errorf("rule %q: forbid-use takes a target and either a package or a function, and no entry", r.ID)
		}
		if r.Kind != "forbid-use" && (r.Target == "" || r.Entry == "" || r.Package != "" || r.Function != "") {
			return nil, nil, fmt.Errorf("rule %q: %s takes an entry and a target, and no package or function", r.ID, r.Kind)
		}
		if fc.Frontend.Precision != "typed" {
			return nil, nil, fmt.Errorf("rule %q: %s needs typed facts, but the %s front-end reports %q", r.ID, r.Kind, fc.Frontend.Language, fc.Frontend.Precision)
		}
		if !known[r.Target] {
			// No use names a method through an interface that only has it
			// from one it embeds.
			for _, m := range fc.Embedded {
				if m.ID == r.Target {
					return nil, nil, fmt.Errorf("rule %q: target %q is the method of an interface that has it from an interface it embeds; a use names the method where it is declared, so the rule could never fail; name %q", r.ID, r.Target, m.StandsFor)
				}
			}
			return nil, nil, missing(r.ID, "target", r.Target, "is not in the facts; if it was renamed or removed, update the rule", targets)
		}

		// The kinds that keep to what the source writes can never find a use
		// of a function that no source names: the compiler makes it, and
		// the source names the declared function it stands for. An instance
		// of a generic function of a dependency is made without a record.
		made, standsFor := instanceOf[r.Target] != "", instanceOf[r.Target]
		if rec := byID[r.Target]; rec != nil {
			made, standsFor = rec.Pkg == "", rec.StandsFor
		}
		if r.Kind != "forbid-reach" && made {
			name := "the declared function it stands for"
			if standsFor != "" {
				name = strconv.Quote(standsFor) + ", which it stands for"
			}
			return nil, nil, fmt.Errorf("rule %q: target %q is a function the compiler makes, which no source names, so the rule could never fail; name %s", r.ID, r.Target, name)
		}
		// So can they never find a use that only those bodies write: the
		// generic body writes another name at that place.
		if r.Kind != "forbid-reach" && !writes[r.Target] && len(instanced(r.Target)) > 0 {
			var names []string
			for _, name := range instanced(r.Target) {
				names = append(names, strconv.Quote(name))
			}
			slices.Sort(names)
			return nil, nil, fmt.Errorf("rule %q: target %q is named only by the bodies the compiler makes for the instances of a generic function, which no source writes; name %s, which the generic function writes there", r.ID, r.Target, strings.Join(names, " or "))
		}

		if r.Kind == "forbid-use" {
			// The scope is a function by its id with the functions written
			// inside it, or the functions whose source a package writes, or
			// that package and those below it.
			what, scope := "function", r.Function
			if r.Function == "" {
				what, scope = "package", r.Package
			}
			parent, subtree := strings.CutSuffix(r.Package, "/...")
			matched := false
			for i := range fc.Functions {
				f := &fc.Functions[i]
				inScope := false
				for g := f; g != nil && !inScope && r.Function != ""; g = byID[g.Parent] {
					inScope = g.ID == r.Function
				}
				if r.Function == "" {
					inScope = f.Pkg != "" && (f.Pkg == r.Package || subtree && (f.Pkg == parent || strings.HasPrefix(f.Pkg, parent+"/")))
				}
				if !inScope {
					continue
				}
				matched = true
				for _, u := range f.Uses {
					if u.Target == r.Target && written(u) {
						violations = append(violations, site{r.ID, f.ID, u.Target, u.At,
							fmt.Sprintf("%s: %s: %s [%s -> %s]", where(u.At, f), r.ID, r.Message, f.ID, u.Target)})
					}
				}
			}
			if !matched {
				among := records
				if r.Function == "" {
					among = func(yield func(string) bool) {
						for i := range fc.Functions {
							if pkg := fc.Functions[i].Pkg; pkg != "" && !yield(pkg) {
								return
							}
						}
					}
				}
				return nil, nil, missing(r.ID, what, scope, "matches no function in the facts; if it was renamed or removed, update the rule", among)
			}
			continue
		}

		if byID[r.Entry] == nil {
			return nil, nil, missing(r.ID, "entry", r.Entry, "is not in the facts; if it was renamed or removed, update the rule", records)
		}
		// forbid-reach follows every use. forbid-static-reach follows only
		// what the source writes and the instances of a generic function,
		// and counts the calls it stops at instead of following a guess.
		static := r.Kind == "forbid-static-reach"
		stopped, bodiless, reflective := 0, 0, 0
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
				if static && !written(u) && u.Via != "instance" {
					continue
				}
				if u.Target == r.Target {
					violations = append(violations, site{r.ID, id, u.Target, u.At,
						fmt.Sprintf("%s: %s: %s [%s -> %s]", where(u.At, f), r.ID, r.Message, strings.Join(path, " -> "), u.Target)})
				}
				if _, seen := parent[u.Target]; !seen && byID[u.Target] != nil {
					parent[u.Target] = id
					queue = append(queue, u.Target)
				}
			}
			if static {
				// The instances of a generic function make its calls, each
				// with the type arguments that say what they run, and the
				// search goes through all of them.
				if slices.ContainsFunc(f.Uses, func(u use) bool { return u.Via == "instance" }) {
					continue
				}
				stopped += f.Dynamic
				reflective += f.Reflective
				for _, u := range f.Unresolved {
					if u.Target != "" {
						bodiless++
					}
				}
				continue
			}
			for _, u := range f.Unresolved {
				unresolvedSites = append(unresolvedSites, site{r.ID, id, "", u.At,
					fmt.Sprintf("%s: %s: cannot tell what is called here (%s), so the rule cannot be proven [%s]", where(u.At, f), r.ID, u.Reason, strings.Join(path, " -> "))})
			}
		}
		if static {
			notes = append(notes, fmt.Sprintf("%s: searched %d function(s) from %s and did not follow %d call(s) through an interface or a function value, %d use(s) of a function without a Go body, and %d reflective call(s); what those run is not checked", r.ID, len(parent), r.Entry, stopped, bodiless, reflective))
		}
	}

	// An exception excuses as many violations of its rule on its line as its
	// count says, the first ones in the order of the facts; the rest stay
	// findings. A violation without a position is on no line, so no
	// exception excuses it.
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
			return nil, nil, err
		}
		if err := os.WriteFile(opts.BaselinePath, append(out, '\n'), 0o644); err != nil {
			return nil, nil, fmt.Errorf("baseline: %w", err)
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
	return findings, notes, nil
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

// nearest returns, quoted, the three names among the given ones that are
// most like id, the nearest first. How far a name is from id is the number
// of characters that one of the two has and the other has not, wherever
// they stand: the same parts in another order, as in an interface that
// lists its methods another way, are no distance at all. A name further
// away than half the length of id is not like it. A name that is id but
// for the paths that the names not exported of an interface or a struct
// are written with is like it however long the paths are, and when there
// are such names, only they are.
func nearest(id string, among func(yield func(string) bool)) []string {
	var has [256]int
	for i := range len(id) {
		has[id[i]]++
	}
	far := map[string]int{}
	var names, unqualified []string
	for name := range among {
		if _, seen := far[name]; seen {
			continue
		}
		left, distance := has, 0
		for i := range len(name) {
			if left[name[i]]--; left[name[i]] < 0 {
				distance++
			}
		}
		for _, n := range left {
			distance += max(n, 0)
		}
		if far[name] = distance; 2*distance <= len(id) {
			names = append(names, name)
		}
		if name != id && bare(name) == bare(id) {
			unqualified = append(unqualified, name)
		}
	}
	if len(unqualified) > 0 {
		names = unqualified
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(far[a]-far[b], strings.Compare(a, b))
	})
	names = names[:min(len(names), 3)]
	for i, name := range names {
		names[i] = strconv.Quote(name)
	}
	return names
}

// bare writes id with each member of an interface or a struct, which
// starts after "{" or "; ", without the path of its package when its name
// is not exported.
func bare(id string) string {
	var out strings.Builder
	for i := 0; i < len(id); i++ {
		if i > 0 && id[i-1] == '{' || strings.HasSuffix(id[:i], "; ") {
			member := id[i:]
			if end := strings.IndexAny(member, "( ;}"); end >= 0 {
				member = member[:end]
			}
			if dot := strings.LastIndexByte(member, '.'); dot >= 0 {
				if r, _ := utf8.DecodeRuneInString(member[dot+1:]); !unicode.IsUpper(r) {
					out.WriteString(member[dot+1:])
					i += len(member) - 1
					continue
				}
			}
		}
		out.WriteByte(id[i])
	}
	return out.String()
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
