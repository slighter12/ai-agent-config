// Package two writes the types of package one another way; see there.
package two

import "cases/spelled/t"

// T is another name for t.T, and the same name: a struct that embeds it has
// a field T, as one that embeds t.T has.
type T = t.T

func Same() {
	t.Use(t.G[func(x2 int, more ...string) (int, error)])
	t.Use(t.G[[]uint8])
	t.Use(t.G[map[int32]chan<- int])
	t.Use(t.G[struct {
		T
		N [2]*int `k:"v"`
	}])
	t.Use(t.G[interface {
		A()
		B()
	}])
	t.Use(t.G[interface {
		X()
		Read(p []byte) (n int, err error)
	}])
	t.Use(t.G[func(any) <-chan chan int])
	t.Use(t.G[chan (<-chan int)])
	t.Use(t.G[func(func(b int)) (x, y int)])
}

func Differ() {
	t.Use(t.G[struct {
		N int `k:"two"`
	}])
	t.Use(t.G[struct{ t.T }])
	t.Use(t.G[struct{ n int }])
	t.Use(t.G[func([]int)])
	t.Use(t.G[<-chan int])
	t.Use(t.G[interface{ m() }])
	t.Use(t.G[struct{ uint8 }])
}

func Terms[T interface {
	M()
	string | interface{ int } | ~int
}](x T) {
	x.M()
}

func Narrowed[T interface {
	M()
	int
}](x T) {
	x.M()
}

func Strict[T interface {
	int8
	M()
}](x T) {
	x.M()
}

func Compared[T interface {
	M()
	comparable
}](x T) {
	x.M()
}

func Nobody[T interface {
	M()
	~string
	int
}](x T) {
	x.M()
}

func Nested[T interface {
	~int
	M()
}](x T) {
	x.M()
}

func Through(x interface {
	X()
	Read(p []byte) (n int, err error)
}) {
	x.Read(nil)
}

func Open[T any](x interface{ Get() T }) T { return x.Get() }

func OpenInt(x interface{ Get() int }) int { return Open[int](x) }

func Shared[T interface {
	M()
	int
}](x T) {
	x.M()
}

func Narrower[T interface {
	M()
	int
}](x T) {
	x.M()
}

func Twice[T interface {
	M()
	bool | ~int
}](x T) {
	x.M()
}

func Anything[T interface{ M() }](x T) { x.M() }

func Careful[T interface {
	M()
	int
}](x T) {
	x.M()
}
