// Package extract turns a Go module into factlint facts: one record per
// function body listing every function it calls or takes the value of.
//
// The facts over-approximate on purpose. An interface call is linked to the
// interface method and to every implementation among the loaded packages. A
// call through a function value is linked to every function of the same
// signature whose value is taken somewhere in those packages, since a value
// that is never taken cannot be the callee. A call that cannot be linked to
// anything is reported as unresolved instead of being dropped.
//
// Known limit: code that a dependency calls back (a handler a framework
// invokes) is reachable only from the function that hands it over, because
// dependencies are loaded without bodies.
package extract

import (
	"fmt"
	"go/token"
	"path/filepath"
	"sort"
	"strings"

	"golang.org/x/tools/go/callgraph/cha"
	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/ssa"
	"golang.org/x/tools/go/ssa/ssautil"
	"golang.org/x/tools/go/types/typeutil"
)

// Facts is the factlint facts document, format 1.
type Facts struct {
	Format    int        `json:"format"`
	Frontend  Frontend   `json:"frontend"`
	Functions []Function `json:"functions"`
	Allows    []Allow    `json:"allows"`
}

// Frontend names the producer and how far its facts can be trusted.
type Frontend struct {
	Language  string `json:"language"`
	Precision string `json:"precision"`
}

// Function is one function body.
type Function struct {
	ID         string       `json:"id"`
	At         string       `json:"at"`
	Uses       []Use        `json:"uses"`
	Unresolved []Unresolved `json:"unresolved"`
}

// Use is a call of Target or a reference to it as a value.
type Use struct {
	Target string `json:"target"`
	At     string `json:"at"`
	Kind   string `json:"kind"`
	Via    string `json:"via"`
}

// Unresolved is a call whose callee the extractor could not determine.
type Unresolved struct {
	At     string `json:"at"`
	Reason string `json:"reason"`
}

// Allow is a //factlint:allow comment, passed through unvalidated.
type Allow struct {
	At     string `json:"at"`
	Rule   string `json:"rule"`
	Until  string `json:"until"`
	By     string `json:"by"`
	Reason string `json:"reason"`
}

const allowPrefix = "//factlint:allow"

