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
