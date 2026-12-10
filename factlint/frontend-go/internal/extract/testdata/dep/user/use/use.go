package use

import (
	"fmt"

	"deplib/d"
	"depuser/mw"
)

type Q struct{}

func (Q) String() string { mw.Capture(); return "" }

func (Q) Do() { mw.Capture() }

// The generic function of the dependency converts Q to an interface.
func Show() string { return d.Show(Q{}) }

// The method of the dependency's generic type does.
func Box() string { var b d.Box[Q]; return b.String() }

// The dependency calls Do through the constraint of its type parameter.
func Each() { d.Each([]Q{{}}) }

// The instance is only referenced here; whoever gets the value calls it.
func Ref() func(Q) string { return d.Show[Q] }

func BoxRef() func() string { var b d.Box[Q]; return b.String }

// Nothing in Tag[Q] is a Q, but its String method makes one.
func Tag() string { return fmt.Sprint(d.Tag[Q]{}) }

type P struct{}

func (*P) String() string { mw.Capture(); return "" }

// A type argument is searched like a converted value: through the slice and
// the pointer.
func Nested() string { return d.Show([]*P{}) }

func None() string { return d.Show(d.Plain(1)) + d.Box[int]{}.String() }

// The type argument is known only in the instance of Through.
func Through[T any](v T) string { return d.Show(v) }

func ThroughQ() string { return Through(Q{}) }

// Every type argument is handed over, not only the first.
func Second() string { return d.Pair(1, Q{}) }

type wrap[T interface{ Do() }] struct{}

func (wrap[T]) String() string { var v T; v.Do(); return "" }

// Nothing but the dependency calls the String of wrap[Q], and only that
// instance says which Do it calls.
func Instance() string { return d.Show(wrap[Q]{}) }

// Every type argument of the dependency's type is searched, not only the
// first.
func SecondOfType() string { return fmt.Sprint(d.Pair2[int, Q]{}) }

// A pointer handed over as a type argument has the methods of the pointer.
func PointerInTag() string { return fmt.Sprint(d.Tag[*P]{}) }
