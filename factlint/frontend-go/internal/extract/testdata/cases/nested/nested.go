// Package nested hands values to dependencies that find, by reflection, the
// methods of types nested inside the type that is converted to an interface.
package nested

import (
	"encoding/json"
	"fmt"
	"io"
	"text/template"
	"time"

	"cases/mw"
)

type Q struct{}

func (Q) String() string { mw.CaptureBody(nil); return "" }

type J struct{}

func (J) MarshalJSON() ([]byte, error) { mw.CaptureBody(nil); return nil, nil }

type D int

func (d *D) UnmarshalJSON([]byte) error { mw.CaptureBody(nil); return nil }

type H struct{}

func (H) Set() string { mw.CaptureBody(nil); return "" }

type Outer struct{ In Q }

type Embeds struct{ Q }

type Cfg struct{ T D }

type Data struct{ Hdr H }

type Maker struct{}

func (Maker) Make() Q { return Q{} }

func Slice() string { return fmt.Sprint([]Q{{}}) }

func MapElem() string { return fmt.Sprint(map[string]Q{"k": {}}) }

func MapKey() string { return fmt.Sprint(map[Q]string{{}: "v"}) }

func Array() string { return fmt.Sprint([1]Q{}) }

func PointerToSlice() string { return fmt.Sprint(&[]Q{{}}) }

func Chan() string { return fmt.Sprint(make(chan Q)) }

func Field() string { return fmt.Sprint(Outer{In: Q{}}) }

func Embedded() string { return fmt.Sprint(Embeds{}) }

func Anonymous() string { return fmt.Sprint(struct{ X Q }{}) }

func MarshalSlice() ([]byte, error) { return json.Marshal([]J{{}}) }

func MarshalAnonymous() ([]byte, error) { return json.Marshal(struct{ X J }{}) }

func Unmarshal(data []byte) error {
	var cfg Cfg
	return json.Unmarshal(data, &cfg)
}

func Template() error {
	return template.Must(template.New("t").Parse(`{{.Hdr.Set}}`)).Execute(io.Discard, Data{})
}

func MethodResult() error {
	return template.Must(template.New("t").Parse(`{{.Make}}`)).Execute(io.Discard, Maker{})
}

type Taker struct{}

func (Taker) Take(Q) {}

// Reflection calls a function it finds and has the result, and makes a value
// of a parameter's type from nothing.
func FuncResult() string { return fmt.Sprint(struct{ F func() Q }{}) }

func FuncParam() string { return fmt.Sprint(struct{ F func(Q) }{}) }

func MethodParam() string { return fmt.Sprint(Taker{}) }

type Many = []Q

func Alias() string { return fmt.Sprint(Many{}) }

type wrapsInterface struct{ fmt.Stringer }

// The method fmt finds is a compiler-made wrapper that calls whatever the
// embedded interface holds; nothing here converts that value.
func EmbeddedInterface(s fmt.Stringer) string { return fmt.Sprint(wrapsInterface{s}) }

// time.Duration has methods, and *time.Duration compiler-made wrappers for
// them, but all of them stay inside a dependency.
func Dependency() string { return fmt.Sprint(time.Second) }

// Nothing nested in these types has a method.
func None() string { return fmt.Sprint([]int{1}, map[string][]byte{}, struct{ X *int }{}) }
