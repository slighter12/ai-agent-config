package extract

import (
	"cmp"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/ssa"
	"golang.org/x/tools/go/types/typeutil"
)

// records is what record makes: one record per id, and every function a
// use names, with its package.
type records struct {
	byID map[string]*Function
	used map[Unrecorded]bool
}

// list returns the records in the order of their ids, each with its uses
// and unresolved calls in the order of their positions, and the functions
// that a use names and no record describes.
func (rs *records) list() ([]Function, []Unrecorded) {
	functions, unrecorded := []Function{}, []Unrecorded{}
	for _, rec := range rs.byID {
		slices.SortFunc(rec.Uses, func(a, b Use) int {
			return cmp.Or(strings.Compare(a.At, b.At), strings.Compare(a.Target, b.Target), strings.Compare(a.Kind, b.Kind), strings.Compare(a.Via, b.Via))
		})
		slices.SortFunc(rec.Unresolved, func(a, b Unresolved) int {
			return cmp.Or(strings.Compare(a.At, b.At), strings.Compare(a.Reason, b.Reason))
		})
		functions = append(functions, *rec)
	}
	slices.SortFunc(functions, func(a, b Function) int { return strings.Compare(a.ID, b.ID) })
	for fn := range rs.used {
		if rs.byID[fn.ID] == nil {
			unrecorded = append(unrecorded, fn)
		}
	}
	slices.SortFunc(unrecorded, func(a, b Unrecorded) int { return strings.Compare(a.ID, b.ID) })
	return functions, unrecorded
}

// A body is one function body to record. fn is the function the compiler
// built of it; a function without a name has none. mentioned is what the
// source it is built from names, in the order it is written. With source,
// the source of a package writes the body, and what it uses by name is
// read from mentioned.
type body struct {
	fn        *ssa.Function
	rec       *Function
	mentioned []mention
	source    bool
}

// writes is the one place that decides which way a use of target in b is
// recorded: from the source, or from the compiler's instructions. The
// source of a package names what it uses: a declared function (via
// static), the method of an interface (via interface). Those are read from
// the source, where they are there whatever the compiler builds of them.
// Everything else is read from the instructions: what the front-end makes
// of a call, the functions the compiler makes, which no source names, and
// all of a body the compiler makes. target may be nil for a use via
// interface, of a method that is no function body.
func (b *body) writes(via string, target *ssa.Function) bool {
	return b.source && (via == "interface" || via == "static" && target.Pkg != nil)
}

// A recorder makes the records of the bodies found. With derived, it also
// records the uses the front-end derives; links then says what the calls
// may run whose callee the type checker does not know.
type recorder struct {
	p       *program
	found   *found
	names   *namer
	derived bool
	links   *links
	// bodiless holds the functions of the analyzed packages that a use
	// names and that have no body; abstract, the methods of interfaces that
	// a use names.
	bodiless, abstract map[string]bool
	records
}