// Run extracts facts for the programs matching patterns under dir: those
// packages plus every package of the main module they import, directly or
// not. Code that no selected program links, such as mocks used only by
// tests, cannot run in those programs and is left out. Run fails when any
// package has a load or type error, because facts from a partially typed
// program would silently miss calls.
func Run(dir string, patterns []string) (*Facts, error) {
	root, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	roots, err := packages.Load(&packages.Config{Dir: root, Mode: packages.NeedName | packages.NeedImports | packages.NeedDeps | packages.NeedModule}, patterns...)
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
	pkgs, err := packages.Load(&packages.Config{Dir: root, Mode: packages.LoadSyntax}, linked...)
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

	prog, _ := ssautil.Packages(pkgs, ssa.InstantiateGenerics)
	prog.Build()
	graph := cha.CallGraph(prog)
	all := ssautil.AllFunctions(prog)

	// Functions whose value is taken, grouped by signature: the only possible
	// callees of a call through a function value.
	var taken typeutil.Map
	isTaken := map[*ssa.Function]bool{}
	for fn := range all {
		for _, b := range fn.Blocks {
			for _, instr := range b.Instrs {
				for _, target := range referenced(instr) {
					if !isTaken[target] {
						isTaken[target] = true
						group, _ := taken.At(target.Signature).([]*ssa.Function)
						taken.Set(target.Signature, append(group, target))
					}
				}
			}
		}
	}

	at := func(pos token.Pos) string {
		p := prog.Fset.Position(pos)
		if !p.IsValid() {
			return ""
		}
		rel, err := filepath.Rel(root, p.Filename)
		if err != nil {
			rel = p.Filename
		}
		return fmt.Sprintf("%s:%d", filepath.ToSlash(rel), p.Line)
	}

	facts := &Facts{Format: 1, Frontend: Frontend{Language: "go", Precision: "typed"}, Functions: []Function{}, Allows: []Allow{}}
	// The compiler-made wrapper for a method value (T.M$bound) is built once
	// per use site under one name; those bodies are identical, so they share
	// a record. Any other id collision would merge unrelated code.
	records := map[string]*Function{}
	seenUses := map[string]map[Use]bool{}
	for fn := range all {
		if len(fn.Blocks) == 0 {
			continue
		}
		id := fn.String()
		rec := records[id]
		if rec == nil {
			rec = &Function{ID: id, At: at(fn.Pos()), Uses: []Use{}, Unresolved: []Unresolved{}}
			records[id] = rec
			seenUses[id] = map[Use]bool{}
		} else if fn.Synthetic == "" {
			return nil, fmt.Errorf("two function bodies share the id %q", id)
		}
		seen := seenUses[id]
		add := func(u Use) {
			if !seen[u] {
				seen[u] = true
				rec.Uses = append(rec.Uses, u)
			}
		}
		if node := graph.Nodes[fn]; node != nil {
			for _, e := range node.Out {
				if e.Site != nil && e.Site.Common().IsInvoke() {
					add(Use{Target: e.Callee.Func.String(), At: at(e.Site.Pos()), Kind: "call", Via: "interface"})
				}
			}
		}
		for _, b := range fn.Blocks {
			for i, instr := range b.Instrs {
				if call, ok := instr.(ssa.CallInstruction); ok {
					cc := call.Common()
					switch callee := cc.StaticCallee(); {
					case cc.IsInvoke():
						add(Use{Target: cc.Method.FullName(), At: at(instr.Pos()), Kind: "call", Via: "interface"})
					case callee != nil:
						add(Use{Target: callee.String(), At: at(instr.Pos()), Kind: "call", Via: "static"})
						if name := callee.String(); name == "(reflect.Value).Call" || name == "(reflect.Value).CallSlice" {
							rec.Unresolved = append(rec.Unresolved, Unresolved{At: at(instr.Pos()), Reason: "reflective call"})
						}
					default:
						if _, builtin := cc.Value.(*ssa.Builtin); builtin {
							break
						}
						candidates, _ := taken.At(cc.Signature()).([]*ssa.Function)
						for _, c := range candidates {
							add(Use{Target: c.String(), At: at(instr.Pos()), Kind: "call", Via: "funcvalue"})
						}
						if len(candidates) == 0 {
							rec.Unresolved = append(rec.Unresolved, Unresolved{At: at(instr.Pos()), Reason: "call through a function value with no known callee"})
						}
					}
				}
				for _, target := range referenced(instr) {
					add(Use{Target: target.String(), At: at(nearestPos(fn, b.Instrs, i)), Kind: "ref", Via: "static"})
				}
			}
		}
	}
	for _, rec := range records {
		sort.Slice(rec.Uses, func(i, j int) bool {
			a, b := rec.Uses[i], rec.Uses[j]
			return a.At+"\x00"+a.Target+a.Kind+a.Via < b.At+"\x00"+b.Target+b.Kind+b.Via
		})
		sort.Slice(rec.Unresolved, func(i, j int) bool { return rec.Unresolved[i].At < rec.Unresolved[j].At })
		facts.Functions = append(facts.Functions, *rec)
	}
	sort.Slice(facts.Functions, func(i, j int) bool { return facts.Functions[i].ID < facts.Functions[j].ID })

	for _, p := range pkgs {
		for _, file := range p.Syntax {
			for _, group := range file.Comments {
				for _, c := range group.List {
					if rest, ok := strings.CutPrefix(c.Text, allowPrefix); ok {
						facts.Allows = append(facts.Allows, parseAllow(at(c.Pos()), rest))
					}
				}
			}
		}
	}
	sort.Slice(facts.Allows, func(i, j int) bool { return facts.Allows[i].At < facts.Allows[j].At })
	return facts, nil
}

// nearestPos returns the position of instrs[i] when it lies inside fn's
// source, or else that of the closest later instruction that does. The
// instructions that pack a function value into call arguments carry no
// position, or the position of the function's declaration; the call that
// follows them is where the reference is written.
func nearestPos(fn *ssa.Function, instrs []ssa.Instruction, i int) token.Pos {
	syntax := fn.Syntax()
	for ; i < len(instrs); i++ {
		pos := instrs[i].Pos()
		if pos.IsValid() && (syntax == nil || syntax.Pos() <= pos && pos < syntax.End()) {
			return pos
		}
	}
	return token.NoPos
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

// parseAllow reads "<rule> until=<date> by=<who> reason=<text to end of line>".
// Missing parts stay empty; factlint rejects incomplete exceptions.
func parseAllow(at, rest string) Allow {
	a := Allow{At: at}
	rest, a.Reason, _ = strings.Cut(rest, " reason=")
	a.Reason = strings.TrimSpace(a.Reason)
	for i, field := range strings.Fields(rest) {
		switch key, value, _ := strings.Cut(field, "="); {
		case i == 0:
			a.Rule = field
		case key == "until":
			a.Until = value
		case key == "by":
			a.By = value
		}
	}
	return a
}
