// Package byalias declares methods on a type through another name of it.
package byalias

import (
	"cases/mw"
	"cases/promoted/inner"
)

type U struct{ *inner.T }

// UA is another name for U: the m below is a method that U declares, next
// to the m that U has from inner.T.
type UA = U

func (*UA) m() { mw.CaptureBody(nil) }

// U also has an n from inner.T, with parameters.
func (*UA) n() {}

func Entry() any {
	u := &U{&inner.T{}}
	u.m()
	return u
}

type T struct{}

type A = T

// PT is another name for the pointer to T.
type PT = *T

func (A) M() {}

func (PT) P() {}

// The value of the method, through each name of the type.
func Bound(x T, y A) (func(), func()) { return x.M, y.M }

func Thunk() (func(T), func(A)) { return T.M, A.M }

type Box[E any] struct{}

func (Box[E]) Get() {}

// GA is another name for every instance of Box, and for none of them.
type GA[E any] = Box[E]

func Got(x GA[int]) { x.Get() }
