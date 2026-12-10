package generic

import (
	"fmt"
	"sync/atomic"

	"cases/mw"
)

func Capture[T any](x T) T { return x }

func EntryFunc() int { return Capture(1) }

type Box[T any] struct{ v T }

func (b *Box[T]) Put(v T) { b.v = v }

// Unused is never instantiated.
func (b *Box[T]) Unused() {}

func EntryMethod() { (&Box[int]{}).Put(1) }

type doer struct{}

func (doer) Do() { mw.CaptureBody(nil) }

func Each[T interface{ Do() }](t T) { t.Do() }

func EntryEach() { Each(doer{}) }

type loud struct{}

func (loud) String() string { mw.CaptureBody(nil); return "" }

func Show[T any](t T) string { return fmt.Sprint(t) }

func EntryShow() string { return Show(loud{}) }

type caller[T interface{ Do() }] struct{}

func (caller[T]) String() string { var t T; t.Do(); return "" }

type both[T any] struct {
	t T
	c caller[doer]
}

// Describe is never instantiated, and nothing but its body, inside a type
// that still has a type parameter, mentions caller[doer]. Only the instance
// of String for doer says what its call of Do reaches.
func (b *Box[T]) Describe(t T) string { return fmt.Sprint(both[T]{t: t}) }

// The generic body calls the method of a dependency's generic type through
// a compiler-made wrapper that prints like the method.
func Loaded[T any](p *atomic.Pointer[T]) *T { return p.Load() }

func Two[A, B any](a A, b B) {}

func apply(func(int) int, func(string) string, func(int, string)) {}

// The names are written once each without being called.
func Refs() {
	apply(Capture[int], Capture[string], Two[int, string])
	Capture[int](1)
	Two[int, string](1, "")
}

func MethodValue() func(int) { return (&Box[int]{}).Put }

type idle struct{}

func (idle) Do() {}

// Two types of one name make two instances of Each of one name.
func LocalDoer() {
	type local struct{ doer }
	Each(local{})
}

func LocalIdle() {
	type local struct{ idle }
	Each(local{})
}

func Hand[T any](t T) func(mw.Handler) mw.Handler { return mw.CaptureBody }

func EntryHand() func(mw.Handler) mw.Handler { return Hand(1) }

// The source names the method of the constraint; only the instance says
// which method the value is of.
func Bind[T interface{ Do() }](t T) func() { return t.Do }

func EntryBind() func() { return Bind(doer{}) }

type tag[T any] struct{}

// Capture and tag are analyzed, and nothing they do with their type argument
// calls its methods; no value of tag[loud] holds a loud.
func EntryKeep() (loud, any) { return Capture(loud{}), tag[loud]{} }

// The method of an instance of a dependency's generic type has no body
// here, and is a function the compiler makes all the same.
func LoadInt(p *atomic.Pointer[int]) *int { return p.Load() }
