package initvar

import "cases/mw"

// The call runs in the package initializer, not in Entry.
var wrapped = mw.CaptureBody(nil)

func Entry() mw.Handler { return wrapped }
