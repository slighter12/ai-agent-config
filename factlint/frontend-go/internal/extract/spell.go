package extract

import (
	"cmp"
	"fmt"
	"go/types"
	"slices"
	"strconv"
	"strings"

	"golang.org/x/tools/go/ssa"
	"golang.org/x/tools/go/types/typeutil"
)

// A speller writes every type and every function name that an id holds.
// It is the one place that does: a record, a use, and the lists of the
// declared, embedded, unrecorded and aliased functions cannot disagree on
// how a type is written.
//
// A type has one spelling, and two types that differ have two:
//
//   - a name an alias gives a type is not written: the type is, and so
//     uint8 for byte, int32 for rune, any for the interface without a
//     method;
//   - a named type is written with the path of its package, pkg.T, and with
//     its type arguments;
//   - a function type is written without the names of its parameters and
//     results;
//   - a struct is written with the names, types and tags of its fields. A
//     field or method name that is not exported is written with the path of
//     its package, and an embedded field that an alias gives another name
//     than its type has is written as "name = type";
//   - an interface without a name is written from what it is, not from how
//     the source writes it: all its methods in the order of their names,
//     those it has from an interface it embeds included, then "comparable"
//     if it holds only comparable types, then the terms of its type set,
//     sorted, with a term left out that another one holds;
//   - a type parameter is written by its name where the id names what
//     declares it (the receiver of a method of a generic type, a generic
//     interface), and with the function, method, type or generic alias
//     that declares it everywhere else: pkg.F.T.
//
// A type that a function declares is written as one of that name that the
// package declares, pkg.name, in every instance of a generic function too:
// nothing short of a position tells them apart.
type speller struct {
	// closed holds the spellings of the types written without type
	// parameters of their own, by the type as the compiler holds it.
	closed map[types.Type]string
	// spelled holds the same by the type itself: two types that are
	// identical must have one spelling.
	spelled typeutil.Map
	// declarers says, for a type parameter, what declares it. A package is
	// scanned for them when the first one of its type parameters comes up;
	// local holds, for the analyzed packages, what each declares inside its
	// functions.
	declarers map[*types.TypeParam]string
	scanned   map[*types.Package]bool
	local     map[*types.Package]*types.Info
	// err is the first reason why some id could not be written.
	err error
}

func newSpeller(local map[*types.Package]*types.Info) *speller {
	return &speller{closed: map[types.Type]string{}, declarers: map[*types.TypeParam]string{}, scanned: map[*types.Package]bool{}, local: local}
}

func (s *speller) fail(format string, args ...any) {
	if s.err == nil {
		s.err = fmt.Errorf(format, args...)
	}
}

// function names a function by its receiver, or else its package, and its
// name. own are the type parameters that the function declares itself.
func (s *speller) function(pkg string, recv types.Type, own []*types.TypeParam, name string) string {
	switch {
	case recv != nil:
		return "(" + s.typ(recv, own) + ")." + name
	case pkg != "":
		return pkg + "." + name
	}
	return name
}

// declared names a function or method as the type checker knows it: the
// method of an interface through the interface that declares it.
func (s *speller) declared(f *types.Func) string {
	pkg := ""
	if f.Pkg() != nil {
		pkg = f.Pkg().Path()
	}
	if recv := f.Signature().Recv(); recv != nil {
		return s.function(pkg, recv.Type(), params(f.Signature().RecvTypeParams()), f.Name())
	}
	return s.function(pkg, nil, nil, f.Name())
}

