// Package t has what the packages next to it write types around: a generic
// function, whose instances are named after their type argument, and a type.
package t

func G[X any](x X) X { return x }

// Use takes the value of an instance, so that the compiler builds it.
func Use(...any) {}

type T struct{}

func (T) M() {}
