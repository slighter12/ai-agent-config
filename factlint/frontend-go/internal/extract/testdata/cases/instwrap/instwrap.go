// Package instwrap has generic functions that are called with the type
// parameters of their caller: the compiler makes a function that hands the
// type arguments on, which is no instance.
package instwrap

// Once makes one call through a function value.
func Once[T any](f func()) { f() }

// Caller has no instance, and calls Once only through that function.
func Caller[U any]() { Once[U](nil) }

// Both is called that way, and has an instance as well.
func Both[T any](f func()) { f() }

func CallerOfBoth[U any]() { Both[U](nil) }

func Instance() { Both[int](nil) }