// built names a function the compiler has built that is written inside no
// other. The compiler's own name for it holds types as the compiler prints
// them, so the name is taken apart and put together again: the same parts
// with the compiler's printing must give the compiler's name, or the
// function is of a kind that is not known here.
func (s *speller) built(fn *ssa.Function) string {
	base, suffix := fn.Name(), ""
	for _, made := range []string{"$thunk", "$bound"} {
		if rest, ok := strings.CutSuffix(base, made); ok {
			base, suffix = rest, made
		}
	}
	// The type arguments of a function or of a generic method are part of
	// its name; those of the type of a receiver are in the receiver.
	var args []types.Type
	if i := strings.IndexByte(base, '['); i >= 0 {
		all := fn.TypeArgs()
		for n := len(all); n > 0 && args == nil; n-- {
			if base[i:] == "["+list(all[len(all)-n:], func(t types.Type) string { return types.TypeString(t, nil) })+"]" {
				args = all[len(all)-n:]
			}
		}
		base = base[:i]
	}
	var recv types.Type
	switch {
	case fn.Signature.Recv() != nil:
		recv = fn.Signature.Recv().Type()
	case suffix == "$thunk" && fn.Signature.Params().Len() > 0:
		recv = fn.Signature.Params().At(0).Type()
	case suffix == "$bound" && len(fn.FreeVars) == 1:
		recv = fn.FreeVars[0].Type()
	}
	// A generic function declares the type parameters its receiver is
	// written with; an instance has none of its own.
	var own []*types.TypeParam
	if len(fn.TypeArgs()) == 0 {
		own = params(fn.TypeParams())
	}
	compose := func(typ func(types.Type) string) string {
		name := base
		if len(args) > 0 {
			name += "[" + list(args, typ) + "]"
		}
		name += suffix
		switch {
		case recv != nil:
			return "(" + typ(recv) + ")." + name
		case pkgPath(fn) != "":
			return pkgPath(fn) + "." + name
		}
		return name
	}
	if got := compose(func(t types.Type) string { return types.TypeString(t, nil) }); got != fn.String() {
		s.fail("cannot take the name of the function %q apart: its parts give %q", fn.String(), got)
	}
	return compose(func(t types.Type) string { return s.typ(t, own) })
}

// made says what a function the compiler makes is, for the functions that
// would otherwise be named like another: the compiler's description, with
// the method it is made for named as an id names it.
func (s *speller) made(fn *ssa.Function) string {
	for _, kind := range []string{"wrapper for ", "thunk for ", "bound method wrapper for "} {
		if !strings.HasPrefix(fn.Synthetic, kind) {
			continue
		}
		obj, ok := fn.Object().(*types.Func)
		if !ok || fn.Synthetic != kind+obj.String() {
			s.fail("cannot tell what the function %q is made for: %q", fn.String(), fn.Synthetic)
			return fn.Synthetic
		}
		return kind + "func " + s.declared(obj) + s.parameters(obj.Signature(), nil)
	}
	return fn.Synthetic
}

// params lists the type parameters of a list.
func params(list *types.TypeParamList) []*types.TypeParam {
	out := make([]*types.TypeParam, list.Len())
	for i := range out {
		out[i] = list.At(i)
	}
	return out
}

// list writes types with commas between them.
func list(ts []types.Type, typ func(types.Type) string) string {
	out := make([]string, len(ts))
	for i, t := range ts {
		out[i] = typ(t)
	}
	return strings.Join(out, ", ")
}

// typ writes t. own are the type parameters written by their name alone.
func (s *speller) typ(t types.Type, own []*types.TypeParam) string {
	if len(own) > 0 {
		return s.write(t, own)
	}
	out, ok := s.closed[t]
	if !ok {
		out = s.write(t, nil)
		s.closed[t] = out
		// The compiler holds one type in many forms: with and without the
		// names aliases give it, and for every place that writes it. All of
		// them are one type and must be written one way, or the facts would
		// depend on which form came up first.
		if before, ok := s.spelled.At(t).(string); ok && before != out {
			s.fail("one type is written two ways: %q and %q", before, out)
		}
		s.spelled.Set(t, out)
	}
	return out
}

