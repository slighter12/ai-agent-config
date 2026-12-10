package initfunc

import "cases/mw"

var handler mw.Handler

func init() { handler = mw.CaptureBody(nil) }

func Entry() mw.Handler { return handler }
