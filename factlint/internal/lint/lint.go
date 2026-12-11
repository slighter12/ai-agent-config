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
	"maps"
	"os"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// The facts are of format 5; rules, states and baselines are still of
// format 1.
const (
	format      = 1
	factsFormat = 5
)

// vias are the kinds of use the facts tell apart. The source writes two of
// them: a call of, or a reference to, a function it names (static), and
// the same of the method of an interface (interface). The front-end makes
// the third: the instances of a generic function (instance).
var vias = []string{"static", "interface", "instance"}

// written reports whether the source of the using function writes u.
func written(u use) bool {
	return u.Via == "static" || u.Via == "interface"
}

// Options selects the inputs of one run.
type Options struct {
	FactsPath string
	RulesPath string
	// StatesPath names the state file; empty checks no state. With one,
	// RulesPath may be empty: no rules are checked.
	StatesPath    string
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
	// Types are the types with constants of their own, each with the
	// fields that hold one; Writes are the places where the source gives
	// such a field a value.
	Types  []valueType `json:"types"`
	Writes []write     `json:"writes"`
}

type valueType struct {
	ID        string   `json:"id"`
	Constants []string `json:"constants"`
	Fields    []string `json:"fields"`
}

// write is one place where the source of Function gives Field a value: the
// constant Value, or one that is not known, for the reason Unknown.
type write struct {
	Field    string `json:"field"`
	Function string `json:"function"`
	At       string `json:"at"`
	Value    string `json:"value"`
	Unknown  string `json:"unknown"`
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

// unresolved is a use at At of Target, a function of an analyzed package
// that has no body.
type unresolved struct {
	At     string `json:"at"`
	Reason string `json:"reason"`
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
	// Entry is where a forbid-static-reach rule starts.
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

type stateFile struct {
	Format int     `json:"format"`
	States []state `json:"states"`
}

// A state names a type whose values only some functions may write. Writers
// maps the id of a function to the constants it may write, or to "any" for
// one that passes a value on without choosing it. A function written
// inside a listed one is covered by its row, unless it has its own.
// Fields, when given, are the fields of Type whose writes are checked;
// without it, every field of Type is. Generated lists directories whose
// writes are not checked.
type state struct {
	ID        string                     `json:"id"`
	Type      string                     `json:"type"`
	Fields    []string                   `json:"fields"`
	Generated []string                   `json:"generated"`
	Writers   map[string]json.RawMessage `json:"writers"`
	Evidence  string                     `json:"evidence"`
}

type baseline struct {
	Format     int             `json:"format"`
	Violations []baselineEntry `json:"violations"`
	// Unresolved held the unresolved calls of the removed kind forbid-reach.
	// A baseline written before it was removed has the field, empty unless
	// it baselined such a rule.
	Unresolved []json.RawMessage `json:"unresolved,omitempty"`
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
// it would have to, a note that says how much it did not see. It reads the
// inputs, checks the facts, and then takes the rules one at a time: whether
// the rule is well formed, whether the facts can check it, whether what it
// names is in the facts, and what its kind finds. Exceptions and the
// baseline then decide which of the violations are findings.
func check(opts Options) (findings []finding, notes []string, err error) {
	fc, rf, sf, base, baseExists, err := loadInputs(opts)
	if err != nil {
		return nil, nil, err
	}
	ix, err := indexFacts(fc)
	if err != nil {
		return nil, nil, err
	}
	ruleIDs := map[string]bool{}
	var violations []site
	for _, r := range rf.Rules {
		if err := validateRule(r, ruleIDs); err != nil {
			return nil, nil, err
		}
		if err := ix.checkable(r); err != nil {
			return nil, nil, err
		}
		if err := ix.checkTarget(r); err != nil {
			return nil, nil, err
		}
		switch r.Kind {
		case "forbid-use":
			found, err := ix.forbidUse(r)
			if err != nil {
				return nil, nil, err
			}
			violations = append(violations, found...)
		case "forbid-static-reach":
			found, note, err := ix.forbidStaticReach(r)
			if err != nil {
				return nil, nil, err
			}
			violations = append(violations, found...)
			notes = append(notes, note)
		}
	}
	for _, s := range sf.States {
		found, err := ix.checkState(s, ruleIDs)
		if err != nil {
			return nil, nil, err
		}
		violations = append(violations, found...)
	}
	violations, findings = except(violations, fc.Allows, ruleIDs, opts.Today)
	ratcheted, err := compare(opts, base, baseExists, violations)
	if err != nil {
		return nil, nil, err
	}
	findings = append(findings, ratcheted...)
	sort.Slice(findings, func(i, j int) bool { return findings[i].text < findings[j].text })
	return findings, notes, nil
}

// loadInputs reads the facts, the rules, the states and the baseline, which
// need not exist yet, and refuses a format this factlint does not read and a
// rules or state file that holds nothing to check. The rules file may be
// missing when a state file is given.
func loadInputs(opts Options) (fc *facts, rf *rulesFile, sf *stateFile, base *baseline, baseExists bool, err error) {
	fc, rf, sf, base = &facts{}, &rulesFile{}, &stateFile{}, &baseline{}
	if err := load(opts.FactsPath, fc); err != nil {
		// Facts of another format can hold fields that this factlint does
		// not know; that they are of another format is what to say.
		var head struct {
			Format int `json:"format"`
		}
		if data, readErr := os.ReadFile(opts.FactsPath); readErr == nil && json.Unmarshal(data, &head) == nil && head.Format != factsFormat {
			return nil, nil, nil, nil, false, fmt.Errorf("unsupported format: facts %d (want %d); write the facts again with the front-end of this factlint", head.Format, factsFormat)
		}
		return nil, nil, nil, nil, false, fmt.Errorf("facts: %w", err)
	}
	noRules := opts.StatesPath != "" && opts.RulesPath == ""
	if noRules {
		rf.Format = format
	} else if err := load(opts.RulesPath, rf); err != nil {
		return nil, nil, nil, nil, false, fmt.Errorf("rules: %w", err)
	}
	if fc.Format != factsFormat || rf.Format != format {
		return nil, nil, nil, nil, false, fmt.Errorf("unsupported format: facts %d (want %d), rules %d (want %d); write the facts again with the front-end of this factlint", fc.Format, factsFormat, rf.Format, format)
	}
	// A file without a rule checks nothing: it would pass like one whose
	// rules all hold. The same holds for a state file.
	if len(rf.Rules) == 0 && !noRules {
		return nil, nil, nil, nil, false, errors.New("rules: the file holds no rule")
	}
	if opts.StatesPath != "" {
		if err := load(opts.StatesPath, sf); err != nil {
			return nil, nil, nil, nil, false, fmt.Errorf("states: %w", err)
		} else if sf.Format != format {
			return nil, nil, nil, nil, false, fmt.Errorf("states: unsupported format %d (want %d)", sf.Format, format)
		} else if len(sf.States) == 0 {
			return nil, nil, nil, nil, false, errors.New("states: the file holds no state")
		}
	}
	baseExists = true
	if err := load(opts.BaselinePath, base); errors.Is(err, fs.ErrNotExist) {
		baseExists = false
	} else if err != nil {
		return nil, nil, nil, nil, false, fmt.Errorf("baseline: %w", err)
	} else if base.Format != format {
		return nil, nil, nil, nil, false, fmt.Errorf("baseline: unsupported format %d", base.Format)
	} else if len(base.Unresolved) > 0 {
		return nil, nil, nil, nil, false, errors.New("baseline: it counts unresolved calls, which only the rule kind forbid-reach found, and that kind was removed; delete the entries of \"unresolved\"")
	}
	return fc, rf, sf, base, baseExists, nil
}

// An index holds the facts once they are checked, by the names rules use.
type index struct {
	facts *facts
	byID  map[string]*function
	// known holds every name the facts have: records, the targets of uses,
	// and the declared functions.
	known    map[string]bool
	declared map[string]bool
	// writes holds the names that the source of some function writes a use
	// of. A use of the kinds the source writes in a body the compiler makes
	// does not count: no source can be changed to write it there.
	writes map[string]bool
	// instanceOf holds, for an instance without a record, the generic
	// function it stands for.
	instanceOf map[string]string
	aliases    map[string]string
	// instancedOf is worked out when a rule needs it; see instanced.
	instancedOf map[string][]string
}

// indexFacts checks that the facts are whole and indexes them. Facts that do not
// hold every record the front-end meant to write, or with a kind of use
// this factlint does not know, are refused.
func indexFacts(fc *facts) (*index, error) {
	// The front-end counts its records before it writes them, so a writer
	// that loses or repeats one is found out here.
	if fc.FunctionCount == nil {
		return nil, errors.New("facts: function_count is missing")
	}
	if len(fc.Functions) != *fc.FunctionCount {
		return nil, fmt.Errorf("facts: %d function records, but the front-end counted %d", len(fc.Functions), *fc.FunctionCount)
	}
	ix := &index{facts: fc, byID: map[string]*function{}, known: map[string]bool{}, declared: map[string]bool{}, writes: map[string]bool{}, instanceOf: map[string]string{}, aliases: map[string]string{}}
	for i := range fc.Functions {
		f := &fc.Functions[i]
		if ix.byID[f.ID] != nil {
			return nil, fmt.Errorf("facts: duplicate function %q", f.ID)
		}
		ix.byID[f.ID] = f
		ix.known[f.ID] = true
		for _, u := range f.Uses {
			// A kind of use that is not known would pass for one the
			// source does not write.
			if !slices.Contains(vias, u.Via) {
				return nil, fmt.Errorf("facts: %s uses %q via %q, which is no kind of use factlint knows", f.ID, u.Target, u.Via)
			}
			// A use is a call or a reference; facts that say anything else
			// are not the facts this factlint reads.
			if u.Kind != "call" && u.Kind != "ref" {
				return nil, fmt.Errorf("facts: %s uses %q as a %q, which is neither a call nor a ref", f.ID, u.Target, u.Kind)
			}
			ix.known[u.Target] = true
			if written(u) && f.Pkg != "" {
				ix.writes[u.Target] = true
			}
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
	for _, id := range fc.Declared {
		ix.known[id] = true
		ix.declared[id] = true
	}
	// An unresolved entry stands for a use of a function without a body:
	// it names the function that a use of the same place names, and there
	// are no more of them there than such uses.
	for i := range fc.Functions {
		f := &fc.Functions[i]
		uses := map[[2]string]int{}
		for _, u := range f.Uses {
			uses[[2]string{u.Target, u.At}]++
		}
		for _, n := range f.Unresolved {
			at := [2]string{n.Target, n.At}
			if uses[at]--; n.Target == "" || uses[at] < 0 {
				return nil, fmt.Errorf("facts: %s is unresolved at %q (%s), and no use there names a function without a body for it", f.ID, n.At, n.Reason)
			}
		}
	}
	pkgOf := map[string]string{}
	for _, n := range fc.Unrecorded {
		if _, listed := pkgOf[n.ID]; listed {
			return nil, fmt.Errorf("facts: %q is listed as unrecorded twice", n.ID)
		}
		if ix.byID[n.ID] != nil {
			return nil, fmt.Errorf("facts: %q has a record and is listed as unrecorded", n.ID)
		}
		pkgOf[n.ID] = n.Pkg
		if n.StandsFor != "" {
			ix.instanceOf[n.ID] = n.StandsFor
		}
	}
	for i := range fc.Functions {
		f := &fc.Functions[i]
		// A function scope holds what is written inside the function, so
		// the way out of every function must end at one that has a record.
		for g, steps := f, 0; g.Parent != ""; g, steps = ix.byID[g.Parent], steps+1 {
			if ix.byID[g.Parent] == nil {
				return nil, fmt.Errorf("facts: %s is written inside %q, which has no record", g.ID, g.Parent)
			}
			if steps == len(fc.Functions) {
				return nil, fmt.Errorf("facts: %s is written inside itself", f.ID)
			}
		}
		for _, u := range f.Uses {
			if ix.byID[u.Target] != nil {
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
	for _, a := range fc.Aliases {
		ix.aliases[a.ID] = a.StandsFor
	}
	// A write is in a body that has a record, and says either its value or
	// why that is not known.
	for _, w := range fc.Writes {
		if ix.byID[w.Function] == nil {
			return nil, fmt.Errorf("facts: the write of %q at %q is in %q, which has no record", w.Field, w.At, w.Function)
		}
		if (w.Value == "") == (w.Unknown == "") {
			return nil, fmt.Errorf("facts: the write of %q at %q does not say exactly one of its value and why that is not known", w.Field, w.At)
		}
	}
	return ix, nil
}

// validateRule refuses a rule that does not say exactly what its kind
// needs, whatever the facts hold. seen holds the ids of the rules before it.
func validateRule(r rule, seen map[string]bool) error {
	if r.ID == "" || r.Message == "" || r.Evidence == "" {
		return fmt.Errorf("rule %q: id, message, and evidence are required", r.ID)
	}
	if seen[r.ID] {
		return fmt.Errorf("rule %q: duplicate id", r.ID)
	}
	seen[r.ID] = true
	if r.Kind == "forbid-reach" {
		return fmt.Errorf("rule %q: unknown kind %q: it was removed, since it reached nearly every function of a large program; use forbid-static-reach, and forbid-use where a callback is registered", r.ID, r.Kind)
	}
	if r.Kind != "forbid-use" && r.Kind != "forbid-static-reach" {
		return fmt.Errorf("rule %q: unknown kind %q", r.ID, r.Kind)
	}
	if r.Kind == "forbid-use" && (r.Target == "" || r.Entry != "" || (r.Package == "") == (r.Function == "")) {
		return fmt.Errorf("rule %q: forbid-use takes a target and either a package or a function, and no entry", r.ID)
	}
	if r.Kind == "forbid-static-reach" && (r.Target == "" || r.Entry == "" || r.Package != "" || r.Function != "") {
		return fmt.Errorf("rule %q: %s takes an entry and a target, and no package or function", r.ID, r.Kind)
	}
	return nil
}

// checkable refuses facts that cannot check a rule: those whose uses the
// type checker did not resolve.
func (ix *index) checkable(r rule) error {
	if fe := ix.facts.Frontend; fe.Precision != "typed" {
		return fmt.Errorf("rule %q: %s needs typed facts, but the %s front-end reports %q", r.ID, r.Kind, fe.Language, fe.Precision)
	}
	return nil
}

// notInFacts is the problem of a target that no source names and that is
// not declared.
const notInFacts = "is not in the facts as a function that the source names or that is declared; if it was renamed or removed, update the rule"

// checkTarget refuses a target that the facts do not hold, and one that no
// source could ever be changed to use, so that the rule could never fail.
func (ix *index) checkTarget(r rule) error {
	if !ix.known[r.Target] {
		// No use names a method through an interface that only has it
		// from one it embeds.
		for _, m := range ix.facts.Embedded {
			if m.ID == r.Target {
				return fmt.Errorf("rule %q: target %q is the method of an interface that has it from an interface it embeds; a use names the method where it is declared, so the rule could never fail; name %q", r.ID, r.Target, m.StandsFor)
			}
		}
		return ix.missing(r.ID, "target", r.Target, notInFacts, ix.targets)
	}
	switch problem := ix.unusable(r.Target); problem {
	case "":
		return nil
	case notInFacts:
		return ix.missing(r.ID, "target", r.Target, problem, ix.targets)
	default:
		return fmt.Errorf("rule %q: target %q %s", r.ID, r.Target, problem)
	}
}

// made reports whether id is a function the compiler makes, and which
// declared function it stands for. An instance of a generic function of a
// dependency is made without a record.
func (ix *index) made(id string) (bool, string) {
	if rec := ix.byID[id]; rec != nil {
		return rec.Pkg == "", rec.StandsFor
	}
	return ix.instanceOf[id] != "", ix.instanceOf[id]
}

// unusable says why no source can be written to use id, which the facts
// hold, or returns "" when some source can: a rule on id could then fail.
func (ix *index) unusable(id string) string {
	rec := ix.byID[id]
	// No source names a function the compiler makes; it names the
	// declared function that one stands for.
	if made, standsFor := ix.made(id); made {
		problem := "is a function the compiler makes, which no source names, so the rule could never fail"
		switch other, _ := ix.made(standsFor); {
		case standsFor == "":
			problem += "; name the declared function it stands for"
		case !other && ix.unusable(standsFor) == "":
			problem += "; name " + strconv.Quote(standsFor) + ", which it stands for"
		default:
			problem += "; it stands for " + strconv.Quote(standsFor) + ", which no source can name either"
		}
		return problem
	}
	// Nor does a source write a name that only the bodies the compiler
	// makes for the instances of a generic function use: the generic body
	// writes another name at that place.
	if !ix.writes[id] {
		var names []string
		for _, name := range ix.instanced(id) {
			if ix.writes[name] {
				names = append(names, strconv.Quote(name))
			}
		}
		if len(names) > 0 {
			slices.Sort(names)
			return "is named only by the bodies the compiler makes for the instances of a generic function, which no source writes; name " + strings.Join(names, " or ") + ", which the generic function writes there"
		}
		if len(ix.instanced(id)) > 0 {
			return "is named only by the bodies the compiler makes for the instances of a generic function, which no source writes, so the rule could never fail"
		}
	}
	// A method named _ is declared, but a selector cannot name it.
	if strings.HasSuffix(id, ")._") {
		return "is a method without a name, which no source can call or reference, so the rule could never fail; to forbid what it uses, name it as the scope of a forbid-use rule"
	}
	// A source can use what is declared and what some source names, and a
	// function literal, which is named where it stands. It cannot name a
	// package initializer, an init function, or a function without a name.
	if !ix.declared[id] && !ix.writes[id] {
		if rec == nil {
			return notInFacts
		}
		if rec.Parent == "" {
			switch name := strings.TrimPrefix(id, rec.Pkg+"."); {
			case name == "init":
				return "is the initializer of package " + strconv.Quote(rec.Pkg) + ", which no source can call or reference, so the rule could never fail; to forbid what the initializers of its variables use, name the package or this function as the scope of a forbid-use rule"
			case strings.HasPrefix(name, "init#"):
				return "is an init function, which no source can call or reference, so the rule could never fail; to forbid what it uses, name it as the scope of a forbid-use rule"
			case name == "_":
				return "is a function without a name, which no source can call or reference, so the rule could never fail; to forbid what such functions use, name it as the scope of a forbid-use rule"
			}
		}
	}
	return ""
}

// instanced says, for a name that no source writes, what the generic body
// writes at a place where a body the compiler makes for an instance of it
// writes the name: the interface over a type parameter where the instance
// has it over a type argument.
func (ix *index) instanced(id string) []string {
	if ix.instancedOf == nil {
		ix.instancedOf = map[string][]string{}
		at := map[string]map[string][]use{}
		for i := range ix.facts.Functions {
			f := &ix.facts.Functions[i]
			origin := ix.byID[f.StandsFor]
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
				if !written(u) || ix.writes[u.Target] {
					continue
				}
				for _, o := range at[origin.ID][u.At] {
					if o.Via == u.Via && o.Target != u.Target && !slices.Contains(ix.instancedOf[u.Target], o.Target) {
						ix.instancedOf[u.Target] = append(ix.instancedOf[u.Target], o.Target)
					}
				}
			}
		}
	}
	return ix.instancedOf[id]
}

// missing is the error for a rule that names what the facts do not hold.
// The source can name a method through an alias of its type, and the facts
// never do: the error then says which name to write. Any other name is
// answered with the names of its kind in the facts that are most like it,
// which is how a rule finds the one spelling the facts have for an
// interface without a name.
func (ix *index) missing(rule, what, id, problem string, among func(yield func(string) bool)) error {
	if as, ok := ix.aliases[id]; ok {
		return fmt.Errorf("rule %q: %s %q names a method through an alias of its type, and the facts name a method by the type itself; name %q", rule, what, id, as)
	}
	if near := nearest(id, among); len(near) > 0 {
		problem += "; the names most like it in the facts: " + strings.Join(near, ", ")
	}
	return fmt.Errorf("rule %q: %s %q %s", rule, what, id, problem)
}

// targets yields the names offered for a target: those a rule may name,
// that some source could be written to use.
func (ix *index) targets(yield func(string) bool) {
	for id := range ix.known {
		if ix.unusable(id) == "" && !yield(id) {
			return
		}
	}
}

// records yields the id of every record.
func (ix *index) records(yield func(string) bool) {
	for i := range ix.facts.Functions {
		if !yield(ix.facts.Functions[i].ID) {
			return
		}
	}
}

// forbidUse finds the uses of the target that the source of a function in
// the rule's scope writes: a function by its id with the functions written
// inside it, or the functions whose source a package writes, or that
// package and those below it.
func (ix *index) forbidUse(r rule) ([]site, error) {
	what, scope := "function", r.Function
	if r.Function == "" {
		what, scope = "package", r.Package
	}
	parent, subtree := strings.CutSuffix(r.Package, "/...")
	var violations []site
	matched := false
	for i := range ix.facts.Functions {
		f := &ix.facts.Functions[i]
		inScope := false
		for g := f; g != nil && !inScope && r.Function != ""; g = ix.byID[g.Parent] {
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
		among := ix.records
		if r.Function == "" {
			among = func(yield func(string) bool) {
				for i := range ix.facts.Functions {
					if pkg := ix.facts.Functions[i].Pkg; pkg != "" && !yield(pkg) {
						return
					}
				}
			}
		}
		return nil, ix.missing(r.ID, what, scope, "matches no function in the facts; if it was renamed or removed, update the rule", among)
	}
	return violations, nil
}

// forbidStaticReach searches breadth first from the entry along every use,
// all of which the source writes but the instances of a generic function,
// and finds those of the target. It counts the calls it stops at instead
// of following a guess; the note says how many.
func (ix *index) forbidStaticReach(r rule) ([]site, string, error) {
	if ix.byID[r.Entry] == nil {
		return nil, "", ix.missing(r.ID, "entry", r.Entry, "is not in the facts; if it was renamed or removed, update the rule", ix.records)
	}
	var violations []site
	searched, stopped, bodiless, reflective := 0, 0, 0, 0
	parent := map[string]string{r.Entry: ""}
	for queue := []string{r.Entry}; len(queue) > 0; queue = queue[1:] {
		id := queue[0]
		f := ix.byID[id]
		var path []string
		for p := id; p != ""; p = parent[p] {
			path = append([]string{p}, path...)
		}
		for _, u := range f.Uses {
			if u.Target == r.Target {
				violations = append(violations, site{r.ID, id, u.Target, u.At,
					fmt.Sprintf("%s: %s: %s [%s -> %s]", where(u.At, f), r.ID, r.Message, strings.Join(path, " -> "), u.Target)})
			}
			if _, seen := parent[u.Target]; !seen && ix.byID[u.Target] != nil {
				parent[u.Target] = id
				queue = append(queue, u.Target)
			}
		}
		searched++
		// The instances of a generic function make its calls, each with
		// the type arguments that say what they run, and the search goes
		// through all of them.
		if slices.ContainsFunc(f.Uses, func(u use) bool { return u.Via == "instance" }) {
			continue
		}
		stopped += f.Dynamic
		reflective += f.Reflective
		// Each unresolved entry stands for a use of a function without a
		// body, which the search stops at.
		bodiless += len(f.Unresolved)
	}
	note := fmt.Sprintf("%s: searched %d function(s) from %s and did not follow %d call(s) through an interface or a function value, %d use(s) of a function without a Go body, and %d reflective call(s); what those run is not checked", r.ID, searched, r.Entry, stopped, bodiless, reflective)
	return violations, note, nil
}

// checkState finds the writes of the fields of the state's type that its
// writers table does not allow: by a function that has no row, of a
// constant that is not in the row, or of a value that is not known, unless
// the row says "any". A function written inside another has the row of the
// nearest that has one. Writes in the generated directories are not
// looked at. Anything the state names that the facts do not hold is an
// error, so that a typo cannot pass. ids holds the ids of the rules and
// states before it.
func (ix *index) checkState(s state, ids map[string]bool) ([]site, error) {
	if s.ID == "" || s.Type == "" {
		return nil, fmt.Errorf("state %q: id and type are required", s.ID)
	}
	if ids[s.ID] {
		return nil, fmt.Errorf("state %q: duplicate id", s.ID)
	}
	ids[s.ID] = true
	if fe := ix.facts.Frontend; fe.Precision != "typed" {
		return nil, fmt.Errorf("state %q: needs typed facts, but the %s front-end reports %q", s.ID, fe.Language, fe.Precision)
	}
	unknown := func(what, id, problem string, among func(yield func(string) bool)) error {
		if near := nearest(id, among); len(near) > 0 {
			problem += "; the names most like it in the facts: " + strings.Join(near, ", ")
		}
		return fmt.Errorf("state %q: %s %q %s", s.ID, what, id, problem)
	}
	i := slices.IndexFunc(ix.facts.Types, func(t valueType) bool { return t.ID == s.Type })
	if i < 0 {
		return nil, unknown("type", s.Type, "is not in the facts as a type with constants; if it was renamed or removed, update the state", func(yield func(string) bool) {
			for _, t := range ix.facts.Types {
				if !yield(t.ID) {
					return
				}
			}
		})
	}
	typ := ix.facts.Types[i]
	// The fields checked: those the state names, each a field of its type,
	// or every field of the type. A state that watches no field could
	// never fail.
	fields := typ.Fields
	if s.Fields != nil {
		fields = s.Fields
	}
	for _, f := range s.Fields {
		if slices.Contains(typ.Fields, f) {
			continue
		}
		for _, other := range ix.facts.Types {
			if slices.Contains(other.Fields, f) {
				return nil, fmt.Errorf("state %q: field %q holds a %s, not a %s", s.ID, f, other.ID, s.Type)
			}
		}
		return nil, unknown("field", f, "is not in the facts as a field of "+s.Type+"; if it was renamed or removed, update the state", slices.Values(typ.Fields))
	}
	if len(fields) == 0 {
		return nil, fmt.Errorf("state %q: no field of %s is in the facts, so the state could never fail; name a type that a field of a struct holds", s.ID, s.Type)
	}
	rows := map[string][]string{}
	for _, fn := range slices.Sorted(maps.Keys(s.Writers)) {
		raw := s.Writers[fn]
		if ix.byID[fn] == nil {
			return nil, unknown("writer", fn, "is not in the facts as a function; if it was renamed or removed, update the state", ix.records)
		}
		var values []string
		if string(raw) == `"any"` {
			values = nil
		} else if err := json.Unmarshal(raw, &values); err != nil || values == nil {
			return nil, fmt.Errorf("state %q: writer %q takes a list of constants or \"any\"", s.ID, fn)
		}
		for _, v := range values {
			if !slices.Contains(typ.Constants, v) {
				return nil, unknown("constant", v, "is not in the facts as a constant of "+s.Type+"; if it was renamed or removed, update the state", slices.Values(typ.Constants))
			}
		}
		rows[fn] = values
	}
	var violations []site
	for _, w := range ix.facts.Writes {
		if !slices.Contains(fields, w.Field) || slices.ContainsFunc(s.Generated, func(dir string) bool { return strings.HasPrefix(w.At, strings.TrimSuffix(dir, "/")+"/") }) {
			continue
		}
		writer, row, listed := w.Function, []string(nil), false
		for f := ix.byID[w.Function]; f != nil && !listed; f = ix.byID[f.Parent] {
			writer = f.ID
			row, listed = rows[f.ID]
		}
		var problem string
		switch {
		case !listed:
			problem = fmt.Sprintf("%s is no writer of %s; add it to the state's writers or move the write", w.Function, s.Type)
		case row == nil:
		case w.Unknown != "":
			problem = fmt.Sprintf("%s writes a value that is not known (%s); write a constant, or list the writer as \"any\" if it only passes a value on", writer, w.Unknown)
		case !slices.Contains(row, w.Value):
			problem = fmt.Sprintf("%s may not write %s", writer, w.Value)
		}
		if problem != "" {
			violations = append(violations, site{s.ID, w.Function, w.Field, w.At,
				fmt.Sprintf("%s: %s: %s [%s -> %s]", w.At, s.ID, problem, w.Function, w.Field)})
		}
	}
	return violations, nil
}

// except matches violations with the exceptions. An exception excuses as
// many violations of its rule on its line as its count says, the first ones
// in the order of the facts; the rest stay. A violation without a position
// is on no line, so no exception excuses it. It returns the violations that
// stay, and a finding for each exception that is invalid, unused, or
// excuses more than its line has.
func except(violations []site, allows []allow, ruleIDs map[string]bool, today time.Time) (kept []site, findings []finding) {
	room := make([]int, len(allows))
	for i, a := range allows {
		if allowProblem(a, ruleIDs, today) == "" {
			room[i], _ = excuses(a)
		}
	}
	excused := make([]int, len(allows))
	kept = violations[:0]
	for _, v := range violations {
		suppressed, full := false, -1
		for i, a := range allows {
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
				v.text += fmt.Sprintf(" (the exception at %s excuses %d on this line)", allows[full].At, room[full])
			}
			kept = append(kept, v)
		}
	}
	for i, a := range allows {
		switch p := allowProblem(a, ruleIDs, today); {
		case p != "":
			findings = append(findings, finding{exceptionProblem, fmt.Sprintf("%s: invalid exception: %s", a.At, p)})
		case excused[i] == 0:
			findings = append(findings, finding{exceptionProblem, fmt.Sprintf("%s: unused exception for %s: remove it", a.At, a.Rule)})
		case excused[i] < room[i]:
			findings = append(findings, finding{exceptionProblem, fmt.Sprintf("%s: exception for %s excuses %d violations but its line has only %d: lower count= to %d", a.At, a.Rule, room[i], excused[i], excused[i])})
		}
	}
	return kept, findings
}

// compare compares the violations with the baseline, and with
// -write-baseline writes the baseline anew: it records everything when it
// creates the file and locks in improvements when it updates one. Growth
// past an existing baseline is never written, so it stays a finding.
func compare(opts Options, base *baseline, baseExists bool, violations []site) ([]finding, error) {
	next := baseline{Format: format, Violations: []baselineEntry{}}
	ratcheted := ratchet(violations, base.Violations, baseExists, &next.Violations)
	if !opts.WriteBaseline {
		return ratcheted, nil
	}
	out, err := json.MarshalIndent(next, "", "  ")
	if err != nil {
		return nil, err
	}
	if err := os.WriteFile(opts.BaselinePath, append(out, '\n'), 0o644); err != nil {
		return nil, fmt.Errorf("baseline: %w", err)
	}
	kept := ratcheted[:0]
	for _, f := range ratcheted {
		if baseExists && f.kind == aboveBaseline {
			kept = append(kept, f)
		}
	}
	return kept, nil
}

// ratchet compares current sites with the baseline. Counts above the baseline
// are findings; counts below it are findings too, so the baseline can only
// shrink. next receives the baseline a write would store: never more than the
// old one when it exists.
func ratchet(sites []site, old []baselineEntry, oldExists bool, next *[]baselineEntry) []finding {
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
			findings = append(findings, finding{belowBaseline, fmt.Sprintf("%s in %s: baseline is stale: %d violation(s) recorded, %d remain; run with -write-baseline to lock in the improvement", e.Rule, e.In, e.Count, n)})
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
