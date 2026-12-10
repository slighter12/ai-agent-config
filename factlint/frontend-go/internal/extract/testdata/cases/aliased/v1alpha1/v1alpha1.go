// Package v1alpha1 names the Rule of v1 again. Its Named is made of the same
// struct as that of v1, written through the other name.
package v1alpha1

import v1 "cases/aliased/v1"

type Rule = v1.Rule

type Named struct {
	Names []string
	Rule
}

func Show() any { return Named{} }

func Kept() Rule { return v1.Keep(Rule{}) }

func Gets(g v1.Getter[Rule]) Rule { return g.Get() }

func Takes(x interface{ Apply(Rule) }) { x.Apply(Rule{}) }

func Expr() func(Rule) string { return Rule.Doc }

func Bound(r Rule) func() string { return r.Doc }

// Shapes writes Rule inside other types.
func Shapes() {
	v1.Keep[*Rule](nil)
	v1.Keep[[]Rule](nil)
	v1.Keep[[2]Rule]([2]Rule{})
	v1.Keep[chan Rule](nil)
	v1.Keep[map[Rule]Rule](nil)
	v1.Keep[func(Rule) Rule](nil)
}

func Lens[T interface {
	~[]Rule
	Len() int
}](x T) int {
	return x.Len()
}
