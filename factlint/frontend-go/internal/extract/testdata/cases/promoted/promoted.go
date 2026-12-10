package promoted

import (
	"cases/mw"
	"cases/promoted/inner"
)

type U struct{ *inner.T }

// U also gets inner's unexported m by embedding; the two are different
// methods with one printed name.
func (*U) m() { mw.CaptureBody(nil) }

func Entry() any {
	u := &U{&inner.T{}}
	u.m()
	return u
}
