// Package extract turns a Go module into factlint facts: one record per
// function body listing every function it calls or takes the value of.
//
// Every use says which kind it is. Two kinds are what the source writes and
// the type checker knows for certain: a use of a function the source names,
// and a use of the method of an interface.
//
// Of the other kinds, Run writes the instances of a generic function always,
// and the derived uses below only when asked for them (see
// Facts.DerivedUses). They over-approximate on purpose. An interface call is
// also linked to the method of every type that implements the interface, of
// those methods that have come up: the methods the loaded packages declare
// on types that are not generic, and the methods of an instance of a
// generic type that some recorded body uses, converts or hands over. A
// call through a function value is linked to every function of the same
// signature whose value is taken somewhere in those packages, since a value
// that is never taken cannot be the callee. With the derived uses, a call
// that cannot be linked to anything is reported as unresolved instead of
// being dropped.
//
// A value converted to an interface carries its methods with it, and those
// of every type reflection finds inside it; all are linked from the function
// that converts it, since from then on any code may call them. Every
// function is linked to its package initializer, which runs first. A
// generic function is linked to its instances, which say what its type
// parameters stand for, with the derived uses or without.
//
// Known limit: dependencies are loaded without bodies. Code that a
// dependency calls back (a function value, or a method of a value or of a
// type argument handed to it) is reachable only from the function that
// hands it over, and a function of the analyzed packages that only a
// dependency calls is not reachable at all.
package extract

import (
	"bytes"
	"errors"
	"fmt"
	"go/token"
	"go/types"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/ssa"
	"golang.org/x/tools/go/ssa/ssautil"
)

// Facts is the factlint facts document, format 3.
type Facts struct {
	Format   int      `json:"format"`
	Frontend Frontend `json:"frontend"`
	// DerivedUses says whether the facts hold the uses the front-end
	// derives, those that only forbid-reach follows: the methods an
	// interface call may run (impl), the methods a value carries into an
	// interface (convert), the functions a call through a function value
	// may run (funcvalue), and the package initializers (init); with them,
	// the calls the front-end cannot link (the unresolved calls without a
	// target) and the uses of functions without a body that only those uses
	// name. Without them, everything else is the same.
	DerivedUses bool `json:"derived_uses"`
	// Packages are the analyzed packages: every function of theirs that has
	// a body has a record. FunctionCount is the number of records, so that
	// a reader can tell when one was lost on the way.
	Packages      []string   `json:"packages"`
	FunctionCount int        `json:"function_count"`
	Functions     []Function `json:"functions"`
	// Unrecorded lists every function that a use names and no record
	// describes.
	Unrecorded []Unrecorded `json:"unrecorded"`
	// Declared lists every function that exists to be named, used or not:
	// the functions and methods the analyzed packages declare, the methods
	// of the interfaces they declare or write without a name, and the
	// method of the builtin error. Of every other loaded package (each one
	// they import, directly or not), only the functions and methods with an
	// exported name are listed.
	Declared []string `json:"declared"`
	// Embedded lists every method that an interface those packages declare
	// by name has from an interface it embeds; of a package that is not
	// analyzed, only methods with an exported name. No use names a method
	// that way. An interface without a name is not listed for the methods
	// it has from one it embeds.
	Embedded []Embedded `json:"embedded"`
	// Aliases lists the names that the source can give a method and that
	// no use has: those through another name of its type, an alias. Of a
	// package that is not analyzed, only exported names are listed.
	Aliases []Alias `json:"aliases"`
	Allows  []Allow `json:"allows"`
}

// Alias is a method named through another name of its type. StandsFor is
// the method as declared, which is what a use names.
type Alias struct {
	ID        string `json:"id"`
	StandsFor string `json:"stands_for"`
}

// Embedded is the method that an interface has from an interface it embeds,
// named through the interface that has it. StandsFor is the method as the
// embedded interface declares it, which is what a use names.
type Embedded struct {
	ID        string `json:"id"`
	StandsFor string `json:"stands_for"`
}

// Unrecorded is a function without a record. Pkg is the package it belongs
// to: the one that declares it or the generic function it is an instance
// of. The method of an interface, which is no function body anywhere, has
// none. A reader expects no record of a function of a package that was not
// analyzed, nor of one that has no body and is unresolved where it is used.
// StandsFor is the generic function that an instance stands for: the
// compiler makes an instance, with or without a record, and no source names
// it.
type Unrecorded struct {
	ID        string `json:"id"`
	Pkg       string `json:"pkg"`
	StandsFor string `json:"stands_for,omitempty"`
}

// Frontend names the producer and how far its facts can be trusted.
type Frontend struct {
	Language  string `json:"language"`
	Precision string `json:"precision"`
	Build     Build  `json:"build"`
}

