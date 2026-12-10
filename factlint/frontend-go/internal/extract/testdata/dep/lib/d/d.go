// Package d is a dependency of the depuser module: its bodies are not
// analyzed, so what they do with a type argument is not seen.
package d

import "fmt"

// Show converts its type parameter to an interface.
func Show[T any](v T) string { return fmt.Sprint(v) }

type Box[T any] struct{ V T }

func (b Box[T]) String() string { return fmt.Sprint(b.V) }

// Each calls a method through the constraint of its type parameter.
func Each[T interface{ Do() }](xs []T) {
	for _, x := range xs {
		x.Do()
	}
}

// Tag holds no value of its type parameter.
type Tag[T any] struct{}

func (Tag[T]) String() string { var v T; return fmt.Sprint(v) }

func Plain(n int) int { return n }

func Pair[A, B any](a A, b B) string { return fmt.Sprint(a, b) }

// Pair2 holds no value of either type parameter.
type Pair2[A, B any] struct{}

func (Pair2[A, B]) String() string { var a A; var b B; return fmt.Sprint(a, b) }
