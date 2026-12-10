package extract

import (
	"go/token"
	"go/types"
	"strings"

	"golang.org/x/tools/go/ssa"
	"golang.org/x/tools/go/ssa/ssautil"
	"golang.org/x/tools/go/types/typeutil"
)

// found is what search finds: the functions to record, and what the records
// will need to know of them that only the search works out. It is complete
// when search returns; no later phase adds to it.
type found struct {
	fns map[*ssa.Function]bool
	// instances holds the instances of each generic function.
	instances map[*ssa.Function][]*ssa.Function
	// handed holds, for an instance of a generic function or method of a
	// dependency, the methods its type arguments carry with them; see
	// handedOf. converted holds, for each conversion to an interface in a
	// body found, the methods the converted value carries with it. Both
	// are worked out only for the derived uses.
	handed    map[*ssa.Function][]*ssa.Function
	converted map[*ssa.MakeInterface][]*ssa.Function
}

// search finds the functions to record: everything ssautil finds, plus what
// it leaves out. It skips the methods of generic types, which rules name,
// and whatever only those bodies mention or hand over. Every body found is
// searched the same way, whoever found it: the functions it names, its
// function literals, and the methods of every value it converts to an
// interface or hands to a dependency, since code the facts do not cover can
// call those.
//
// The records are made of what search returns, in no order. A function
// found while they are made would have a record or not as that order has
// it, so everything a record needs of the search is worked out here.
//
// Without derived, the search finds the same functions: the methods of a
// value converted to an interface are found as before, since the instances
// of a generic function among them are what forbid-static-reach searches.
// It only does not list, for each conversion and each instance handed to a
// dependency, all the methods that reach it.
func search(p *program, derived bool) *found {
	f := &found{fns: map[*ssa.Function]bool{}, instances: map[*ssa.Function][]*ssa.Function{}, handed: map[*ssa.Function][]*ssa.Function{}, converted: map[*ssa.MakeInterface][]*ssa.Function{}}
	var queue []*ssa.Function
	enqueue := func(fn *ssa.Function) {
		if fn != nil && !f.fns[fn] {
			f.fns[fn] = true
			queue = append(queue, fn)
		}
	}
	refl := newReflection(p, enqueue)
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
		if handed := handedOf(p, refl, fn); handed != nil && derived {
			f.handed[fn] = handed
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
					if derived {
						f.converted[mi] = refl.implemented(mi.X.Type())
					} else {
						refl.of(mi.X.Type())
					}
				}
			}
		}
	}
	return f
}

// handedOf lists the methods that fn's type arguments carry with them, when
// fn is an instance of a generic function or method of a dependency. Its
// body is not analyzed, and may convert a value of a type argument to an
// interface, or call a method through the constraint of a type parameter:
// a use of fn hands it those methods as a conversion would.
func handedOf(p *program, refl *reflection, fn *ssa.Function) []*ssa.Function {
	if fn.Origin() == nil || p.analyzed[home(fn)] != nil {
		return nil
	}
	var out []*ssa.Function
	for _, t := range fn.TypeArgs() {
		out = append(out, refl.implemented(t)...)
	}
	return out
}

// A value converted to an interface can be taken apart by reflection, which
// code the facts do not cover (fmt, encoding/json, text/template) uses to
// call the methods of whatever it finds inside. A reflection holds, for each
// type it has met, a reflected: the type's own methods and the types
// reflection reaches from it in one step, the way go/callgraph/rta closes
// over runtime types. Meeting a type hands every method in its method set
// to found, the compiler-made ones included: a value of the type can be in
// an interface, so each can be the callee of an interface call.
type reflection struct {
	p       *program
	found   func(*ssa.Function)
	types   typeutil.Map
	carried map[*reflected][]*ssa.Function
}

type reflected struct {
	methods []*ssa.Function
	elems   []*reflected
}

func newReflection(p *program, found func(*ssa.Function)) *reflection {
	return &reflection{p: p, found: found, carried: map[*reflected][]*ssa.Function{}}
}

// of returns what reflection reaches from t in one step.
func (rf *reflection) of(t types.Type) *reflected {
	t = types.Unalias(t)
	if r, ok := rf.types.At(t).(*reflected); ok {
		return r
	}
	r := &reflected{}
	rf.types.Set(t, r)
	elem := func(t types.Type) { r.elems = append(r.elems, rf.of(t)) }
	tuple := func(t *types.Tuple) {
		for i := range t.Len() {
			elem(t.At(i).Type())
		}
	}
	mset := rf.p.ssa.MethodSets.MethodSet(t)
	for i := range mset.Len() {
		sig := mset.At(i).Type().(*types.Signature)
		// Calling a method hands back its results, and its parameter
		// types can be made from nothing.
		tuple(sig.Params())
		tuple(sig.Results())
		m := rf.p.ssa.MethodValue(mset.At(i))
		if m == nil {
			continue
		}
		rf.found(m)
		// A method matters when the analyzed packages declare it, or when
		// it is the compiler-made wrapper for a method of an embedded
		// interface, behind which any implementation may stand. Any
		// other wrapper only calls a method that is found on the way
		// through the pointer or the embedded field, or one of a
		// dependency, whose code the facts do not have.
		if rf.p.analyzed[home(m)] != nil || types.IsInterface(m.Object().(*types.Func).Signature().Recv().Type()) {
			r.methods = append(r.methods, m)
		}
	}
	switch t := t.(type) {
	case *types.Named:
		elem(types.NewPointer(t)) // an addressable value gives a pointer, with its methods
		elem(t.Underlying())
		// The methods of a dependency's generic type can make a value
		// of a type argument that no value of the type holds.
		if pkg := t.Obj().Pkg(); pkg != nil && rf.p.analyzed[rf.p.ssa.Package(pkg)] == nil {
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
func (rf *reflection) implemented(t types.Type) []*ssa.Function {
	start := rf.of(t)
	if out, ok := rf.carried[start]; ok {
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
	rf.carried[start] = out
	return out
}
