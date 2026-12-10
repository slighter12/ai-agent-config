package nobody

import (
	"fmt"
	_ "unsafe"

	"cases/mw"
)

//go:linkname capture cases/mw.CaptureBody
func capture(next mw.Handler) mw.Handler

func Entry() mw.Handler { return capture(nil) }

// Capture has no body either; another package calls it.
func Capture(next mw.Handler) mw.Handler

type opaque struct{}

func (opaque) String() string

// fmt calls String, whose body the facts do not have.
func EntryMethod() string { return fmt.Sprint(opaque{}) }

func hand(a, b func(mw.Handler) mw.Handler) {}

func EntryRefs() { hand(capture, capture) }

type mute struct{}

func (mute) Do()

type still struct{}

func (still) Do()

func Print[T any](x T) string { return fmt.Sprint(x) }

// Two types of one name make two instances of Print of one name. Each hands
// fmt a method without a body, and not the same one.
func LocalMute() string {
	type local struct{ mute }
	return Print(local{})
}

func LocalStill() string {
	type local struct{ still }
	return Print(local{})
}

// Idle has no body, and nothing uses it.
func Idle()

// Stringer takes a method value through a type parameter and converts t
// implicitly. In its instance over opaque, the reference and the conversion
// both name (opaque).String, which has no body, at no position.
func Stringer[T interface{ String() string }](t T) {
	f := t.String
	_ = f
	var x any = t
	_ = x
}

func EntryStringer() { Stringer(opaque{}) }
