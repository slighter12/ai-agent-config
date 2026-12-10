package wrapped

type S[T any] struct{ v T }

func (s *S[T]) next() T { return s.v }

// Inside a generic body the call goes through a compiler-made wrapper for
// S[T] with stream's T, which prints exactly like the method it wraps.
func stream[T any](v T) T {
	s := &S[T]{v: v}
	return s.next()
}

func Entry() int { return stream(1) }

type Set[T comparable] map[T]struct{}

func (s Set[T]) Len() int { return len(s) }

func (s Set[T]) Bigger(o Set[T]) bool { return s.Len() > o.Len() }

type lener interface{ Len() int }

// Two generic bodies, each with its own T, make two wrappers of one name.
func Wrap[T comparable](s Set[T]) int { return s.Len() }

func WrapAgain[T comparable](s Set[T]) lener { return s }

func EntrySet() int {
	a := Set[int]{1: {}}
	if a.Bigger(a) {
		return Wrap(a)
	}
	return WrapAgain(a).Len()
}