// record makes a record of every body found that has instructions, and of
// every function without a name, for which the compiler builds nothing.
// Every use in a body is kept, so that a second use on a line is one more
// finding than the baseline holds.
func record(p *program, f *found, names *namer, derived bool) (*records, error) {
	r := &recorder{p: p, found: f, names: names, derived: derived, bodiless: map[string]bool{}, abstract: map[string]bool{}, records: records{byID: map[string]*Function{}, used: map[Unrecorded]bool{}}}
	if derived {
		r.links = newLinks(f)
	}
	// built holds the declarations whose bodies have a record.
	built := map[ast.Node]bool{}
	for fn := range f.fns {
		if len(fn.Blocks) == 0 {
			continue
		}
		b := r.compiled(fn)
		if b.source {
			built[fn.Syntax()] = true
		}
		if err := r.make(b); err != nil {
			return nil, err
		}
	}
	unnamed, err := r.unnamed(built)
	if err != nil {
		return nil, err
	}
	for _, b := range unnamed {
		if err := r.make(b); err != nil {
			return nil, err
		}
	}
	// A use of a function without a body is unresolved where it is, once
	// for each use there that is not derived; where there is none, once
	// for each derived use. A derived use thus adds no entry where a use
	// the facts hold without -derived has one, and the entries of those
	// uses are the same with derived uses and without.
	for _, rec := range r.byID {
		written, derivedOnly := map[Unresolved]int{}, map[Unresolved]int{}
		for _, u := range rec.Uses {
			if !r.bodiless[u.Target] {
				continue
			}
			n := Unresolved{At: u.At, Reason: u.Target + " has no Go body (assembly or //go:linkname)", Target: u.Target}
			if u.Via == "impl" || u.Via == "convert" || u.Via == "funcvalue" || u.Via == "init" {
				derivedOnly[n]++
			} else {
				written[n]++
			}
		}
		for n, count := range derivedOnly {
			if written[n] == 0 {
				written[n] = count
			}
		}
		for n, count := range written {
			for range count {
				rec.Unresolved = append(rec.Unresolved, n)
			}
		}
	}
	// Every function a use or a stands_for names is one the search found,
	// and has a record, or is unrecorded with the package it belongs to, or
	// is the method of an interface. A function the compiler makes that
	// has neither a record nor a package would pass for one whose body
	// calls nothing.
	listed := map[string]bool{}
	for fn := range r.used {
		listed[fn.ID] = listed[fn.ID] || r.byID[fn.ID] != nil || fn.Pkg != "" || r.abstract[fn.ID]
	}
	var lost []string
	for fn := range r.used {
		for _, id := range []string{fn.ID, fn.StandsFor} {
			if id != "" && !listed[id] && r.byID[id] == nil {
				lost = append(lost, id)
			}
		}
	}
	for _, rec := range r.byID {
		if rec.StandsFor != "" && !listed[rec.StandsFor] && r.byID[rec.StandsFor] == nil {
			lost = append(lost, rec.StandsFor)
		}
	}
	if len(lost) > 0 {
		slices.Sort(lost)
		lost = slices.Compact(lost)
		return nil, fmt.Errorf("%d function(s) that the facts name have no record and no package, first: %q; the search did not find them", len(lost), lost[0])
	}
	return &r.records, nil
}

// compiled returns the body of fn, which the compiler built.
func (r *recorder) compiled(fn *ssa.Function) *body {
	rec := &Function{ID: r.names.id(fn), At: r.p.at(fn.Pos()), Uses: []Use{}, Unresolved: []Unresolved{}}
	if pkg := fn.Pkg; pkg != nil {
		rec.Pkg = pkg.Pkg.Path()
	} else {
		rec.StandsFor = r.names.standsFor(fn)
	}
	if parent := fn.Parent(); parent != nil {
		rec.Parent = r.names.id(parent)
	}
	b := &body{fn: fn, rec: rec}
	// The code of fn, and what it mentions. The package initializer has a
	// body and no syntax of its own: it runs the initializers of the
	// package-level variables.
	pkg := r.p.analyzed[home(fn)]
	if pkg != nil {
		var code []ast.Node
		switch syntax := fn.Syntax().(type) {
		case *ast.FuncDecl:
			code = append(code, syntax.Body)
		case *ast.FuncLit:
			code = append(code, syntax.Body)
		case *ast.RangeStmt:
			code = append(code, syntax.Body)
		case nil:
			if fn.Synthetic != "package initializer" {
				break
			}
			for _, file := range pkg.Syntax {
				for _, decl := range file.Decls {
					if vars, ok := decl.(*ast.GenDecl); ok && vars.Tok == token.VAR {
						code = append(code, vars)
					}
				}
			}
		}
		own := map[ast.Node]*ssa.Function{}
		for _, anon := range fn.AnonFuncs {
			own[anon.Syntax()] = anon
		}
		b.mentioned = mentions(pkg, code, own)
	}
	// The source of a package writes the bodies of its functions. The body
	// of an instance or of a wrapper is the compiler's.
	b.source = fn.Pkg != nil && pkg != nil && (fn.Syntax() != nil || fn.Synthetic == "package initializer")
	return b
}

