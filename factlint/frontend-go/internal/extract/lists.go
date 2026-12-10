package extract

import (
	"cmp"
	"go/ast"
	"go/types"
	"slices"
	"sort"
	"strings"

	"golang.org/x/tools/go/packages"
)

// declarations lists what a rule may name, used or not, and the names a
// rule may write that no use has: the declared functions, the methods that
// interfaces have from those they embed, and the methods named through an
// alias of their type.
//
// A rule may name a function that nothing uses yet, and must still be told
// when it names none. The declared functions are those the type checker
// knows by name: all that an analyzed package declares, and what every
// other loaded package exports. The compiler's export data also holds some
// of what a package does not export, which no source of another package
// can name: that is left out, so that a rule naming it is told so whatever
// the export data happens to hold.
func declarations(p *program, spell *speller) (declared []string, embedded []Embedded, aliases []Alias) {
	declared, embedded, aliases = []string{}, []Embedded{}, []Alias{}
	aliased := map[string]string{}
	declare := func(scope *types.Scope, all bool) {
		list := func(m *types.Func, name string) {
			if all || m.Exported() {
				declared = append(declared, name)
			}
		}
		for _, name := range scope.Names() {
			switch obj := scope.Lookup(name).(type) {
			case *types.Func:
				list(obj, spell.declared(obj))
			case *types.TypeName:
				// Another name for a type declares no method of its own. The
				// source can name the methods of the type through it, and no
				// use does: each is listed with the method as declared, for
				// the type and for its pointer. A method that is not exported
				// has a name only in its own package, which, when it is not
				// that of the alias, cannot know the alias: the package of
				// the alias imports it.
				if obj.IsAlias() {
					if alias, ok := obj.Type().(*types.Alias); ok && alias.TypeParams().Len() > 0 || !all && !obj.Exported() {
						continue
					}
					target := types.Unalias(obj.Type())
					receivers := map[string]types.Type{"": target}
					if _, pointer := target.(*types.Pointer); !pointer && !types.IsInterface(target) {
						receivers["*"] = types.NewPointer(target)
					}
					for star, recv := range receivers {
						mset := types.NewMethodSet(recv)
						for i := range mset.Len() {
							if m := mset.At(i).Obj().(*types.Func); m.Exported() || all && m.Pkg() == obj.Pkg() {
								aliased["("+star+spell.function(obj.Pkg().Path(), nil, nil, obj.Name())+")."+m.Name()] = spell.declared(m.Origin())
							}
						}
					}
					continue
				}
				named, ok := obj.Type().(*types.Named)
				if !ok {
					continue
				}
				for i := range named.NumMethods() {
					list(named.Method(i), spell.declared(named.Method(i)))
				}
				iface, ok := named.Underlying().(*types.Interface)
				if !ok {
					continue
				}
				for i := range iface.NumExplicitMethods() {
					list(iface.ExplicitMethod(i), spell.declared(iface.ExplicitMethod(i)))
				}
				// A method the interface has from one it embeds is named
				// where it is declared, by a use and so by a rule. An
				// embedded interface without a name declares it right there.
				for i := range iface.NumMethods() {
					m := iface.Method(i)
					if !all && !m.Exported() {
						continue
					}
					if through, as := spell.function("", named, nil, m.Name()), spell.declared(m.Origin()); through != as {
						embedded = append(embedded, Embedded{ID: through, StandsFor: as})
						if _, ok := types.Unalias(m.Signature().Recv().Type()).(*types.Named); !ok {
							list(m, as)
						}
					}
				}
			}
		}
	}
	for _, pkg := range p.analyzed {
		declare(pkg.Types.Scope(), true)
		// An interface without a name is in no scope: the source of the
		// package writes it where it uses it, as the type of a parameter or
		// as the constraint of a type parameter. Each of its methods can be
		// used through it, those it has from an interface it embeds too.
		// The interface that the declaration of a named type writes is that
		// type's, and its methods are named through the type.
		defined := map[ast.Expr]bool{}
		for _, file := range pkg.Syntax {
			ast.Inspect(file, func(n ast.Node) bool {
				if spec, ok := n.(*ast.TypeSpec); ok && !spec.Assign.IsValid() {
					defined[ast.Unparen(spec.Type)] = true
				}
				return true
			})
		}
		for expr, tv := range pkg.TypesInfo.Types {
			if _, ok := expr.(*ast.InterfaceType); !ok || !tv.IsType() || defined[expr] {
				continue
			}
			if iface, ok := tv.Type.(*types.Interface); ok {
				for i := range iface.NumMethods() {
					declared = append(declared, spell.function("", iface, nil, iface.Method(i).Name()))
				}
			}
		}
	}
	packages.Visit(p.roots, nil, func(pkg *packages.Package) {
		if pkg.Types != nil {
			declare(pkg.Types.Scope(), false)
		}
	})
	// No package declares the builtin interface error, which every package
	// can name.
	declare(types.Universe, true)
	sort.Strings(declared)
	declared = slices.Compact(declared)
	slices.SortFunc(embedded, func(a, b Embedded) int {
		return cmp.Or(strings.Compare(a.ID, b.ID), strings.Compare(a.StandsFor, b.StandsFor))
	})
	embedded = slices.Compact(embedded)
	for id, as := range aliased {
		aliases = append(aliases, Alias{ID: id, StandsFor: as})
	}
	slices.SortFunc(aliases, func(a, b Alias) int { return strings.Compare(a.ID, b.ID) })
	return declared, embedded, aliases
}