func (s *speller) write(t types.Type, own []*types.TypeParam) string {
	typ := func(t types.Type) string { return s.typ(t, own) }
	switch t := types.Unalias(t).(type) {
	case *types.Basic:
		// byte and rune are other names for uint8 and int32.
		if int(t.Kind()) < len(types.Typ) {
			return types.Typ[t.Kind()].String()
		}
		return t.String()
	case *types.Named:
		name := t.Obj().Name()
		if pkg := t.Obj().Pkg(); pkg != nil {
			name = pkg.Path() + "." + name
		}
		args := make([]types.Type, t.TypeArgs().Len())
		for i := range args {
			args[i] = t.TypeArgs().At(i)
		}
		if len(args) > 0 {
			return name + "[" + list(args, typ) + "]"
		}
		// A generic type that is not instantiated is the receiver of the
		// methods of a generic interface, which are named with the type
		// parameters the interface declares.
		if params := t.TypeParams(); params.Len() > 0 {
			names := make([]string, params.Len())
			for i := range names {
				names[i] = params.At(i).Obj().Name()
			}
			return name + "[" + strings.Join(names, ", ") + "]"
		}
		return name
	case *types.TypeParam:
		if slices.Contains(own, t) {
			return t.Obj().Name()
		}
		return s.declarer(t) + "." + t.Obj().Name()
	case *types.Pointer:
		return "*" + typ(t.Elem())
	case *types.Slice:
		return "[]" + typ(t.Elem())
	case *types.Array:
		return "[" + strconv.FormatInt(t.Len(), 10) + "]" + typ(t.Elem())
	case *types.Map:
		return "map[" + typ(t.Key()) + "]" + typ(t.Elem())
	case *types.Chan:
		elem := typ(t.Elem())
		switch t.Dir() {
		case types.SendOnly:
			return "chan<- " + elem
		case types.RecvOnly:
			return "<-chan " + elem
		}
		// chan (<-chan T) is another type than chan<- chan T.
		if inner, ok := types.Unalias(t.Elem()).(*types.Chan); ok && inner.Dir() == types.RecvOnly {
			return "chan (" + elem + ")"
		}
		return "chan " + elem
	case *types.Signature:
		return "func" + s.signature(t, own)
	case *types.Tuple:
		return s.tuple(t, false, own)
	case *types.Struct:
		fields := make([]string, t.NumFields())
		for i := range fields {
			f := t.Field(i)
			fields[i] = member(f) + " " + typ(f.Type())
			if f.Embedded() {
				// An embedded field has the name of its type, unless an
				// alias gives the type another, and is a name of the
				// package that writes it when it is not exported.
				name, pkg := typeName(f.Type())
				if fields[i] = typ(f.Type()); f.Name() != name || !f.Exported() && f.Pkg() != pkg {
					fields[i] = member(f) + " = " + fields[i]
				}
			}
			if tag := t.Tag(i); tag != "" {
				fields[i] += " " + strconv.Quote(tag)
			}
		}
		return "struct{" + strings.Join(fields, "; ") + "}"
	case *types.Interface:
		return s.iface(t, own)
	}
	s.fail("cannot write the type %s in an id", t)
	return t.String()
}

// member writes the name of a field or method. One that is not exported
// is another name in each package.
func member(obj types.Object) string {
	if obj.Exported() || obj.Pkg() == nil {
		return obj.Name()
	}
	return obj.Pkg().Path() + "." + obj.Name()
}

// typeName is the name that a field embedding t has when no alias gives it
// another, and the package that declares the type.
func typeName(t types.Type) (string, *types.Package) {
	t = types.Unalias(t)
	if p, ok := t.(*types.Pointer); ok {
		t = types.Unalias(p.Elem())
	}
	switch t := t.(type) {
	case *types.Named:
		return t.Obj().Name(), t.Obj().Pkg()
	case *types.Basic:
		if int(t.Kind()) < len(types.Typ) {
			return types.Typ[t.Kind()].Name(), nil
		}
	}
	return "", nil
}

// signature writes the parameters and results of a function type. That of
// a generic function is no type that an id could hold.
func (s *speller) signature(sig *types.Signature, own []*types.TypeParam) string {
	if sig.TypeParams().Len() > 0 {
		s.fail("cannot write the type of a generic function in an id: %s", sig)
	}
	return s.parameters(sig, own)
}

