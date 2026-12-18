package ui

import (
	"image/color"

	"gioui.org/unit"
	"gioui.org/widget"

	"GoTerm/internal/store"
)

type colorNRGBA = color.NRGBA
type iconT = *widget.Icon

// hk is a secondary animation key.
type hk struct{ p any }

func storeSecret(s string) store.Secret { return store.Secret(s) }
func unitDp(v int) unit.Dp             { return unit.Dp(v) }
