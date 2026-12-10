// Package one writes types one way. Package two writes the same types
// another way in Same and in the functions of the same names, and in
// Differ types that only look like those of this package.
package one

import (
	"io"

	"cases/spelled/t"
)

func Same() {
	t.Use(t.G[func(x1 int, rest ...string) (n int, err error)])
	t.Use(t.G[[]byte])
	t.Use(t.G[map[rune]chan<- int])
	t.Use(t.G[struct {
		t.T
		N [2]*int `k:"v"`
	}])
	t.Use(t.G[interface {
		B()
		A()
	}])
	t.Use(t.G[interface {
		io.Reader
		X()
	}])
	t.Use(t.G[func(interface{}) <-chan chan int])
	t.Use(t.G[chan (<-chan int)])
	t.Use(t.G[func(func(a int)) (int, int)])
}

// A is another name for t.T: a struct that embeds A has a field A.
type A = t.T

func Differ() {
	t.Use(t.G[struct {
		N int `k:"one"`
	}])
	t.Use(t.G[struct{ A }])
	t.Use(t.G[struct{ n int }])
	t.Use(t.G[func(...int)])
	t.Use(t.G[chan int])
	t.Use(t.G[interface{ m() }])
	t.Use(t.G[struct{ byte }])
}

// The constraints are the same types as those of two, written another way.
func Terms[T interface {
	~int | string
	M()
}](x T) {
	x.M()
}

func Narrowed[T interface {
	int | string
	~int
	M()
}](x T) {
	x.M()
}

func Strict[T interface {
	comparable
	[]int | int8
	M()
}](x T) {
	x.M()
}

func Compared[T interface {
	comparable
	M()
}](x T) {
	x.M()
}

func Nobody[T interface {
	int
	string
	M()
}](x T) {
	x.M()
}

func Nested[T interface {
	interface{ ~int | ~string }
	interface{ ~int | uint }
	M()
}](x T) {
	x.M()
}

// Through calls a method that its interface has from the one it embeds:
// the interface of two.Through writes the method out.
func Through(x interface {
	io.Reader
	X()
}) {
	x.Read(nil)
}

// The interface of Open is one over the type parameter of Open, and no type
// that two.Open knows.
func Open[T any](x interface{ Get() T }) T { return x.Get() }

func OpenInt(x interface{ Get() int }) int { return Open[int](x) }

type Pair[K, V any] struct{ k K }

// The receiver writes the type parameters by names of its own.
func (p Pair[A, B]) First(x interface{ Get() A }) A { return x.Get() }

func Shared[T interface {
	int | string
	int | bool
	M()
}](x T) {
	x.M()
}

func Narrower[T interface {
	~int
	int
	M()
}](x T) {
	x.M()
}

func Twice[T interface {
	interface{ ~int } | int | bool
	M()
}](x T) {
	x.M()
}

func Anything[T interface {
	int | any
	M()
}](x T) {
	x.M()
}

// A struct that holds an interface is not comparable as comparable asks.
func Careful[T interface {
	comparable
	struct{ X any } | int
	M()
}](x T) {
	x.M()
}

// Bounded calls, through its type parameter, a method that the constraint
// has from the interface it embeds.
func Bounded[T interface {
	io.Reader
	X()
}](x T) {
	x.Read(nil)
}

// Local declares a generic type inside a function, and in it an interface
// over the type parameter of that type.
func Local() {
	type L[T any] struct{ f interface{ Get() T } }
	_ = L[int]{}
}
