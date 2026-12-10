// Package written writes uses where the compiler builds no code for them,
// builds a function of its own, or builds a wrapper.
package written

import (
	"reflect"

	"cases/mw"
	"cases/nobody"
)

func sink(...any) {}

// Literals writes the target between its braces three times: in a function
// literal that it calls, in a literal inside a literal, and in the body of
// a loop over an iterator function.
func Literals(seq func(func(int) bool)) {
	func() { mw.CaptureBody(nil) }()
	sink(func() { sink(func() { mw.CaptureBody(nil) }) })
	for range seq {
		mw.CaptureBody(nil)
	}
}

func AfterPanic() {
	panic("stop")
	mw.CaptureBody(nil)
}

func AfterReturn() {
	return
	mw.CaptureBody(nil)
}

func AfterLoop() {
	for {
	}
	mw.CaptureBody(nil)
}

func Discarded() { _ = mw.CaptureBody }

// The literal is never built into the code of DeadLiteral.
func DeadLiteral() {
	return
	sink(func() { mw.CaptureBody(nil) })
}

// A function nobody can call is still source of the package.
func _() { sink(func() { mw.CaptureBody(nil) }) }

// The value is taken where the name is written, and called elsewhere.
func Variable() {
	f := mw.CaptureBody
	f(nil)
}

func iterate(func(int) bool) {}

// The iterator is named, not called, where the loop is written.
func NamedIterator() {
	for range iterate {
	}
}

type T struct{}

func (T) Value() {}

func (*T) Pointer() {}

type Embeds struct{ T }

type EmbedsPointer struct{ *T }

// Each call names a method that T declares, whatever it is called through.
func Methods(p *T, e Embeds, ep EmbedsPointer) {
	p.Value()
	e.Value()
	ep.Pointer()
}

// The compiler makes a method of each type for the methods it has from T.
func Converted() []any { return []any{Embeds{}, EmbedsPointer{}, &T{}} }

type Getter[X any] interface{ Fetch() X }

type Lister[X any] interface{ List() []X }

// Two instances of one generic interface.
func Fetches(a Getter[int], b Getter[string]) {
	a.Fetch()
	sink(b.Fetch)
}

// The instance of the interface is known only in an instance of FetchesAny.
func FetchesAny[Y any](g Getter[Y]) { g.Fetch() }

func FetchesInt(g Getter[int]) { FetchesAny(g) }

type Runner interface{ RunWritten() }

type runner struct{}

func (runner) RunWritten() { mw.CaptureBody(nil) }

// The instance says which method the call through the constraint runs.
func Each[R Runner](r R) { r.RunWritten() }

func EachRunner() { Each(runner{}) }

// Unfollowed makes one call of each kind a search through what is written
// does not follow.
func Unfollowed(f func(int64), r Runner, v reflect.Value) {
	f(1)
	r.RunWritten()
	nobody.Capture(nil)
	v.Call(nil)
}

// Passed hands a function literal to another function.
func Passed() { sink(func() { mw.CaptureBody(nil) }) }

func index(func(mw.Handler) mw.Handler) int { return 0 }

// The loop assigns to a place that names the target, and the function
// defers a call of it.
func RangeKey(seq func(func(int) bool), s []int) {
	for s[index(mw.CaptureBody)] = range seq {
	}
	defer mw.CaptureBody(nil)
}

var never = false && mw.CaptureBody(nil) == nil

// The type parameter of FetchesSame has the name of the interface's own, and
// a type argument of FetchesNested only holds a type parameter.
func FetchesSame[X any](g Getter[X]) { g.Fetch() }

func FetchesNested[Y any](g Getter[[]Y]) { g.Fetch() }

func FetchesBoth(g Getter[int], n Getter[[]int]) {
	FetchesSame(g)
	FetchesNested(n)
}

type Closer interface{ CloseWritten() }

// CloseRunner has its methods from the interfaces it embeds, and GetLister
// from instances of generic ones; neither declares a method.
type CloseRunner interface {
	Closer
	Runner
}

type GetLister[Z any] interface {
	Getter[Z]
	Lister[Z]
}

// Each call names the method of the interface that declares it.
func Closes(c CloseRunner, g GetLister[int]) {
	c.CloseWritten()
	g.Fetch()
}

// The value is taken at package level, where no function is written: in
// the package initializer.
var _ = mw.CaptureBody

// Two types of one name make two instances of callEach of one name, which
// share a record: each makes the one reflective call that is written.
func callEach[E any](e E, v reflect.Value) { v.Call(nil) }

func ReflectsFirst(v reflect.Value) {
	type local struct{ a int8 }
	callEach(local{}, v)
}

func ReflectsSecond(v reflect.Value) {
	type local struct{ b int16 }
	callEach(local{}, v)
}