// unnamed returns the bodies of the functions without a name. The compiler
// builds nothing for such a function, which nobody can call. It is source
// of its package all the same, and has a record under the name the type
// checker gives it, with every function literal inside it. built holds the
// declarations that have a record already.
func (r *recorder) unnamed(built map[ast.Node]bool) ([]*body, error) {
	var bodies []*body
	for _, pkg := range r.p.analyzed {
		for _, file := range pkg.Syntax {
			for _, decl := range file.Decls {
				fd, ok := decl.(*ast.FuncDecl)
				if !ok || fd.Body == nil || built[fd] {
					continue
				}
				obj, ok := pkg.TypesInfo.Defs[fd.Name].(*types.Func)
				if !ok {
					return nil, fmt.Errorf("%s: the function %s has no record and no name to give it one", r.p.at(fd.Pos()), fd.Name.Name)
				}
				rec := &Function{ID: r.names.spell.declared(obj), Pkg: pkg.PkgPath, At: r.p.at(fd.Name.Pos()), Uses: []Use{}, Unresolved: []Unresolved{}}
				bodies = append(bodies, &body{rec: rec, mentioned: mentions(pkg, []ast.Node{fd.Body}, nil), source: true})
			}
		}
	}
	return bodies, nil
}

// make records the uses of b, those its source writes and those its
// instructions make, and keeps its record.
func (r *recorder) make(b *body) error {
	if b.source {
		if err := r.write(b); err != nil {
			return err
		}
	}
	if b.fn != nil {
		r.compile(b)
	}
	return r.keep(b.rec)
}

// keep adds rec to the records. The compiler builds some functions more
// than once: the wrapper for a method value (T.M$bound) at each place the
// value is taken, the wrapper a generic body calls an instantiated method
// through for each body. Those share an id and a record, which holds each
// use as often as the body with the most of it, whatever the order the
// bodies come in.
// Bodies that share a record are the same thing: one that is written in a
// package, or inside another function, or stands for another declared
// function than the record does is another function under the same name,
// and the record would be whichever of them came first. No valid program
// is known to get there.
func (r *recorder) keep(body *Function) error {
	rec := r.byID[body.ID]
	if rec == nil {
		r.byID[body.ID] = body
		return nil
	}
	if rec.Pkg != body.Pkg || rec.Parent != body.Parent || rec.StandsFor != body.StandsFor {
		return fmt.Errorf("two functions are named %q: one of package %q, written inside %q, that stands for %q, and one of package %q, written inside %q, that stands for %q", body.ID, rec.Pkg, rec.Parent, rec.StandsFor, body.Pkg, body.Parent, body.StandsFor)
	}
	if rec.At == "" || body.At != "" && body.At < rec.At {
		rec.At = body.At
	}
	rec.Dynamic = max(rec.Dynamic, body.Dynamic)
	rec.Reflective = max(rec.Reflective, body.Reflective)
	rec.Uses = union(rec.Uses, body.Uses)
	rec.Unresolved = union(rec.Unresolved, body.Unresolved)
	return nil
}

// name records in rec a use of target. With once, it records each use only
// the first time, for uses that would otherwise repeat at one place.
func (r *recorder) name(rec *Function, target *ssa.Function, pos, kind, via string, once map[string]bool) {
	name := r.names.id(target)
	seen := name + "\x00" + kind + "\x00" + via
	if !once[seen] {
		if len(target.Blocks) == 0 && r.p.analyzed[home(target)] != nil {
			r.bodiless[name] = true
		}
		rec.Uses = append(rec.Uses, Use{Target: name, At: pos, Kind: kind, Via: via})
		fn := Unrecorded{ID: name, Pkg: pkgPath(target)}
		if origin := target.Origin(); origin != nil {
			fn.StandsFor = r.names.id(origin)
		}
		r.used[fn] = true
	}
	if once != nil {
		once[seen] = true
	}
}

// nameAbstract records in rec a use of the method m of an interface, which
// is no function body anywhere and has no record.
func (r *recorder) nameAbstract(rec *Function, m *types.Func, through types.Type, pos, kind string, once map[string]bool) {
	for _, name := range r.names.abstract(m, through) {
		if !once[name] {
			rec.Uses = append(rec.Uses, Use{Target: name, At: pos, Kind: kind, Via: "interface"})
			r.used[Unrecorded{ID: name}] = true
			r.abstract[name] = true
		}
		if once != nil {
			once[name] = true
		}
	}
}

