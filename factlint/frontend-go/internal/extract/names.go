package extract

import (
	"fmt"
	"go/types"
	"slices"
	"sort"
	"strings"

	"golang.org/x/tools/go/ssa"
)

// A namer gives every function its id. Every function gets an id that no
// other function has, unless the two are one thing built twice. A declared
// function keeps its plain name, which is what a rule writes. A
// compiler-made function that is named like another function says what it
// is after the name: the wrapper that promotes an unexported method of
// another package is named like a method of that name that its receiver
// declares. Which names are alike is decided on the names as the ids write
// them, not as the compiler prints them: a method declared through an alias
// of its type is named by the type.
type namer struct {
	// spell writes every type an id holds; see there for how.
	spell *speller
	// byName holds the functions found, written inside no other, by the
	// name spell gives them and by what the compiler made them for: "" for
	// a declared function.
	byName map[string]map[string][]*ssa.Function
	ids    map[*ssa.Function]string
}

// nameFunctions settles which functions found share a name, and fails when
// two declared functions do.
func nameFunctions(p *program, f *found) (*namer, error) {
	local := map[*types.Package]*types.Info{}
	for _, pkg := range p.analyzed {
		local[pkg.Types] = pkg.TypesInfo
	}
	n := &namer{spell: newSpeller(local), byName: map[string]map[string][]*ssa.Function{}, ids: map[*ssa.Function]string{}}
	for fn := range f.fns {
		fn = top(fn)
		name := n.spell.built(fn)
		if n.byName[name] == nil {
			n.byName[name] = map[string][]*ssa.Function{}
		}
		if group := n.byName[name]; !slices.Contains(group[n.madeBy(fn)], fn) {
			group[n.madeBy(fn)] = append(group[n.madeBy(fn)], fn)
		}
	}
	var clashes []string
	for name, group := range n.byName {
		if len(group[""]) > 1 {
			clashes = append(clashes, name)
		}
	}
	if len(clashes) > 0 {
		sort.Strings(clashes)
		return nil, fmt.Errorf("%d name(s) each stand for more than one declared function, first: %q", len(clashes), clashes[0])
	}
	return n, nil
}

// madeBy says what the compiler made fn for, or "" for a declared function,
// of a dependency too.
func (n *namer) madeBy(fn *ssa.Function) string {
	if fn.Synthetic == "" || strings.HasPrefix(fn.Synthetic, "from type information") {
		return ""
	}
	return n.spell.made(fn)
}

// top returns the function that fn is written inside of, at any depth, or
// fn itself.
func top(fn *ssa.Function) *ssa.Function {
	for fn.Parent() != nil {
		fn = fn.Parent()
	}
	return fn
}

// id names fn.
func (n *namer) id(fn *ssa.Function) string {
	if name, ok := n.ids[fn]; ok {
		return name
	}
	if outer := top(fn); outer != fn {
		// A function literal is named after the function around it.
		n.ids[fn] = n.id(outer) + strings.TrimPrefix(fn.String(), outer.String())
		return n.ids[fn]
	}
	name := n.spell.built(fn)
	if by := n.madeBy(fn); by != "" && len(n.byName[name]) > 1 {
		name += " [" + by + "]"
	}
	n.ids[fn] = name
	return name
}

// abstract names the method m of an interface, used through a value of the
// type through. A method is named where it is declared: through the
// interface that declares it, a generic one with its type parameters by
// name, (pkg.I[X]).M. The method of an instance of a generic interface is
// that and also the method as declared, which is what a rule names. The
// interface over a type parameter of the body that uses it is no instance:
// it names a type that only that body knows, and each instance of the body
// says which instance it is. Such a use is one of the method as declared,
// once.
//
// An interface without a name declares nothing that another place could
// not write again, and is the same type however it comes by its methods: a
// method used through one is named through it, written out,
// (interface{M()}).M, whichever interface declares the method, and where it
// is declared as well. The last name is always the method as declared.
func (n *namer) abstract(m *types.Func, through types.Type) []string {
	var names []string
	name := func(as string) {
		names = append(slices.DeleteFunc(names, func(other string) bool { return other == as }), as)
	}
	if param, ok := types.Unalias(through).(*types.TypeParam); ok {
		through = param.Constraint()
	}
	if unnamed, ok := types.Unalias(through).(*types.Interface); ok {
		name(n.spell.function("", unnamed, nil, m.Name()))
	}
	if m.Origin() != m && !open(m.Signature().Recv().Type()) {
		name(n.spell.declared(m))
	}
	name(n.spell.declared(m.Origin()))
	return names
}

// standsFor names the declared function that fn, a body the compiler
// makes, stands for: the generic function of an instance, and the method
// that a wrapper calls.
func (n *namer) standsFor(fn *ssa.Function) string {
	if origin := fn.Origin(); origin != nil {
		return n.id(origin)
	}
	if fn.Parent() != nil {
		return ""
	}
	for _, b := range fn.Blocks {
		for _, instr := range b.Instrs {
			call, ok := instr.(ssa.CallInstruction)
			if !ok {
				continue
			}
			// A wrapper first checks its receiver, with a builtin.
			if _, builtin := call.Common().Value.(*ssa.Builtin); builtin {
				continue
			}
			switch callee := call.Common().StaticCallee(); {
			case call.Common().IsInvoke():
				names := n.abstract(call.Common().Method, call.Common().Value.Type())
				return names[len(names)-1]
			case callee == nil || callee == fn:
				return ""
			case callee.Pkg != nil:
				return n.id(callee)
			default:
				return n.standsFor(callee)
			}
		}
	}
	return ""
}
