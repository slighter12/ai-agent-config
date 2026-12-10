// Package found holds bodies that nothing in the analyzed packages calls or
// converts: only a dependency, which is handed their receiver's type, does.
package found

import (
	"fmt"

	"deplib/d"
	"depuser/mw"
)

type I interface{ Do() }

type impl struct{}

func (impl) Do() { mw.Capture() }

var Reg any

func Setup() { Reg = impl{} }

// Direct makes the interface call in an ordinary function.
func Direct() { Reg.(I).Do() }

// The String methods below make the same call. Each generic type has one
// instance, which reaches the dependency in one way.
type shown[T any] struct{}

func (shown[T]) String() string { Reg.(I).Do(); return "" }

// Handed: a generic function of the dependency gets the instance.
func Handed() string { return d.Show(shown[int]{}) }

type tagged[T any] struct{}

func (tagged[T]) String() string { Reg.(I).Do(); return "" }

// InBox: the instance is only a type argument of a converted type of the
// dependency.
func InBox() string { return fmt.Sprint(d.Tag[tagged[int]]{}) }

type boxed[T any] struct{}

func (boxed[T]) String() string { Reg.(I).Do(); return "" }

// ByMethod: a method of a generic type of the dependency gets the instance.
func ByMethod() string { var b d.Box[boxed[int]]; return b.String() }

var Hook func()

func capture() { mw.Capture() }

func SetHook() { Hook = capture }

type calls[T any] struct{}

func (calls[T]) String() string { Hook(); return "" }

// FuncValue: the body calls through a function value.
func FuncValue() string { return d.Show(calls[int]{}) }

type refs[T any] struct{}

func (refs[T]) String() string { Hook = capture; return "" }

// Reference: the body takes the value of a function.
func Reference() string { return d.Show(refs[int]{}) }

type converts[T any] struct{}

func (converts[T]) String() string { Reg = impl{}; return "" }

// Conversion: the body converts a value to an interface.
func Conversion() string { return d.Show(converts[int]{}) }

// The types below are handed to the dependency and converted nowhere else,
// and an ordinary function calls them through an interface.
type J interface {
	A()
	B()
}

type mixed[T any] struct{}

func (mixed[T]) A() { mw.Capture() }

func (*mixed[T]) B() {}

// Only the pointer has both methods, and its A is made by the compiler.
func HandMixed() string { return d.Show(&mixed[int]{}) }

func CallJ(j J) { j.A() }

type K interface {
	A()
	C()
}

type partA struct{}

func (partA) A() { mw.Capture() }

type partC struct{}

func (partC) C() {}

type joined[T any] struct {
	partA
	partC
}

// Neither embedded type has both methods; joined gets each from one.
func HandJoined() string { return d.Show(joined[int]{}) }

func CallK(k K) { k.A() }

type L interface{ Only() }

type plain[T any] struct{}

func (plain[T]) Only() { mw.Capture() }

func HandPlain() string { return d.Show(plain[int]{}) }

func CallL(l L) { l.Only() }

// An unexported method is the method of that name of its own package.
type quiet interface{ do() }

type hush struct{}

func (hush) do() { mw.Capture() }

func CallQuiet(q quiet) { q.do() }
