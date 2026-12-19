package ui

import (
	"image"
	"image/color"
	"math/rand"
	"sync"

	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
)

const grainSize = 256

// Reuse a stationary texture so that repainting never causes shimmer.
var acrylicGrain = sync.OnceValue(func() paint.ImageOp {
	img := image.NewNRGBA(image.Rect(0, 0, grainSize, grainSize))
	rng := rand.New(rand.NewSource(42))
	for y := 0; y < grainSize; y++ {
		for x := 0; x < grainSize; x++ {
			v := uint8(rng.Intn(2) * 255)
			img.SetNRGBA(x, y, color.NRGBA{R: v, G: v, B: v, A: uint8(rng.Intn(9))})
		}
	}
	return paint.NewImageOp(img)
})

func paintAcrylicGrain(ops *op.Ops, size image.Point) {
	tile := acrylicGrain()
	defer clip.Rect{Max: size}.Push(ops).Pop()
	for y := 0; y < size.Y; y += grainSize {
		for x := 0; x < size.X; x += grainSize {
			offset := op.Offset(image.Pt(x, y)).Push(ops)
			bounds := clip.Rect(image.Rect(0, 0, grainSize, grainSize)).Push(ops)
			tile.Add(ops)
			paint.PaintOp{}.Add(ops)
			bounds.Pop()
			offset.Pop()
		}
	}
}
