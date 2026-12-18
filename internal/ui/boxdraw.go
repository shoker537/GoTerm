package ui

import (
	"image"
	"image/color"
	"math"

	"gioui.org/op"
)

// arms: up, right, down, left. 1 light, 2 heavy, 3 double.
var boxArms = map[rune][4]uint8{
	'─': {0, 1, 0, 1}, '│': {1, 0, 1, 0}, '┌': {0, 1, 1, 0}, '┐': {0, 0, 1, 1}, '└': {1, 1, 0, 0}, '┘': {1, 0, 0, 1},
	'├': {1, 1, 1, 0}, '┤': {1, 0, 1, 1}, '┬': {0, 1, 1, 1}, '┴': {1, 1, 0, 1}, '┼': {1, 1, 1, 1},
	'━': {0, 2, 0, 2}, '┃': {2, 0, 2, 0}, '┏': {0, 2, 2, 0}, '┓': {0, 0, 2, 2}, '┗': {2, 2, 0, 0}, '┛': {2, 0, 0, 2},
	'┣': {2, 2, 2, 0}, '┫': {2, 0, 2, 2}, '┳': {0, 2, 2, 2}, '┻': {2, 2, 0, 2}, '╋': {2, 2, 2, 2},
	'═': {0, 3, 0, 3}, '║': {3, 0, 3, 0}, '╔': {0, 3, 3, 0}, '╗': {0, 0, 3, 3}, '╚': {3, 3, 0, 0}, '╝': {3, 0, 0, 3},
	'╠': {3, 3, 3, 0}, '╣': {3, 0, 3, 3}, '╦': {0, 3, 3, 3}, '╩': {3, 3, 0, 3}, '╬': {3, 3, 3, 3},
	'╭': {0, 1, 1, 0}, '╮': {0, 0, 1, 1}, '╯': {1, 0, 0, 1}, '╰': {1, 1, 0, 0},
	'╴': {0, 0, 0, 1}, '╵': {1, 0, 0, 0}, '╶': {0, 1, 0, 0}, '╷': {0, 0, 1, 0},
	'╒': {0, 3, 1, 0}, '╕': {0, 0, 1, 3}, '╘': {1, 3, 0, 0}, '╛': {1, 0, 0, 3},
	'╓': {0, 1, 3, 0}, '╖': {0, 0, 3, 1}, '╙': {3, 1, 0, 0}, '╜': {3, 0, 0, 1},
	'╞': {1, 3, 1, 0}, '╡': {1, 0, 1, 3}, '╤': {0, 3, 1, 3}, '╧': {1, 3, 0, 3}, '╪': {1, 3, 1, 3},
}

func isBoxChar(r rune) bool {
	if _, ok := boxArms[r]; ok {
		return true
	}
	return r >= 0x2580 && r <= 0x2593
}

// drawBoxChar draws box drawing / block elements geometrically. Returns false if unsupported.
func drawBoxChar(ops *op.Ops, r rune, x, y, w, h float32, c color.NRGBA) bool {
	rect := func(x0, y0, x1, y1 float32, col color.NRGBA) {
		fillRect(ops, image.Rect(int(math.Round(float64(x0))), int(math.Round(float64(y0))), int(math.Round(float64(x1))), int(math.Round(float64(y1)))), col)
	}
	if r >= 0x2580 && r <= 0x2593 {
		switch {
		case r == 0x2580:
			rect(x, y, x+w, y+h/2, c)
		case r >= 0x2581 && r <= 0x2588:
			f := float32(r-0x2580) / 8
			rect(x, y+h*(1-f), x+w, y+h, c)
		case r >= 0x2589 && r <= 0x258F:
			f := float32(0x2590-r) / 8
			rect(x, y, x+w*f, y+h, c)
		case r == 0x2590:
			rect(x+w/2, y, x+w, y+h, c)
		case r >= 0x2591 && r <= 0x2593:
			rect(x, y, x+w, y+h, alpha(c, float32(r-0x2590)*0.25))
		}
		return true
	}
	arms, ok := boxArms[r]
	if !ok {
		return false
	}
	t := float32(math.Max(1, math.Round(float64(h)/18)))
	cx := float32(math.Floor(float64(x + w/2 - t/2)))
	cy := float32(math.Floor(float64(y + h/2 - t/2)))
	for i, a := range arms {
		if a == 0 {
			continue
		}
		th := t
		if a == 2 {
			th = t * 2
		}
		offs := []float32{0}
		if a == 3 {
			offs = []float32{-t, t}
		}
		for _, o := range offs {
			switch i {
			case 0: // up
				rect(cx+o-(th-t)/2, y, cx+o+th-(th-t)/2, cy+th, c)
			case 2: // down
				rect(cx+o-(th-t)/2, cy, cx+o+th-(th-t)/2, y+h, c)
			case 1: // right
				rect(cx, cy+o-(th-t)/2, x+w, cy+o+th-(th-t)/2, c)
			case 3: // left
				rect(x, cy+o-(th-t)/2, cx+th, cy+o+th-(th-t)/2, c)
			}
		}
	}
	return true
}