// write records in b what its source mentions: the uses the source writes,
// which are there whatever the compiler builds of them. A use names the
// function the type checker finds: a method as declared, whichever type it
// is called through, and a generic function without type arguments.
func (r *recorder) write(b *body) error {
	for _, m := range b.mentioned {
		kind := "ref"
		if m.call {
			kind = "call"
		}
		switch {
		case m.lit != nil:
			r.name(b.rec, m.lit, r.p.at(m.pos), kind, "static", nil)
		case m.f.Signature().Recv() != nil && types.IsInterface(m.f.Signature().Recv().Type()):
			r.nameAbstract(b.rec, m.f, m.through, r.p.at(m.pos), kind, nil)
		default:
			target := r.p.ssa.FuncValue(m.f.Origin())
			if target == nil {
				return fmt.Errorf("%s: %s names %s, which is no function the program has", r.p.at(m.pos), b.rec.ID, m.f.FullName())
			}
			r.name(b.rec, target, r.p.at(m.pos), kind, "static", nil)
		}
	}
	return nil
}

// compile records in b what its instructions say that the source does not:
// the uses of the functions the compiler makes, and, with derived, what the
// front-end makes of a call. The calls through an interface or a function
// value, and the reflective ones, are counted either way.
func (r *recorder) compile(b *body) {
	fn, rec := b.fn, b.rec
	// A function runs only after its package is initialized, and that
	// initializer calls those of the imported packages.
	if pkg := home(fn); pkg != nil && r.derived {
		if init := pkg.Func("init"); init != nil && init != fn {
			r.add(b, init, "", "call", "init", nil)
		}
	}
	// The body of a generic function leaves open what its type parameters
	// stand for; its instances do not.
	for _, instance := range r.found.instances[fn] {
		if use := (Use{Target: r.names.id(instance), At: "", Kind: "call", Via: "instance"}); !slices.Contains(rec.Uses, use) {
			rec.Uses = append(rec.Uses, use)
		}
	}
	// A reference is recorded where the source writes the function's name,
	// once for each place, however many instructions the value then flows
	// into; an instruction has no position that can be relied on to be
	// that place. A function literal is written where it stands. A
	// reference that no place in the source accounts for gets no position,
	// and so no exception can excuse it.
	written := map[*types.Func][]token.Pos{}
	for _, m := range b.mentioned {
		if m.f != nil && !m.call {
			written[m.f.Origin()] = append(written[m.f.Origin()], m.pos)
		}
	}
	named := map[*types.Func][]*ssa.Function{}
	for _, blk := range fn.Blocks {
		for _, instr := range blk.Instrs {
			if call, ok := instr.(ssa.CallInstruction); ok {
				at := r.p.at(instr.Pos())
				cc := call.Common()
				switch callee := cc.StaticCallee(); {
				case cc.IsInvoke():
					rec.Dynamic++
					if !b.writes("interface", nil) {
						r.nameAbstract(rec, cc.Method, cc.Value.Type(), at, "call", nil)
					}
					if !r.derived {
						break
					}
					// Two instances of one generic method both stand for
					// it, and bodies that share an id are one function.
					once := map[string]bool{}
					for _, m := range r.links.implementing(cc) {
						r.add(b, m, at, "call", "impl", once)
					}
				case callee != nil:
					// A package initializer calls those of the imported
					// packages and the init functions its package declares;
					// no source writes those calls.
					via := "static"
					if callee.Synthetic == "package initializer" || strings.HasPrefix(callee.Name(), "init#") {
						via = "init"
					}
					if via == "static" || r.derived {
						r.add(b, callee, at, "call", via, nil)
					}
					if name := r.names.id(callee); name == "(reflect.Value).Call" || name == "(reflect.Value).CallSlice" {
						rec.Reflective++
						if r.derived {
							rec.Unresolved = append(rec.Unresolved, Unresolved{At: at, Reason: "reflective call"})
						}
					}
				default:
					if _, builtin := cc.Value.(*ssa.Builtin); builtin {
						break
					}
					rec.Dynamic++
					if !r.derived {
						break
					}
					candidates := r.links.callees(cc.Signature())
					once := map[string]bool{}
					for _, c := range candidates {
						r.add(b, c, at, "call", "funcvalue", once)
					}
					if len(candidates) == 0 {
						rec.Unresolved = append(rec.Unresolved, Unresolved{At: at, Reason: "call through a function value with no known callee"})
					}
				}
			}
			for _, target := range referenced(instr) {
				obj, _ := target.Object().(*types.Func)
				switch {
				case target.Parent() == fn:
					r.add(b, target, r.p.at(target.Pos()), "ref", "static", nil)
				case obj == nil || len(written[obj.Origin()]) == 0:
					r.add(b, target, "", "ref", "static", nil)
				default:
					named[obj.Origin()] = append(named[obj.Origin()], target)
				}
			}
			// The position of a conversion is known only when the source
			// spells the conversion out. found holds the methods a
			// conversion carries only for the derived uses.
			if mi, ok := instr.(*ssa.MakeInterface); ok {
				for _, m := range r.found.converted[mi] {
					r.add(b, m, r.p.at(mi.Pos()), "ref", "convert", nil)
				}
			}
		}
	}
	for obj, targets := range named {
		for _, pos := range written[obj] {
			once := map[string]bool{}
			for _, target := range targets {
				r.add(b, target, r.p.at(pos), "ref", "static", once)
			}
		}
	}
}

