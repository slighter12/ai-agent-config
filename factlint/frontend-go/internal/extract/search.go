package extract

import (
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/ssa"
	"golang.org/x/tools/go/ssa/ssautil"
	"golang.org/x/tools/go/types/typeutil"
)

// found is what search finds: the functions to record, and the instances
// of each generic function among them. It is complete when search returns;
// no later phase adds to it.
type found struct {
	fns map[*ssa.Function]bool
	// instances holds the instances of each generic function.
	instances map[*ssa.Function][]*ssa.Function
}

// search finds the functions to record: everything ssautil finds, the
// methods of the types the analyzed packages declare, which rules name,
// and every function a body found names or writes inside it. It also finds
// the methods of every type that a body converts to an interface or hands
// to a dependency as a type argument, and of the types reflection reaches
// from it: among them are instances of generic functions, which no
// instruction names, and forbid-static-reach searches every instance of a
// generic function it reaches. Every body found is searched the same way,
// whoever found it.
//
// The records are made of what search returns, in no order. A function
// found while they are made would have a record or not as that order has
// it, so everything a record needs of the search is worked out here.
func search(p *program) *found {
	f := &found{fns: map[*ssa.Function]bool{}, instances: map[*ssa.Function][]*ssa.Function{}}
	var queue []*ssa.Function
	enqueue := func(fn *ssa.Function) {
		if fn != nil && !f.fns[fn] {
			f.fns[fn] = true
			queue = append(queue, fn)
		}
	}
	refl := &reflection{p: p, found: enqueue}
	for fn := range ssautil.AllFunctions(p.ssa) {
		enqueue(fn)
	}
	for pkg := range p.analyzed {
		for _, member := range pkg.Members {
			if named, ok := member.Type().(*types.Named); ok && member.Token() == token.TYPE {
				for i := range named.NumMethods() {
					enqueue(p.ssa.FuncValue(named.Method(i)))
				}
			}
		}
	}
	for len(queue) > 0 {
		fn := queue[0]
		queue = queue[1:]
		// The function the compiler makes to call a generic function with
		// the type parameters of the caller (an instantiation wrapper) has
		// an origin as well. It only calls the generic function, which
		// makes its calls itself: it is no instance.
		if origin := fn.Origin(); origin != nil && !strings.HasPrefix(fn.Synthetic, "instantiation wrapper ") {
			f.instances[origin] = append(f.instances[origin], fn)
		}
		// The body of an instance of a dependency's generic function is not
		// analyzed, and may convert a value of a type argument to an
		// interface.
		if fn.Origin() != nil && p.analyzed[home(fn)] == nil {
			for _, t := range fn.TypeArgs() {
				refl.reach(t)
			}
		}
		// A function literal in code that cannot run is in no instruction.
		for _, anon := range fn.AnonFuncs {
			enqueue(anon)
		}
		for _, b := range fn.Blocks {
			for _, instr := range b.Instrs {
				for _, op := range instr.Operands(nil) {
					if target, ok := (*op).(*ssa.Function); ok {
						enqueue(target)
					}
				}
				if mi, ok := instr.(*ssa.MakeInterface); ok {
					refl.reach(mi.X.Type())
				}
			}
		}
	}
	return f
}

// A value converted to an interface can be taken apart by reflection, which
// code the facts do not cover (fmt, encoding/json, text/template) uses to
// call the methods of whatever it finds inside. A reflection finds the
// methods of each type it is handed and of the types reflection reaches
// from it, the way go/callgraph/rta closes over runtime types, the
// compiler-made ones included.
type reflection struct {
	p     *program
	found func(*ssa.Function)
	seen  typeutil.Map
}

// reach finds the methods of t and of every type reflection reaches from
// t: through pointers, slices, arrays, channels, maps, struct fields, the
// parameters and results of methods and function types, and the type
// arguments of a dependency's generic type.
func (rf *reflection) reach(t types.Type) {
	t = types.Unalias(t)
	if rf.seen.At(t) != nil {
		return
	}
	rf.seen.Set(t, true)
	tuple := func(t *types.Tuple) {
		for i := range t.Len() {
			rf.reach(t.At(i).Type())
		}
	}
	mset := rf.p.ssa.MethodSets.MethodSet(t)
	for i := range mset.Len() {
		sig := mset.At(i).Type().(*types.Signature)
		// Calling a method hands back its results, and its parameter
		// types can be made from nothing.
		tuple(sig.Params())
		tuple(sig.Results())
		if m := rf.p.ssa.MethodValue(mset.At(i)); m != nil {
			rf.found(m)
		}
	}
	switch t := t.(type) {
	case *types.Named:
		rf.reach(types.NewPointer(t)) // an addressable value gives a pointer, with its methods
		rf.reach(t.Underlying())
		// The methods of a dependency's generic type can make a value
		// of a type argument that no value of the type holds.
		if pkg := t.Obj().Pkg(); pkg != nil && rf.p.analyzed[rf.p.ssa.Package(pkg)] == nil {
			for i := range t.TypeArgs().Len() {
				rf.reach(t.TypeArgs().At(i))
			}
		}
	case *types.Pointer:
		rf.reach(t.Elem())
	case *types.Slice:
		rf.reach(t.Elem())
	case *types.Array:
		rf.reach(t.Elem())
	case *types.Chan:
		rf.reach(t.Elem())
	case *types.Map:
		rf.reach(t.Key())
		rf.reach(t.Elem())
	case *types.Struct:
		for i := range t.NumFields() {
			rf.reach(t.Field(i).Type())
		}
	case *types.Signature:
		tuple(t.Params())
		tuple(t.Results())
	}
}