// Build is the one build configuration the facts describe, as the go command
// reports it. Files that its build constraints exclude were not analyzed.
type Build struct {
	GOOS   string   `json:"goos"`
	GOARCH string   `json:"goarch"`
	Cgo    bool     `json:"cgo"`
	Tags   []string `json:"tags"`
}

// Function is one function body. Pkg is the package whose source writes it:
// that of a declared function, of the function around a function literal,
// and of the package-level variables a package initializer sets. A body the
// compiler makes (a wrapper, an instance of a generic function) is written
// in no package. Dynamic counts the calls in the body whose callee the type
// checker does not know: those through an interface or a function value.
type Function struct {
	ID  string `json:"id"`
	Pkg string `json:"pkg,omitempty"`
	// Parent is the function between whose braces this one is written: the
	// one around a function literal or around the body of a loop over an
	// iterator function.
	Parent string `json:"parent,omitempty"`
	// StandsFor is the declared function that a body the compiler makes
	// stands for: the generic function of an instance, the method that a
	// wrapper calls.
	StandsFor string `json:"stands_for,omitempty"`
	At        string `json:"at"`
	Dynamic   int    `json:"dynamic_calls,omitempty"`
	// Reflective counts the calls in the body that reflection makes.
	Reflective int          `json:"reflective_calls,omitempty"`
	Uses       []Use        `json:"uses"`
	Unresolved []Unresolved `json:"unresolved"`
}

// Use is a call of Target or a reference to it as a value. Via says which
// kind of use it is, whatever Target is. The source writes two kinds: a
// use of a function it names (static), and one of the method of an
// interface (interface). The others are made here: a method that an
// interface call may run (impl), a method that a value carries into an
// interface (convert), a function that a call through a function value may
// run (funcvalue), the package initializer (init), and an instance of the
// generic function that has the use (instance).
type Use struct {
	Target string `json:"target"`
	At     string `json:"at"`
	Kind   string `json:"kind"`
	Via    string `json:"via"`
}

// Unresolved is a call whose callee the extractor could not determine.
// Target is set when the reason is that the function a use at At names has
// no body.
type Unresolved struct {
	At     string `json:"at"`
	Reason string `json:"reason"`
	Target string `json:"target"`
}

// Allow is a //factlint:allow comment, passed through unvalidated. Covers is
// the one line, as file:line, whose uses it excuses: its own line when it
// trails code, the next line when it stands alone. Count is how many uses on
// that line it excuses; empty means one.
type Allow struct {
	At     string `json:"at"`
	Covers string `json:"covers"`
	Rule   string `json:"rule"`
	Count  string `json:"count"`
	Until  string `json:"until"`
	By     string `json:"by"`
	Reason string `json:"reason"`
}

const allowPrefix = "//factlint:allow"

// Run extracts facts for the programs matching patterns under dir, built
// with the given build tags, with the derived uses or without them (see
// Facts.DerivedUses): those packages plus every package of the main
// module they import, directly or not. Code that no selected program links,
// such as mocks used only by tests, cannot run in those programs and is left
// out. Run fails when any package has a load or type error, because facts
// from a partially typed program would silently miss calls.
//
// Run works in phases, each of which hands the next what it found: load
// reads and builds the program; search finds the functions to record, and
// is done before anything looks at what it found; nameFunctions settles
// the id of each; record reads each body, the uses its source writes from
// the syntax and the type checker, the rest from the compiler's
// instructions; declarations lists what a rule may name; exceptions reads
// the //factlint:allow comments.
func Run(dir string, tags, patterns []string, derived bool) (*Facts, error) {
	p, err := load(dir, tags, patterns)
	if err != nil {
		return nil, err
	}
	found := search(p, derived)
	names, err := nameFunctions(p, found)
	if err != nil {
		return nil, err
	}
	recs, err := record(p, found, names, derived)
	if err != nil {
		return nil, err
	}
	facts := &Facts{Format: 3, Frontend: Frontend{Language: "go", Precision: "typed", Build: p.build}, DerivedUses: derived, Packages: []string{}, Functions: []Function{}, Unrecorded: []Unrecorded{}, Declared: []string{}, Embedded: []Embedded{}, Aliases: []Alias{}, Allows: []Allow{}}
	for _, pkg := range p.analyzed {
		facts.Packages = append(facts.Packages, pkg.PkgPath)
	}
	sort.Strings(facts.Packages)
	facts.Functions, facts.Unrecorded = recs.list()
	facts.FunctionCount = len(facts.Functions)
	facts.Declared, facts.Embedded, facts.Aliases = declarations(p, names.spell)
	// A name that could not be written is found out before any facts are.
	if names.spell.err != nil {
		return nil, names.spell.err
	}
	if facts.Allows, err = exceptions(p); err != nil {
		return nil, err
	}
	return facts, nil
}