// add records in b a use of target that an instruction makes.
func (r *recorder) add(b *body, target *ssa.Function, pos, kind, via string, once map[string]bool) {
	r.use(b, target, pos, kind, via, once)
	// found holds what a dependency is handed only for the derived uses.
	for _, m := range r.found.handed[target] {
		r.use(b, m, pos, "ref", "convert", once)
	}
	// The source names no function that the compiler makes to stand for a
	// method: the value of a method, a method expression. Where it calls
	// or references one, it names the method that function calls.
	if via != "static" || home(target) != nil {
		return
	}
	for _, blk := range target.Blocks {
		for _, instr := range blk.Instrs {
			call, ok := instr.(ssa.CallInstruction)
			if !ok {
				continue
			}
			if cc := call.Common(); !cc.IsInvoke() {
				if callee := cc.StaticCallee(); callee != nil {
					r.use(b, callee, pos, kind, via, once)
				}
			} else if !b.writes("interface", nil) {
				r.nameAbstract(b.rec, cc.Method, cc.Value.Type(), pos, kind, once)
			}
		}
	}
}

// use records in b a use of target and, since a rule names a generic
// function without type arguments, of the generic function of an
// instance; unless the source writes it.
func (r *recorder) use(b *body, target *ssa.Function, pos, kind, via string, once map[string]bool) {
	for _, target := range []*ssa.Function{target, target.Origin()} {
		if target != nil && !b.writes(via, target) {
			r.name(b.rec, target, pos, kind, via, once)
		}
	}
}

// links tells what a call may run whose callee the type checker does not
// know: of a call through an interface, the method of that name of every
// type found that implements the interface; of a call through a function
// value, every function found of the same signature whose value is taken
// somewhere, since a value that is never taken cannot be the callee.
type links struct {
	// methodsByID holds the methods found by name. A generic method is
	// none; its instances stand for it.
	methodsByID     map[string][]*ssa.Function
	implementations map[abstractMethod][]*ssa.Function
	// taken holds the functions whose value is taken, by signature.
	taken typeutil.Map
}

type abstractMethod struct {
	iface *types.Interface
	id    string
}

func newLinks(f *found) *links {
	l := &links{methodsByID: map[string][]*ssa.Function{}, implementations: map[abstractMethod][]*ssa.Function{}}
	for fn := range f.fns {
		if obj, ok := fn.Object().(*types.Func); ok && fn.Signature.Recv() != nil && (fn.TypeParams().Len() == 0 || len(fn.TypeArgs()) > 0) {
			l.methodsByID[obj.Id()] = append(l.methodsByID[obj.Id()], fn)
		}
	}
	isTaken := map[*ssa.Function]bool{}
	for fn := range f.fns {
		for _, b := range fn.Blocks {
			for _, instr := range b.Instrs {
				for _, target := range referenced(instr) {
					if !isTaken[target] {
						isTaken[target] = true
						group, _ := l.taken.At(target.Signature).([]*ssa.Function)
						l.taken.Set(target.Signature, append(group, target))
					}
				}
			}
		}
	}
	return l
}

