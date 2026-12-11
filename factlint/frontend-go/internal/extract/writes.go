package extract

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
	"strings"

	"golang.org/x/tools/go/packages"
	"golang.org/x/tools/go/ssa"
)

// ValueType is a type that the analyzed packages declare by name and give
// constants of their own: a type whose values a state file can name. Fields
// lists the fields of the structs the analyzed packages declare by name
// that hold one, directly or through pointers.
type ValueType struct {
	ID        string   `json:"id"`
	Constants []string `json:"constants"`
	Fields    []string `json:"fields"`
}

// Write is one place where the source gives a field of a ValueType a value:
// an assignment, or a field of a struct literal. Value is the constant
// written, when the source names it or writes a literal that exactly one
// constant of the type has; otherwise Unknown says what is written instead.
type Write struct {
	Field    string `json:"field"`
	Function string `json:"function"`
	At       string `json:"at"`
	Value    string `json:"value,omitempty"`
	Unknown  string `json:"unknown,omitempty"`
}

// A watched field is a field of a ValueType, by its id, with the type whose
// constants a literal written to it is matched against.
type watched struct {
	id     string
	values *types.Named
}

// A writer finds the writes to the fields of the ValueTypes.
type writer struct {
	p      *program
	fields map[*types.Var]watched
	consts map[*types.Named][]*types.Const
}

// valueTypes finds the types that have constants and the fields that hold
// them. Neither depends on what a state file says, so the facts stay the
// same whatever is checked against them.
func valueTypes(p *program, spell *speller) ([]ValueType, *writer) {
	analyzed := map[*types.Package]bool{}
	for _, pkg := range p.analyzed {
		analyzed[pkg.Types] = true
	}
	consts := map[*types.Named][]*types.Const{}
	for _, pkg := range p.analyzed {
		scope := pkg.Types.Scope()
		for _, name := range scope.Names() {
			c, ok := scope.Lookup(name).(*types.Const)
			if !ok {
				continue
			}
			if t, ok := types.Unalias(c.Type()).(*types.Named); ok && t.TypeParams().Len() == 0 && analyzed[t.Obj().Pkg()] {
				consts[t] = append(consts[t], c)
			}
		}
	}
	byType := map[*types.Named]*ValueType{}
	list := []ValueType{}
	for t, cs := range consts {
		vt := &ValueType{ID: spell.typ(t, nil), Fields: []string{}}
		for _, c := range cs {
			vt.Constants = append(vt.Constants, c.Pkg().Path()+"."+c.Name())
		}
		byType[t] = vt
	}
	// A field belongs to the type whose declaration writes the struct: with
	// type B A, B has the fields of A, and they are A's.
	fields := map[*types.Var]watched{}
	for _, pkg := range p.analyzed {
		for _, file := range pkg.Syntax {
			for _, decl := range file.Decls {
				gen, ok := decl.(*ast.GenDecl)
				if !ok || gen.Tok != token.TYPE {
					continue
				}
				for _, spec := range gen.Specs {
					ts := spec.(*ast.TypeSpec)
					tn, ok := pkg.TypesInfo.Defs[ts.Name].(*types.TypeName)
					if _, written := ts.Type.(*ast.StructType); !ok || !written || ts.Assign.IsValid() || ts.TypeParams != nil {
						continue
					}
					st := tn.Type().Underlying().(*types.Struct)
					for i := range st.NumFields() {
						f := st.Field(i)
						t := types.Unalias(f.Type())
						for ptr, ok := t.(*types.Pointer); ok; ptr, ok = t.(*types.Pointer) {
							t = types.Unalias(ptr.Elem())
						}
						named, _ := t.(*types.Named)
						if vt := byType[named]; vt != nil {
							fields[f] = watched{id: spell.typ(tn.Type(), nil) + "." + f.Name(), values: named}
							vt.Fields = append(vt.Fields, fields[f].id)
						}
					}
				}
			}
		}
	}
	for _, vt := range byType {
		slices.Sort(vt.Constants)
		slices.Sort(vt.Fields)
		list = append(list, *vt)
	}
	slices.SortFunc(list, func(a, b ValueType) int { return strings.Compare(a.ID, b.ID) })
	return list, &writer{p: p, fields: fields, consts: consts}
}