// program is what load reads: the build configuration, the packages, and
// the program the compiler's instructions are built for.
type program struct {
	root  string
	build Build
	// roots are what the first load finds: the packages the programs link,
	// with what every one of them exports. pkgs are the packages of the
	// main module, read from source.
	roots, pkgs []*packages.Package
	ssa         *ssa.Program
	// analyzed holds the packages whose bodies are recorded.
	analyzed map[*ssa.Package]*packages.Package
}

// load asks the go command for the build configuration, loads the packages
// the programs link, and builds the main module's.
func load(dir string, tags, patterns []string) (*program, error) {
	root, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	var buildFlags []string
	if given := strings.Join(tags, ","); strings.Trim(given, ", ") != "" {
		buildFlags = []string{"-tags=" + given}
	}
	// One run sees one build configuration: go list drops the files whose
	// build constraints it does not satisfy. The environment (GOFLAGS, GOOS,
	// CGO_ENABLED) shapes that configuration as much as the tags given here,
	// so the facts record what the go command says it used.
	query := exec.Command("go", append(append([]string{"list", "-e"}, buildFlags...), "-f", `{{context.GOOS}}
{{context.CgoEnabled}}
{{join context.BuildTags " "}}
{{context.GOARCH}}`, "--", "unsafe")...)
	query.Dir = root
	out, err := query.Output()
	conf := strings.Split(strings.TrimSpace(string(out)), "\n")
	if err != nil || len(conf) != 4 {
		var exit *exec.ExitError
		if errors.As(err, &exit) {
			out = exit.Stderr
		}
		return nil, fmt.Errorf("go list: cannot read the build configuration: %q, %v", out, err)
	}
	build := Build{GOOS: conf[0], GOARCH: conf[3], Cgo: conf[1] == "true", Tags: strings.Fields(conf[2])}
	sort.Strings(build.Tags)
	build.Tags = slices.Compact(build.Tags)
	// The first load finds the packages the programs link. It also reads
	// what every one of them exports, from the compiler's export data: the
	// second load, which type-checks the main module from source, learns of
	// a dependency only what the main module mentions.
	roots, err := packages.Load(&packages.Config{Dir: root, BuildFlags: buildFlags, Mode: packages.NeedName | packages.NeedImports | packages.NeedDeps | packages.NeedModule | packages.NeedTypes | packages.NeedExportFile}, patterns...)
	if err != nil {
		return nil, err
	}
	var linked []string
	packages.Visit(roots, nil, func(p *packages.Package) {
		if p.Module != nil && p.Module.Main {
			linked = append(linked, p.PkgPath)
		}
	})
	if len(linked) == 0 {
		return nil, fmt.Errorf("no packages of the main module match %v in %s", patterns, root)
	}
	sort.Strings(linked)
	pkgs, err := packages.Load(&packages.Config{Dir: root, BuildFlags: buildFlags, Mode: packages.LoadSyntax}, linked...)
	if err != nil {
		return nil, err
	}
	var loadErrs []string
	packages.Visit(pkgs, nil, func(p *packages.Package) {
		for _, e := range p.Errors {
			loadErrs = append(loadErrs, e.Error())
		}
	})
	if len(loadErrs) > 0 {
		return nil, fmt.Errorf("%d load or type error(s), first: %s", len(loadErrs), loadErrs[0])
	}

	prog, ssaPkgs := ssautil.Packages(pkgs, ssa.InstantiateGenerics)
	prog.Build()
	analyzed := map[*ssa.Package]*packages.Package{}
	for i, p := range ssaPkgs {
		if p != nil {
			analyzed[p] = pkgs[i]
		}
	}
	return &program{root: root, build: build, roots: roots, pkgs: pkgs, ssa: prog, analyzed: analyzed}, nil
}

// relative writes the file of a position relative to the module.
func (p *program) relative(pos token.Position) string {
	rel, err := filepath.Rel(p.root, pos.Filename)
	if err != nil {
		rel = pos.Filename
	}
	return filepath.ToSlash(rel)
}

// at writes a position where the code is written: a //line directive must
// not move a call onto a line an exception covers.
func (p *program) at(pos token.Pos) string {
	position := p.ssa.Fset.PositionFor(pos, false)
	if !position.IsValid() {
		return ""
	}
	return fmt.Sprintf("%s:%d:%d", p.relative(position), position.Line, position.Column)
}

