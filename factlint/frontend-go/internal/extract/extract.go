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
// A value converted to an interface carries its methods with it, and those
// of every type reflection finds inside it; all are linked from the function
// that converts it, since from then on any code may call them. Every
// function is linked to its package initializer, which runs first, and a
// generic function to its instances, which say what its type parameters
// stand for.
//
// Known limit: dependencies are loaded without bodies. Code that a
// dependency calls back (a function value, or a method of a value or of a
// type argument handed to it) is reachable only from the function that
// hands it over, and a function of the analyzed packages that only a
// dependency calls is not reachable at all.
package extract

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"go/ast"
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
	"golang.org/x/tools/go/types/typeutil"
)

// Facts is the factlint facts document, format 1.
type Facts struct {
	Format   int      `json:"format"`
	Frontend Frontend `json:"frontend"`
	// Packages are the analyzed packages: every function of theirs that has
	// a body has a record. FunctionCount is the number of records, so that
	// a reader can tell when one was lost on the way.
	Packages      []string   `json:"packages"`
	FunctionCount int        `json:"function_count"`
	Functions     []Function `json:"functions"`
	// Unrecorded lists every function that a use names and no record
	// describes.
	Unrecorded []Unrecorded `json:"unrecorded"`
	Allows     []Allow      `json:"allows"`
}