// implementing lists the methods that the interface call may run.
func (l *links) implementing(call *ssa.CallCommon) []*ssa.Function {
	key := abstractMethod{call.Value.Type().Underlying().(*types.Interface), call.Method.Id()}
	out, ok := l.implementations[key]
	if !ok {
		for _, m := range l.methodsByID[key.id] {
			if types.Implements(m.Signature.Recv().Type(), key.iface) {
				out = append(out, m)
			}
		}
		l.implementations[key] = out
	}
	return out
}

// callees lists the functions that a call through a function value of the
// signature may run.
func (l *links) callees(sig *types.Signature) []*ssa.Function {
	candidates, _ := l.taken.At(sig).([]*ssa.Function)
	return candidates
}

// A mention is one place where the source names a function: f, or lit,
// the function made of a function literal or of the body of a loop over an
// iterator function. A place that calls what it names is where the call is
// made. through is the type that has the method f, when a selection names
// it: that of the value, or of the embedded field the method is promoted
// from.
type mention struct {
	f       *types.Func
	through types.Type
	lit     *ssa.Function
	pos     token.Pos
	call    bool
}

// mentions lists what code of pkg mentions, in the order it is written. The
// function literals in own, and the bodies of loops over iterator functions
// in it, are functions of their own, and are not read.
func mentions(pkg *packages.Package, code []ast.Node, own map[ast.Node]*ssa.Function) []mention {
	var found []mention
	// Where a call is made: at the keyword of the statement that starts
	// with it, else at its opening parenthesis.
	started := map[*ast.CallExpr]token.Pos{}
	called := map[ast.Node]token.Pos{}
	selected := map[*ast.Ident]types.Type{}
	name := func(n ast.Node, f *types.Func, lit *ssa.Function, pos token.Pos) {
		m := mention{f: f, lit: lit, pos: pos}
		if id, ok := n.(*ast.Ident); ok {
			m.through = selected[id]
		}
		if at, ok := called[n]; ok {
			m.pos, m.call = at, true
		}
		found = append(found, m)
	}
	var visit func(n ast.Node) bool
	visit = func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.GoStmt:
			started[n.Call] = n.Go
		case *ast.DeferStmt:
			started[n.Call] = n.Defer
		case *ast.CallExpr:
			at, ok := started[n]
			if !ok {
				at = n.Lparen
			}
			// F(x), pkg.F(x), v.M(x), the same with type arguments, and
			// func() {}().
			fun := ast.Unparen(n.Fun)
			switch instantiated := fun.(type) {
			case *ast.IndexExpr:
				fun = ast.Unparen(instantiated.X)
			case *ast.IndexListExpr:
				fun = ast.Unparen(instantiated.X)
			}
			switch fun := fun.(type) {
			case *ast.Ident:
				called[fun] = at
			case *ast.SelectorExpr:
				called[fun.Sel] = at
			case *ast.FuncLit:
				called[fun] = at
			}
		case *ast.FuncLit:
			// A literal the compiler made no function of, as in a function
			// without a name, is read with the code around it.
			if lit := own[n]; lit != nil {
				name(n, nil, lit, lit.Pos())
				return false
			}
		case *ast.RangeStmt:
			if lit := own[n]; lit != nil {
				name(n, nil, lit, lit.Pos())
				for _, e := range []ast.Expr{n.Key, n.Value, n.X} {
					if e != nil {
						ast.Inspect(e, visit)
					}
				}
				return false
			}
		case *ast.SelectorExpr:
			if sel := pkg.TypesInfo.Selections[n]; sel != nil {
				t := sel.Recv()
				for _, field := range sel.Index()[:len(sel.Index())-1] {
					if p, ok := t.Underlying().(*types.Pointer); ok {
						t = p.Elem()
					}
					t = t.Underlying().(*types.Struct).Field(field).Type()
				}
				selected[n.Sel] = t
			}
		case *ast.Ident:
			if f, ok := pkg.TypesInfo.Uses[n].(*types.Func); ok {
				name(n, f, nil, n.Pos())
			}
		}
		return true
	}
	for _, n := range code {
		ast.Inspect(n, visit)
	}
	return found
}