// exceptions reads the //factlint:allow comments of the main module.
func exceptions(p *program) ([]Allow, error) {
	allows := []Allow{}
	for _, pkg := range p.pkgs {
		for _, file := range pkg.Syntax {
			tokFile := p.ssa.Fset.File(file.Pos())
			var src []byte
			for _, group := range file.Comments {
				for _, c := range group.List {
					rest, ok := strings.CutPrefix(c.Text, allowPrefix)
					if !ok {
						continue
					}
					if src == nil {
						var err error
						if src, err = os.ReadFile(tokFile.Name()); err != nil {
							return nil, err
						}
					}
					// A comment with code before it on its line excuses
					// that line; one on a line of its own, the next.
					pos := tokFile.PositionFor(c.Pos(), false)
					covered := pos.Line
					if len(bytes.TrimSpace(src[tokFile.Offset(tokFile.LineStart(pos.Line)):pos.Offset])) == 0 {
						covered++
					}
					allow := parseAllow(p.at(c.Pos()), rest)
					allow.Covers = fmt.Sprintf("%s:%d", p.relative(pos), covered)
					allows = append(allows, allow)
				}
			}
		}
	}
	sort.Slice(allows, func(i, j int) bool { return allows[i].At < allows[j].At })
	return allows, nil
}

// union returns a with what b holds beyond it: every value as often as the
// one of a and b that has more of it.
func union[T comparable](a, b []T) []T {
	spare := map[T]int{}
	for _, v := range a {
		spare[v]++
	}
	for _, v := range b {
		if spare[v] > 0 {
			spare[v]--
		} else {
			a = append(a, v)
		}
	}
	return a
}

// open reports whether t holds a type parameter. Such a type is written in
// a generic body, and is another type in each instance of that body.
func open(t types.Type) bool {
	any := func(n int, at func(int) types.Type) bool {
		for i := range n {
			if open(at(i)) {
				return true
			}
		}
		return false
	}
	switch t := types.Unalias(t).(type) {
	case *types.TypeParam:
		return true
	case *types.Named:
		return any(t.TypeArgs().Len(), t.TypeArgs().At)
	case *types.Pointer:
		return open(t.Elem())
	case *types.Slice:
		return open(t.Elem())
	case *types.Array:
		return open(t.Elem())
	case *types.Chan:
		return open(t.Elem())
	case *types.Map:
		return open(t.Key()) || open(t.Elem())
	case *types.Tuple:
		return any(t.Len(), func(i int) types.Type { return t.At(i).Type() })
	case *types.Signature:
		return open(t.Params()) || open(t.Results())
	case *types.Struct:
		return any(t.NumFields(), func(i int) types.Type { return t.Field(i).Type() })
	case *types.Interface:
		return any(t.NumExplicitMethods(), func(i int) types.Type { return t.ExplicitMethod(i).Type() }) || any(t.NumEmbeddeds(), t.EmbeddedType)
	case *types.Union:
		return any(t.Len(), func(i int) types.Type { return t.Term(i).Type() })
	}
	return false
}

// home returns the package whose initializer runs before fn can: the one that
// declares fn, or the function fn is an instance of. A function literal has
// the package of the function around it. Compiler-made wrappers have none;
// they only call a function that does.
func home(fn *ssa.Function) *ssa.Package {
	if fn.Pkg != nil {
		return fn.Pkg
	}
	if origin := fn.Origin(); origin != nil {
		return origin.Pkg
	}
	return nil
}

// pkgPath names the package fn belongs to: its home. A compiler-made wrapper
// has none; it always has a body, and so a record.
func pkgPath(fn *ssa.Function) string {
	if pkg := home(fn); pkg != nil {
		return pkg.Pkg.Path()
	}
	return ""
}

// referenced lists the functions instr uses as values rather than calls.
func referenced(instr ssa.Instruction) []*ssa.Function {
	var callee ssa.Value
	if call, ok := instr.(ssa.CallInstruction); ok {
		callee = call.Common().Value
	}
	var out []*ssa.Function
	for _, op := range instr.Operands(nil) {
		if fn, ok := (*op).(*ssa.Function); ok && *op != callee {
			out = append(out, fn)
		}
	}
	return out
}

// parseAllow reads "<rule> [count=<n>] until=<date> by=<who> reason=<text to
// end of line>".
// Missing parts stay empty; factlint rejects incomplete exceptions.
func parseAllow(at, rest string) Allow {
	a := Allow{At: at}
	rest, a.Reason, _ = strings.Cut(rest, " reason=")
	a.Reason = strings.TrimSpace(a.Reason)
	for i, field := range strings.Fields(rest) {
		switch key, value, _ := strings.Cut(field, "="); {
		case i == 0:
			a.Rule = field
		case key == "count":
			a.Count = value
		case key == "until":
			a.Until = value
		case key == "by":
			a.By = value
		}
	}
	return a
}