// Unrecorded is a function without a record. Pkg is the package it belongs
// to: the one that declares it or the generic function it is an instance
// of. The method of an interface, which is no function body anywhere, has
// none. A reader expects no record of a function of a package that was not
// analyzed, nor of one that has no body and is unresolved where it is used.
type Unrecorded struct {
	ID  string `json:"id"`
	Pkg string `json:"pkg"`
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
// with the given build tags: those packages plus every package of the main
// module they import, directly or not. Code that no selected program links,
// such as mocks used only by tests, cannot run in those programs and is left
// out. Run fails when any package has a load or type error, because facts
// from a partially typed program would silently miss calls.
func Run(dir string, tags, patterns []string) (*Facts, error) {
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
	roots, err := packages.Load(&packages.Config{Dir: root, BuildFlags: buildFlags, Mode: packages.NeedName | packages.NeedImports | packages.NeedDeps | packages.NeedModule}, patterns...)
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

	// fns are the functions to record, and queue those of them whose bodies
	// are still to be searched for more.
	fns := map[*ssa.Function]bool{}
	var queue []*ssa.Function
	enqueue := func(fn *ssa.Function) {
		if fn != nil && !fns[fn] {
			fns[fn] = true
			queue = append(queue, fn)
		}
	}

	// A value converted to an interface can be taken apart by reflection,
	// which code the facts do not cover (fmt, encoding/json, text/template)
	// uses to call the methods of whatever it finds inside. reflected holds,
	// for one type, its own methods and the types reflection reaches from it
	// in one step, the way go/callgraph/rta closes over runtime types.
	type reflected struct {
		methods []*ssa.Function
		elems   []*reflected
	}
	var reflectedTypes typeutil.Map
	var reflectedOf func(t types.Type) *reflected
	reflectedOf = func(t types.Type) *reflected {
		t = types.Unalias(t)
		if r, ok := reflectedTypes.At(t).(*reflected); ok {
			return r
		}
		r := &reflected{}
		reflectedTypes.Set(t, r)
		elem := func(t types.Type) { r.elems = append(r.elems, reflectedOf(t)) }
		tuple := func(t *types.Tuple) {
			for i := range t.Len() {
				elem(t.At(i).Type())
			}
		}
		mset := prog.MethodSets.MethodSet(t)
		for i := range mset.Len() {
			sig := mset.At(i).Type().(*types.Signature)
			// Calling a method hands back its results, and its parameter
			// types can be made from nothing.
			tuple(sig.Params())
			tuple(sig.Results())
			m := prog.MethodValue(mset.At(i))
			if m == nil {
				continue
			}
			// A value of the type can be in an interface, so every method
			// in its method set can be the callee of an interface call, the
			// compiler-made ones included: they are recorded with the rest.
			enqueue(m)
			// A method matters when the analyzed packages declare it, or when
			// it is the compiler-made wrapper for a method of an embedded
			// interface, behind which any implementation may stand. Any
			// other wrapper only calls a method that is found on the way
			// through the pointer or the embedded field, or one of a
			// dependency, whose code the facts do not have.
			if analyzed[home(m)] != nil || types.IsInterface(m.Object().(*types.Func).Signature().Recv().Type()) {
				r.methods = append(r.methods, m)
			}
		}
		switch t := t.(type) {
		case *types.Named:
			elem(types.NewPointer(t)) // an addressable value gives a pointer, with its methods
			elem(t.Underlying())
			// The methods of a dependency's generic type can make a value
			// of a type argument that no value of the type holds.
			if pkg := t.Obj().Pkg(); pkg != nil && analyzed[prog.Package(pkg)] == nil {
				for i := range t.TypeArgs().Len() {
					elem(t.TypeArgs().At(i))
				}
			}
		case *types.Pointer:
			elem(t.Elem())
		case *types.Slice:
			elem(t.Elem())
		case *types.Array:
			elem(t.Elem())
		case *types.Chan:
			elem(t.Elem())
		case *types.Map:
			elem(t.Key())
			elem(t.Elem())
		case *types.Struct:
			for i := range t.NumFields() {
				elem(t.Field(i).Type())
			}
		case *types.Signature:
			tuple(t.Params())
			tuple(t.Results())
		}
		return r
	}
	// implemented lists the methods a value of type t carries with it, in
	// itself and in everything reflection reaches from it. Once the value is
	// converted to an interface, code the facts do not cover can call any of
	// them.
	carried := map[*reflected][]*ssa.Function{}
	implemented := func(t types.Type) []*ssa.Function {
		start := reflectedOf(t)
		if out, ok := carried[start]; ok {
			return out
		}
		seen := map[*reflected]bool{}
		var out []*ssa.Function
		var walk func(r *reflected)
		walk = func(r *reflected) {
			if !seen[r] {
				seen[r] = true
				out = append(out, r.methods...)
				for _, e := range r.elems {
					walk(e)
				}
			}
		}
		walk(start)
		carried[start] = out
		return out
	}

	// handed lists the methods that fn's type arguments carry with them,
	// when fn is an instance of a generic function or method of a
	// dependency. Its body is not analyzed, and may convert a value of a
	// type argument to an interface, or call a method through the
	// constraint of a type parameter: a use of fn hands it those methods as
	// a conversion would.
	handed := func(fn *ssa.Function) []*ssa.Function {
		if fn.Origin() == nil || analyzed[home(fn)] != nil {
			return nil
		}
		var out []*ssa.Function
		for _, t := range fn.TypeArgs() {
			out = append(out, implemented(t)...)
		}
		return out
	}

	// The functions to record: everything ssautil finds, plus what it leaves
	// out. It skips the methods of generic types, which rules name, and
	// whatever only those bodies mention or hand over. Every body found is
	// linked the same way, whoever found it.
	for fn := range ssautil.AllFunctions(prog) {
		enqueue(fn)
	}
	for p := range analyzed {
		for _, member := range p.Members {
			if named, ok := member.Type().(*types.Named); ok && member.Token() == token.TYPE {
				for i := range named.NumMethods() {
					enqueue(prog.FuncValue(named.Method(i)))
				}
			}
		}
	}
	instances := map[*ssa.Function][]*ssa.Function{}
	for len(queue) > 0 {
		fn := queue[0]
		queue = queue[1:]
		if origin := fn.Origin(); origin != nil {
			instances[origin] = append(instances[origin], fn)
		}
		for _, m := range handed(fn) {
			enqueue(m)
		}
		for _, b := range fn.Blocks {
			for _, instr := range b.Instrs {
				for _, op := range instr.Operands(nil) {
					if target, ok := (*op).(*ssa.Function); ok {
						enqueue(target)
					}
				}
				if mi, ok := instr.(*ssa.MakeInterface); ok {
					for _, m := range implemented(mi.X.Type()) {
						enqueue(m)
					}
				}
			}
		}
	}

	// Methods by name, the possible callees of an interface call: it runs
	// the method of that name of any type that implements the interface.
	// A generic method is none; its instances stand for it.
	methodsByID := map[string][]*ssa.Function{}
	for fn := range fns {
		if obj, ok := fn.Object().(*types.Func); ok && fn.Signature.Recv() != nil && (fn.TypeParams().Len() == 0 || len(fn.TypeArgs()) > 0) {
			methodsByID[obj.Id()] = append(methodsByID[obj.Id()], fn)
		}
	}
	type abstractMethod struct {
		iface *types.Interface
		id    string
	}
	implementations := map[abstractMethod][]*ssa.Function{}
	implementing := func(call *ssa.CallCommon) []*ssa.Function {
		key := abstractMethod{call.Value.Type().Underlying().(*types.Interface), call.Method.Id()}
		out, ok := implementations[key]
		if !ok {
			for _, m := range methodsByID[key.id] {
				if types.Implements(m.Signature.Recv().Type(), key.iface) {
					out = append(out, m)
				}
			}
			implementations[key] = out
		}
		return out
	}

	// Functions whose value is taken, grouped by signature: the only possible
	// callees of a call through a function value.
	var taken typeutil.Map
	isTaken := map[*ssa.Function]bool{}
	for fn := range fns {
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

	// Every function gets an id that no other function has, unless the two
	// are one thing built twice. A declared function keeps its plain name,
	// which is what a rule writes. A compiler-made function that prints like
	// another function says what it is after the name: the wrapper that
	// promotes an unexported method of another package prints like a method
	// its receiver declares, and the wrapper that a generic body calls an
	// instantiated method through prints like that method.
	madeBy := func(fn *ssa.Function) string {
		if strings.HasPrefix(fn.Synthetic, "from type information") {
			return "" // a declared function of a dependency
		}
		return fn.Synthetic
	}
	top := func(fn *ssa.Function) *ssa.Function {
		for fn.Parent() != nil {
			fn = fn.Parent()
		}
		return fn
	}
	byName := map[string]map[string][]*ssa.Function{}
	for fn := range fns {
		if fn = top(fn); byName[fn.String()] == nil {
			byName[fn.String()] = map[string][]*ssa.Function{}
		}
		if group := byName[fn.String()]; !slices.Contains(group[madeBy(fn)], fn) {
			group[madeBy(fn)] = append(group[madeBy(fn)], fn)
		}
	}
	var clashes []string
	for name, group := range byName {
		if len(group[""]) > 1 {
			clashes = append(clashes, name)
		}
	}
	if len(clashes) > 0 {
		sort.Strings(clashes)
		return nil, fmt.Errorf("%d name(s) each stand for more than one declared function, first: %q", len(clashes), clashes[0])
	}
	ids := map[*ssa.Function]string{}
	id := func(fn *ssa.Function) string {
		if name, ok := ids[fn]; ok {
			return name
		}
		outer := top(fn)
		name := outer.String()
		// A function literal is named after the function around it.
		nested := strings.TrimPrefix(fn.String(), name)
		if made := madeBy(outer); made != "" && len(byName[name]) > 1 {
			name += " [" + made + "]"
		}
		ids[fn] = name + nested
		return ids[fn]
	}

	// Positions are where the code is written: a //line directive must not
	// move a call onto a line an exception covers.
	relative := func(p token.Position) string {
		rel, err := filepath.Rel(root, p.Filename)
		if err != nil {
			rel = p.Filename
		}
		return filepath.ToSlash(rel)
	}
	at := func(pos token.Pos) string {
		p := prog.Fset.PositionFor(pos, false)
		if !p.IsValid() {
			return ""
		}
		return fmt.Sprintf("%s:%d:%d", relative(p), p.Line, p.Column)
	}

	// mentions lists, for each function, where the source of fn writes its
	// name without calling it. Function literals inside fn, and the bodies
	// of loops over iterator functions, are functions of their own.
	mentions := func(fn *ssa.Function) map[*types.Func][]token.Pos {
		pkg := analyzed[home(fn)]
		if pkg == nil {
			return nil
		}
		var code []ast.Node
		switch syntax := fn.Syntax().(type) {
		case *ast.FuncDecl:
			code = append(code, syntax.Body)
		case *ast.FuncLit:
			code = append(code, syntax.Body)
		case *ast.RangeStmt:
			code = append(code, syntax.Body)
		case nil:
			// Only the package initializer has a body and no syntax of its
			// own: it runs the initializers of the package-level variables.
			for _, file := range pkg.Syntax {
				for _, decl := range file.Decls {
					if vars, ok := decl.(*ast.GenDecl); ok && vars.Tok == token.VAR {
						code = append(code, vars)
					}
				}
			}
		}
		own := map[ast.Node]bool{}
		for _, anon := range fn.AnonFuncs {
			own[anon.Syntax()] = true
		}
		found := map[*types.Func][]token.Pos{}
		called := map[*ast.Ident]bool{}
		var visit func(n ast.Node) bool
		visit = func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.RangeStmt:
				if own[n] {
					ast.Inspect(n.X, visit)
					return false
				}
			case *ast.CallExpr:
				// F(x), pkg.F(x), v.M(x), and the same with type arguments.
				fun := ast.Unparen(n.Fun)
				switch instantiated := fun.(type) {
				case *ast.IndexExpr:
					fun = ast.Unparen(instantiated.X)
				case *ast.IndexListExpr:
					fun = ast.Unparen(instantiated.X)
				}
				switch fun := fun.(type) {
				case *ast.Ident:
					called[fun] = true
				case *ast.SelectorExpr:
					called[fun.Sel] = true
				}
			case *ast.Ident:
				if f, ok := pkg.TypesInfo.Uses[n].(*types.Func); ok && !called[n] {
					found[f.Origin()] = append(found[f.Origin()], n.Pos())
				}
			}
			return true
		}
		for _, n := range code {
			ast.Inspect(n, visit)
		}
		return found
	}

	facts := &Facts{Format: 1, Frontend: Frontend{Language: "go", Precision: "typed", Build: build}, Packages: []string{}, Functions: []Function{}, Unrecorded: []Unrecorded{}, Allows: []Allow{}}
	for _, p := range analyzed {
		facts.Packages = append(facts.Packages, p.PkgPath)
	}
	sort.Strings(facts.Packages)
	records := map[string]*Function{}
	// used holds every function a use names, with its package.
	used := map[Unrecorded]bool{}
	for fn := range fns {
		if len(fn.Blocks) == 0 {
			continue
		}
		// Every use in the body is kept, so that a second use on a line is
		// one more finding than the baseline holds.
		body := Function{ID: id(fn), At: at(fn.Pos()), Uses: []Use{}, Unresolved: []Unresolved{}}
		// add records a use of target. With once, it records each name only
		// the first time, for uses that would otherwise repeat at one place.
		add := func(target *ssa.Function, pos, kind, via string, once map[string]bool) {
			use := func(target *ssa.Function, kind, via string) {
				// A rule names a generic function without type arguments,
				// so a use of an instance is one of the generic function too.
				for _, target := range []*ssa.Function{target, target.Origin()} {
					if target == nil {
						continue
					}
					name := id(target)
					if !once[name] {
						if len(target.Blocks) == 0 && analyzed[home(target)] != nil {
							body.Unresolved = append(body.Unresolved, Unresolved{At: pos, Reason: name + " has no Go body (assembly or //go:linkname)", Target: name})
						}
						body.Uses = append(body.Uses, Use{Target: name, At: pos, Kind: kind, Via: via})
						used[Unrecorded{ID: name, Pkg: pkgPath(target)}] = true
					}
					if once != nil {
						once[name] = true
					}
				}
			}
			use(target, kind, via)
			for _, m := range handed(target) {
				use(m, "ref", "interface")
			}
		}
		// A function runs only after its package is initialized, and that
		// initializer calls those of the imported packages.
		if pkg := home(fn); pkg != nil {
			if init := pkg.Func("init"); init != nil && init != fn {
				add(init, "", "call", "init", nil)
			}
		}
		// The body of a generic function leaves open what its type
		// parameters stand for; its instances do not.
		for _, instance := range instances[fn] {
			if use := (Use{Target: id(instance), At: "", Kind: "call", Via: "instance"}); !slices.Contains(body.Uses, use) {
				body.Uses = append(body.Uses, use)
			}
		}
		// A reference is recorded where the source writes the function's
		// name, once for each place, however many instructions the value
		// then flows into; an instruction has no position that can be relied
		// on to be that place. A function literal is written where it
		// stands. A reference that no place in the source accounts for gets
		// no position, and so no exception can excuse it.
		written := mentions(fn)
		named := map[*types.Func][]*ssa.Function{}
		for _, b := range fn.Blocks {
			for _, instr := range b.Instrs {
				if call, ok := instr.(ssa.CallInstruction); ok {
					cc := call.Common()
					switch callee := cc.StaticCallee(); {
					case cc.IsInvoke():
						body.Uses = append(body.Uses, Use{Target: cc.Method.FullName(), At: at(instr.Pos()), Kind: "call", Via: "interface"})
						used[Unrecorded{ID: cc.Method.FullName()}] = true
						for _, m := range implementing(cc) {
							add(m, at(instr.Pos()), "call", "interface", nil)
						}
					case callee != nil:
						add(callee, at(instr.Pos()), "call", "static", nil)
						if name := id(callee); name == "(reflect.Value).Call" || name == "(reflect.Value).CallSlice" {
							body.Unresolved = append(body.Unresolved, Unresolved{At: at(instr.Pos()), Reason: "reflective call"})
						}
					default:
						if _, builtin := cc.Value.(*ssa.Builtin); builtin {
							break
						}
						candidates, _ := taken.At(cc.Signature()).([]*ssa.Function)
						once := map[string]bool{}
						for _, c := range candidates {
							add(c, at(instr.Pos()), "call", "funcvalue", once)
						}
						if len(candidates) == 0 {
							body.Unresolved = append(body.Unresolved, Unresolved{At: at(instr.Pos()), Reason: "call through a function value with no known callee"})
						}
					}
				}
				for _, target := range referenced(instr) {
					obj, _ := target.Object().(*types.Func)
					switch {
					case target.Parent() == fn:
						add(target, at(target.Pos()), "ref", "static", nil)
					case obj == nil || len(written[obj.Origin()]) == 0:
						add(target, "", "ref", "static", nil)
					default:
						named[obj.Origin()] = append(named[obj.Origin()], target)
					}
				}
				// The position of a conversion is known only when the
				// source spells the conversion out.
				if mi, ok := instr.(*ssa.MakeInterface); ok {
					for _, m := range implemented(mi.X.Type()) {
						add(m, at(mi.Pos()), "ref", "interface", nil)
					}
				}
			}
		}
		for obj, targets := range named {
			for _, pos := range written[obj] {
				once := map[string]bool{}
				for _, target := range targets {
					add(target, at(pos), "ref", "static", once)
				}
			}
		}

		// The compiler builds some functions more than once: the wrapper
		// for a method value (T.M$bound) at each place the value is taken,
		// the wrapper a generic body calls an instantiated method through
		// for each body. Those share an id and a record, which holds each
		// use as often as the body with the most of it, whatever the order
		// the bodies come in.
		rec := records[body.ID]
		if rec == nil {
			records[body.ID] = &body
			continue
		}
		if rec.At == "" || body.At != "" && body.At < rec.At {
			rec.At = body.At
		}
		rec.Uses = union(rec.Uses, body.Uses)
		rec.Unresolved = union(rec.Unresolved, body.Unresolved)
	}
	for _, rec := range records {
		slices.SortFunc(rec.Uses, func(a, b Use) int {
			return cmp.Or(strings.Compare(a.At, b.At), strings.Compare(a.Target, b.Target), strings.Compare(a.Kind, b.Kind), strings.Compare(a.Via, b.Via))
		})
		slices.SortFunc(rec.Unresolved, func(a, b Unresolved) int {
			return cmp.Or(strings.Compare(a.At, b.At), strings.Compare(a.Reason, b.Reason))
		})
		facts.Functions = append(facts.Functions, *rec)
	}
	sort.Slice(facts.Functions, func(i, j int) bool { return facts.Functions[i].ID < facts.Functions[j].ID })
	facts.FunctionCount = len(facts.Functions)
	for fn := range used {
		if records[fn.ID] == nil {
			facts.Unrecorded = append(facts.Unrecorded, fn)
		}
	}
	slices.SortFunc(facts.Unrecorded, func(a, b Unrecorded) int { return strings.Compare(a.ID, b.ID) })

	for _, p := range pkgs {
		for _, file := range p.Syntax {
			tokFile := prog.Fset.File(file.Pos())
			var src []byte
			for _, group := range file.Comments {
				for _, c := range group.List {
					rest, ok := strings.CutPrefix(c.Text, allowPrefix)
					if !ok {
						continue
					}
					if src == nil {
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
					allow := parseAllow(at(c.Pos()), rest)
					allow.Covers = fmt.Sprintf("%s:%d", relative(pos), covered)
					facts.Allows = append(facts.Allows, allow)
				}
			}
		}
	}
	sort.Slice(facts.Allows, func(i, j int) bool { return facts.Allows[i].At < facts.Allows[j].At })
	return facts, nil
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
