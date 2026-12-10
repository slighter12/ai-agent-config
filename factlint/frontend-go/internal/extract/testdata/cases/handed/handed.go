package handed

import (
	"fmt"

	"cases/mw"
)

type quiet struct{}

func (quiet) String() string { mw.CaptureBody(nil); return "" }

// fmt calls String; no function value is handed over.
func Entry() string { return fmt.Sprint(quiet{}) }

// The conversion is spelled out.
func Explicit() fmt.Stringer { return fmt.Stringer(quiet{}) }