// assignments lists the writes that code of pkg makes to watched fields, in
// the order they are written; the record fills in Function. Like mentions,
// it does not read the function literals in own and the bodies of loops
// over iterator functions in it: they are functions of their own.
func (w *writer) assignments(pkg *packages.Package, code []ast.Node, own map[ast.Node]*ssa.Function) []Write {
	var found []Write
	// field records the write of value to f at pos, when f is watched.
	// Writing nil to a pointer field gives the state no value, and is no
	// write.
	field := func(f *types.Var, pos token.Pos, value ast.Expr) {
		if f == nil {
			return
		}
		watch, ok := w.fields[f.Origin()]
		if !ok || value != nil && pkg.TypesInfo.Types[ast.Unparen(value)].IsNil() {
			return
		}
		write := Write{Field: watch.id, At: w.p.at(pos)}
		write.Value, write.Unknown = w.value(pkg.TypesInfo, value, watch.values)
		found = append(found, write)
	}
	// assign records the write of value to lhs, when lhs is a watched
	// field: x.F, or *x.F through a pointer field. A nil value is one that
	// the statement does not say by itself: an operator such as +=, or a
	// result of a call that returns several.
	assign := func(lhs, value ast.Expr) {
		lhs = ast.Unparen(lhs)
		if star, ok := lhs.(*ast.StarExpr); ok {
			lhs = ast.Unparen(star.X)
		}
		if sel, ok := lhs.(*ast.SelectorExpr); ok {
			if s := pkg.TypesInfo.Selections[sel]; s != nil && s.Kind() == types.FieldVal {
				f, _ := s.Obj().(*types.Var)
				field(f, sel.Pos(), value)
			}
		}
	}
	var visit func(n ast.Node) bool
	visit = func(n ast.Node) bool {
		switch n := n.(type) {
		case *ast.FuncLit:
			return own[n] == nil
		case *ast.RangeStmt:
			if own[n] != nil {
				ast.Inspect(n.X, visit)
				return false
			}
		case *ast.AssignStmt:
			for i, lhs := range n.Lhs {
				var value ast.Expr
				if n.Tok == token.ASSIGN && len(n.Lhs) == len(n.Rhs) {
					value = n.Rhs[i]
				}
				assign(lhs, value)
			}
		case *ast.IncDecStmt:
			assign(n.X, nil)
		case *ast.CompositeLit:
			st, ok := types.Unalias(pkg.TypesInfo.TypeOf(n)).Underlying().(*types.Struct)
			if !ok {
				break
			}
			for i, elt := range n.Elts {
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					if key, ok := kv.Key.(*ast.Ident); ok {
						f, _ := pkg.TypesInfo.ObjectOf(key).(*types.Var)
						field(f, key.Pos(), kv.Value)
					}
				} else if i < st.NumFields() {
					field(st.Field(i), elt.Pos(), elt)
				}
			}
		}
		return true
	}
	for _, n := range code {
		ast.Inspect(n, visit)
	}
	return found
}

// value says which constant e is, or why that is not known. A constant is
// known when the source names it, also through a conversion, or writes a
// literal that exactly one constant of the field's type has.
func (w *writer) value(info *types.Info, e ast.Expr, of *types.Named) (string, string) {
	if e == nil {
		return "", "an operator or a call with several results"
	}
	e = ast.Unparen(e)
	tv := info.Types[e]
	if tv.Value == nil {
		switch e := e.(type) {
		case *ast.CallExpr:
			return "", "the result of a call"
		case *ast.SelectorExpr:
			if s := info.Selections[e]; s != nil && s.Kind() == types.FieldVal {
				return "", "the value of another field"
			}
			return "", "a variable"
		case *ast.Ident:
			return "", "a variable"
		case *ast.StarExpr:
			return w.value(info, e.X, of)
		case *ast.UnaryExpr:
			if e.Op == token.AND {
				_, of := w.value(info, e.X, of)
				return "", "a pointer to " + of
			}
		}
		return "", "an expression"
	}
	named := e
	for {
		call, ok := named.(*ast.CallExpr)
		if !ok || len(call.Args) != 1 || !info.Types[call.Fun].IsType() {
			break
		}
		named = ast.Unparen(call.Args[0])
	}
	var id *ast.Ident
	switch x := named.(type) {
	case *ast.Ident:
		id = x
	case *ast.SelectorExpr:
		id = x.Sel
	}
	if c, ok := info.Uses[id].(*types.Const); ok && id != nil && c.Pkg() != nil {
		return c.Pkg().Path() + "." + c.Name(), ""
	}
	var same []*types.Const
	for _, c := range w.consts[of] {
		if c.Val().Kind() == tv.Value.Kind() && constant.Compare(c.Val(), token.EQL, tv.Value) {
			same = append(same, c)
		}
	}
	if len(same) == 1 {
		return same[0].Pkg().Path() + "." + same[0].Name(), ""
	}
	return "", "a literal that no one constant of the type has"
}