// parameters writes the parameters and results of sig, without their names.
func (s *speller) parameters(sig *types.Signature, own []*types.TypeParam) string {
	out := "(" + s.tuple(sig.Params(), sig.Variadic(), own) + ")"
	switch results := sig.Results(); results.Len() {
	case 0:
	case 1:
		out += " " + s.typ(results.At(0).Type(), own)
	default:
		out += " (" + s.tuple(results, false, own) + ")"
	}
	return out
}

func (s *speller) tuple(t *types.Tuple, variadic bool, own []*types.TypeParam) string {
	out := make([]string, t.Len())
	for i := range out {
		out[i] = s.typ(t.At(i).Type(), own)
		if slice, ok := types.Unalias(t.At(i).Type()).(*types.Slice); ok && variadic && i == len(out)-1 {
			out[i] = "..." + s.typ(slice.Elem(), own)
		}
	}
	return strings.Join(out, ", ")
}

// iface writes an interface without a name from its methods and its type
// set.
func (s *speller) iface(t *types.Interface, own []*types.TypeParam) string {
	methods := make([]*types.Func, t.NumMethods())
	for i := range methods {
		methods[i] = t.Method(i)
	}
	slices.SortFunc(methods, func(a, b *types.Func) int {
		return cmp.Or(strings.Compare(a.Name(), b.Name()), strings.Compare(member(a), member(b)))
	})
	var parts []string
	for _, m := range methods {
		parts = append(parts, member(m)+s.signature(m.Signature(), own))
	}
	set := typeSetOf(t)
	switch {
	case set.all && set.comparable:
		parts = append(parts, "comparable")
	case set.all:
	case len(set.terms) == 0:
		parts = append(parts, "<none>")
	default:
		terms := make([]string, len(set.terms))
		for i, term := range set.terms {
			if terms[i] = s.typ(term.typ, own); term.tilde {
				terms[i] = "~" + terms[i]
			}
		}
		slices.SortFunc(terms, func(a, b string) int {
			return cmp.Or(strings.Compare(strings.TrimPrefix(a, "~"), strings.TrimPrefix(b, "~")), strings.Compare(a, b))
		})
		parts = append(parts, strings.Join(terms, " | "))
	}
	if len(parts) == 0 {
		return "any"
	}
	return "interface{" + strings.Join(parts, "; ") + "}"
}

// A term is a type of a type set, or with tilde every type whose
// underlying type it is.
type term struct {
	tilde bool
	typ   types.Type
}

// holds reports whether every type of b is one of a.
func (a term) holds(b term) bool {
	if a.tilde {
		return types.Identical(a.typ, b.typ.Underlying())
	}
	return !b.tilde && types.Identical(a.typ, b.typ)
}

// A typeSet is the set of types an interface allows, apart from what its
// methods ask for: all types, or those of its terms, none left out that
// another holds; and with comparable, of all types only those that can be
// compared.
type typeSet struct {
	all, comparable bool
	terms           []term
}

// add puts a term into the set, which then holds no term twice.
func (set *typeSet) add(t term) {
	if set.all || slices.ContainsFunc(set.terms, func(held term) bool { return held.holds(t) }) {
		return
	}
	set.terms = append(slices.DeleteFunc(set.terms, func(held term) bool { return t.holds(held) }), t)
}

