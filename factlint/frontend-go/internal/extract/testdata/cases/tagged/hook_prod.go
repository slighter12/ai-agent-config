//go:build prod

package tagged

import "cases/prodonly"

func hook() { prodonly.Hook() }
