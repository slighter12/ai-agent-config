// Package v1 declares a type that the packages next to it name again: one
// type under three names.
package v1

type Rule struct{}

func (Rule) Doc() string { return "" }

// Named has Doc from the Rule it embeds, and so has the struct it is made
// of, which has no name.
type Named struct {
	Names []string
	Rule
}

func Show() any { return Named{} }

func Keep[T any](v T) T { return v }

func Kept() Rule { return Keep(Rule{}) }

type Getter[T any] interface{ Get() T }

func Gets(g Getter[Rule]) Rule { return g.Get() }

func Takes(x interface{ Apply(Rule) }) { x.Apply(Rule{}) }

func Expr() func(Rule) string { return Rule.Doc }

func Bound(r Rule) func() string { return r.Doc }

// Same is another name for Rule in its own package: Twin is a method of
// Rule.
type Same = Rule

func (Same) Twin() {}

func Twins(r Rule, s Same) { r.Twin(); s.Twin() }

// Empty and any are two ways to write one type.
func Empty() { Keep[interface{}](nil) }

func Any() { Keep[any](nil) }

// A method without a name is a record under the name of its receiver.
func (Same) _() { Keep(0) }