// typeSetOf works out the type set of t the way the type checker does:
// what t embeds is intersected, and the terms of a union are united.
func typeSetOf(t *types.Interface) typeSet {
	// The builtin comparable is an interface that embeds nothing.
	set := typeSet{all: true, comparable: t.NumEmbeddeds() == 0 && t.IsComparable()}
	for i := range t.NumEmbeddeds() {
		embedded := typeSet{}
		switch e := types.Unalias(t.EmbeddedType(i)).(type) {
		case *types.Union:
			for j := range e.Len() {
				if inner, ok := e.Term(j).Type().Underlying().(*types.Interface); ok {
					// A term that is an interface stands for its type set.
					of := typeSetOf(inner)
					embedded.all = embedded.all || of.all
					for _, held := range of.terms {
						embedded.add(held)
					}
				} else {
					embedded.add(term{e.Term(j).Tilde(), types.Unalias(e.Term(j).Type())})
				}
			}
			if embedded.all {
				embedded.terms = nil
			}
		default:
			if inner, ok := e.Underlying().(*types.Interface); ok {
				embedded = typeSetOf(inner)
			} else {
				embedded.add(term{false, e})
			}
		}
		set = set.intersect(embedded)
	}
	return set
}

// intersect returns the types that are in both sets.
func (set typeSet) intersect(other typeSet) typeSet {
	out := typeSet{all: set.all && other.all, comparable: set.comparable || other.comparable}
	switch {
	case set.all:
		out.terms = other.terms
	case other.all:
		out.terms = set.terms
	default:
		for _, a := range set.terms {
			for _, b := range other.terms {
				switch {
				case a.holds(b):
					out.add(b)
				case b.holds(a):
					out.add(a)
				}
			}
		}
	}
	// Of a set of terms, comparable keeps the comparable ones, and then
	// says nothing more.
	if out.comparable && !out.all {
		out.terms = slices.DeleteFunc(slices.Clone(out.terms), func(t term) bool { return !strictlyComparable(t.typ) })
		out.comparable = false
	}
	return out
}

// strictlyComparable reports whether every value of type t can be compared
// without a panic, which is what comparable asks of a type argument.
func strictlyComparable(t types.Type) bool {
	switch t := t.Underlying().(type) {
	case *types.Basic:
		return t.Kind() != types.UntypedNil
	case *types.Pointer, *types.Chan:
		return true
	case *types.Struct:
		for i := range t.NumFields() {
			if !strictlyComparable(t.Field(i).Type()) {
				return false
			}
		}
		return true
	case *types.Array:
		return strictlyComparable(t.Elem())
	case *types.Interface:
		return t.IsComparable()
	}
	return false
}

// declarer names the function, method, type or generic alias that
// declares the type parameter tp.
func (s *speller) declarer(tp *types.TypeParam) string {
	pkg := tp.Obj().Pkg()
	if pkg != nil && !s.scanned[pkg] {
		s.scanned[pkg] = true
		declares := func(params *types.TypeParamList, by string) {
			for i := range params.Len() {
				s.declarers[params.At(i)] = by
			}
		}
		of := func(obj types.Object) {
			name := pkg.Path() + "." + obj.Name()
			switch obj := obj.(type) {
			case *types.Func:
				declares(obj.Signature().TypeParams(), name)
			case *types.TypeName:
				// A generic alias declares the type parameters that its
				// right side is written over; the alias is no type, and is
				// written only here, to say whose they are.
				if alias, ok := obj.Type().(*types.Alias); ok {
					declares(alias.TypeParams(), name)
				}
				if named, ok := obj.Type().(*types.Named); ok {
					declares(named.TypeParams(), name)
					for i := range named.NumMethods() {
						m := named.Method(i)
						declares(m.Signature().RecvTypeParams(), name+"."+m.Name())
						declares(m.Signature().TypeParams(), name+"."+m.Name())
					}
				}
			}
		}
		for _, name := range pkg.Scope().Names() {
			of(pkg.Scope().Lookup(name))
		}
		// A generic type can be declared inside a function.
		if info := s.local[pkg]; info != nil {
			for _, obj := range info.Defs {
				if _, ok := obj.(*types.TypeName); ok && obj.Parent() != pkg.Scope() {
					of(obj)
				}
			}
		}
	}
	by, ok := s.declarers[tp]
	if !ok {
		s.fail("cannot tell what declares the type parameter %s", tp)
	}
	return by
}
