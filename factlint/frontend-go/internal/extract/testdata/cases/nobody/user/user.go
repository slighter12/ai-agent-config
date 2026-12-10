package user

import (
	"cases/mw"
	"cases/nobody"
)

func Entry() mw.Handler { return nobody.Capture(nil) }
