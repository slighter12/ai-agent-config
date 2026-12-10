// Package prodonly is imported only from a file constrained to the prod tag.
package prodonly

import "cases/mw"

func Hook() { mw.CaptureBody(nil) }
