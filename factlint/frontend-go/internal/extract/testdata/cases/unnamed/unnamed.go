// Package unnamed holds interfaces that have no name: an interface literal,
// one that a named interface embeds, and the constraint a type parameter
// list writes out.
package unnamed

// Lit has LM from the literal it embeds.
type Lit interface{ interface{ LM() } }

func CallLit(l Lit) { l.LM() }

// Other takes another interface, which declares a method LM of its own.
func Other(x interface {
	LM()
	Z()
}) {
	x.LM()
}

func Value(x interface{ LM() }) func() { return x.LM }

func Constrained[T interface{ CM() }](x T) { x.CM() }

// Open's interface is another type in each instance of Open.
func Open[T any](x interface{ Get() T }) T { return x.Get() }

func OpenInt(x interface{ Get() int }) int { return Open[int](x) }

// Never is used by nothing.
func Never(x interface{ Unused() }) {}

// Holder's field is an interface over its type parameter, and another
// interface in each instance of Holder.
type Holder[T any] struct{ F interface{ Peek() T } }

func Field(h Holder[int]) int { return h.F.Peek() }

// AliasGetter and AliasHolder are generic aliases whose right side writes
// an interface over the alias's own type parameter: on its own, and inside
// a struct.
type AliasGetter[T any] = interface{ Get() T }

type AliasHolder[T any] = struct{ f func() interface{ Peek() T } }

func AliasUse(g AliasGetter[int]) int { return g.Get() }

func AliasOpen[X any](g AliasGetter[X]) X { return g.Get() }

func AliasHeld(h AliasHolder[int]) int { return h.f().Peek() }

var _ = AliasOpen[int]

// Sorted's interface lists methods whose names sort apart by their bytes,
// not exported first as the type checker keeps them.
func Sorted(x interface {
	Ä()
	b()
	ä()
}) {
	x.b()
}

// A union term that another holds is left out, whichever comes first.
// The terms overlap only through the interfaces they are written in.
func Subsumed[T interface {
	interface{ ~int } | interface{ int }
	M()
}](x T) {
	x.M()
}

func SubsumedFirst[T interface {
	interface{ int } | interface{ ~int }
	M()
}](x T) {
	x.M()
}

type MyInt int

func SubsumedNamed[T interface {
	interface{ MyInt } | interface{ ~int }
	M()
}](x T) {
	x.M()
}

// EmbedsPointer's interface takes a struct that embeds a pointer.
type Inner struct{}

func EmbedsPointer(x interface{ Take(struct{ *Inner }) }) { x.Take(struct{ *Inner }{}) }
