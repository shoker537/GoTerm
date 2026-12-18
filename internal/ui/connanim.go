package ui

import (
	"image"
	"math"

	"gioui.org/f32"
	"gioui.org/font"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"

	"GoTerm/internal/sess"
)

var stageNames = []string{"Соединение с сервером", "Обмен ключами", "Аутентификация", "Запуск оболочки"}

func (a *App) layoutConnAnim(gtx layout.Context, t *Tab, area image.Point) {
	for t.retryClk.Clicked(gtx) {
		a.connect(t)
	}
	for t.dismissClk.Clicked(gtx) {
		defer a.closeTab(t)
	}
	now := float32(gtx.Now.Sub(t.started).Seconds())
	gtx.Execute(op.InvalidateCmd{})

	// fade-out after success
	fade := float32(1)
	scale := float32(1)
	if t.state == tabOnline {
		p := clamp01(float32(gtx.Now.Sub(t.onlineAt).Seconds()) / 0.6)
		fade = 1 - easeOut(p)
		scale = 1 + 0.08*easeOut(p)
	}
	failed := t.state == tabError
	shakeV := a.hov(&t.err).to(gtx, b2f(failed), 5)
	shake := float32(0)
	if failed {
		shake = float32(math.Sin(float64(now)*45)) * (1 - shakeV) * float32(gtx.Dp(10))
	}
	prog := a.hov(&t.stage).to(gtx, float32(t.stage)/float32(sess.StageReady), 6)

	fillRect(gtx.Ops, image.Rectangle{Max: area}, alpha(colTermBg, 0.92*fade))
	w, h := gtx.Dp(440), gtx.Dp(360)
	if failed {
		h = gtx.Dp(400)
	}
	origin := image.Pt((area.X-w)/2+int(shake), (area.Y-h)/2)
	st := op.Offset(origin).Push(gtx.Ops)
	defer st.Pop()
	sc := op.Affine(f32.Affine2D{}.Scale(f32.Pt(float32(w)/2, float32(h)/2), f32.Pt(scale, scale))).Push(gtx.Ops)
	defer sc.Pop()
	r := image.Rect(0, 0, w, h)
	shadow(gtx, r, gtx.Dp(16), fade)
	fillRR(gtx.Ops, r, gtx.Dp(16), alpha(rgb(0x18181B), fade))
	strokeRR(gtx.Ops, r, gtx.Dp(16), float32(gtx.Dp(1)), alpha(colBorder, fade))

	// scene
	lx, rx := float32(w)*0.2, float32(w)*0.8
	ly := float32(gtx.Dp(92))
	nodeR := float32(gtx.Dp(30))
	accent := mix(colBlue, colGreen, clamp01((prog-0.75)*4))
	if failed {
		accent = colRed
	}
	// track
	seg := float32(gtx.Dp(6))
	for x := lx + nodeR + 4; x < rx-nodeR-4; x += seg * 2 {
		x2 := min(x+seg, rx-nodeR-4)
		c := alpha(colBorder, fade)
		if (x-lx-nodeR)/(rx-lx-2*nodeR) <= prog {
			c = alpha(accent, fade)
		}
		fillRR(gtx.Ops, image.Rect(int(x), int(ly)-gtx.Dp(1), int(x2), int(ly)+gtx.Dp(2)), gtx.Dp(1), c)
	}
	// packets
	if !failed && t.state == tabConnecting {
		span := rx - lx - 2*nodeR
		for i := 0; i < 4; i++ {
			ph := float32(math.Mod(float64(now*0.8+float32(i)*0.25), 1))
			x := lx + nodeR + span*ph
			y := ly - float32(math.Sin(float64(ph)*math.Pi))*float32(gtx.Dp(14))
			if i%2 == 1 && t.stage >= sess.StageHandshake {
				x = rx - nodeR - span*ph
				y = ly + float32(math.Sin(float64(ph)*math.Pi))*float32(gtx.Dp(14))
			}
			glow := float32(gtx.Dp(7))
			fillCircle(gtx.Ops, x, y, glow, alpha(accent, 0.18*fade))
			fillCircle(gtx.Ops, x, y, float32(gtx.Dp(3)), alpha(mix(accent, colText, 0.4), fade))
		}
	}
	// pulse rings around server
	if !failed {
		for i := 0; i < 3; i++ {
			ph := float32(math.Mod(float64(now*0.7+float32(i)/3), 1))
			rr := nodeR + ph*float32(gtx.Dp(26))
			ring(gtx, rx, ly, rr, float32(gtx.Dp(1)), alpha(accent, (1-ph)*0.5*fade))
		}
	}
	// nodes
	node := func(cx float32, ic interface{}, c, border colorT) {
		fillCircle(gtx.Ops, cx, ly, nodeR, alpha(rgb(0x101012), fade))
		ring(gtx, cx, ly, nodeR, float32(gtx.Dp(1.5)), alpha(border, fade))
	}
	node(lx, nil, colText, colBorder)
	node(rx, nil, colText, mix(colBorder, accent, prog))
	drawIconAt(gtx, icComputer, lx, ly, 26, alpha(colText, fade))
	if failed {
		drawIconAt(gtx, icClose, rx, ly, 28, alpha(colRed, fade))
	} else if t.stage >= sess.StageReady || t.state == tabOnline {
		drawIconAt(gtx, icCheck, rx, ly, 28, alpha(colGreen, fade))
	} else {
		drawIconAt(gtx, icServer, rx, ly, 26, alpha(colText, fade))
	}
	// the crab scuttles along the progress
	if !failed {
		px := float32(gtx.Dp(2.2))
		span := rx - lx - 2*nodeR - 13*px
		cx := lx + nodeR + span*clamp01(prog+0.04*float32(math.Sin(float64(now)*5)))
		bob := float32(math.Abs(math.Sin(float64(now)*10))) * px
		frame := int(now*8) % 2
		drawCrab(gtx.Ops, cx, ly-9*px-float32(gtx.Dp(6))-bob, px, frame, alpha(colOrange, fade))
	} else {
		px := float32(gtx.Dp(2.2))
		drawCrab(gtx.Ops, (lx+rx)/2-6.5*px, ly+float32(gtx.Dp(2)), px, 0, alpha(colOrange, fade*0.8))
	}

	// texts
	txt := op.Offset(image.Pt(gtx.Dp(32), gtx.Dp(150))).Push(gtx.Ops)
	gtx.Constraints = layout.Exact(image.Pt(w-gtx.Dp(64), h-gtx.Dp(170)))
	title := "Подключаемся к " + t.Title
	if failed {
		title = "Не удалось подключиться"
	} else if t.state == tabOnline {
		title = "Готово!"
	}
	addr := ""
	if t.Host != nil {
		addr = t.Host.Address()
	}
	layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(label(a.th, 18, title, alpha(colText, fade), font.SemiBold).Layout),
		layout.Rigid(layout.Spacer{Height: 4}.Layout),
		layout.Rigid(label(a.th, 13, addr, alpha(colMuted, fade), font.Normal).Layout),
		layout.Rigid(layout.Spacer{Height: 16}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if failed {
				l := label(a.th, 13, t.err, rgb(0xF5A3A3), font.Normal)
				l.MaxLines = 4
				return l.Layout(gtx)
			}
			var rows []layout.FlexChild
			for i, name := range stageNames {
				i, name := i, name
				rows = append(rows, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
					return a.stageRow(gtx, i, name, int(t.stage), now, fade)
				}))
			}
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
		}),
		layout.Rigid(layout.Spacer{Height: 18}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			if !failed {
				return layout.Dimensions{}
			}
			return layout.Flex{}.Layout(gtx,
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.button(gtx, &t.retryClk, icRefresh, "Повторить", 1) }),
				layout.Rigid(layout.Spacer{Width: 10}.Layout),
				layout.Rigid(func(gtx layout.Context) layout.Dimensions { return a.button(gtx, &t.dismissClk, nil, "Закрыть", 0) }),
			)
		}),
	)
	txt.Pop()
}

func (a *App) stageRow(gtx layout.Context, i int, name string, cur int, now, fade float32) layout.Dimensions {
	return layout.Inset{Bottom: 8}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return hrow(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				s := gtx.Dp(18)
				c := float32(s) / 2
				switch {
				case i < cur:
					fillCircle(gtx.Ops, c, c, c, alpha(colGreen, 0.18*fade))
					drawIconAt(gtx, icCheck, c, c, 14, alpha(colGreen, fade))
				case i == cur:
					spinner(gtx, c, c, c-float32(gtx.Dp(2)), now, alpha(colBlue, fade))
				default:
					ring(gtx, c, c, c-float32(gtx.Dp(3)), float32(gtx.Dp(1.5)), alpha(colDim, fade))
				}
				return layout.Dimensions{Size: image.Pt(s, s)}
			}),
			layout.Rigid(layout.Spacer{Width: 12}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				c := colDim
				if i <= cur {
					c = colText
				}
				if i < cur {
					c = colMuted
				}
				return label(a.th, 14, name, alpha(c, fade), font.Normal).Layout(gtx)
			}),
		)
	})
}

type colorT = colorNRGBA

func ring(gtx layout.Context, cx, cy, r, w float32, c colorNRGBA) {
	var p clip.Path
	p.Begin(gtx.Ops)
	for k := 0; k <= 48; k++ {
		t := float64(k) / 48 * 2 * math.Pi
		pt := f32.Pt(cx+float32(math.Cos(t))*r, cy+float32(math.Sin(t))*r)
		if k == 0 {
			p.MoveTo(pt)
		} else {
			p.LineTo(pt)
		}
	}
	paint.FillShape(gtx.Ops, c, clip.Stroke{Path: p.End(), Width: w}.Op())
}

func spinner(gtx layout.Context, cx, cy, r, now float32, c colorNRGBA) {
	var p clip.Path
	p.Begin(gtx.Ops)
	start := float64(now) * 6
	for k := 0; k <= 24; k++ {
		t := start + float64(k)/24*math.Pi*1.4
		pt := f32.Pt(cx+float32(math.Cos(t))*r, cy+float32(math.Sin(t))*r)
		if k == 0 {
			p.MoveTo(pt)
		} else {
			p.LineTo(pt)
		}
	}
	paint.FillShape(gtx.Ops, c, clip.Stroke{Path: p.End(), Width: float32(gtx.Dp(2))}.Op())
}

func drawIconAt(gtx layout.Context, ic iconT, cx, cy float32, size unit.Dp, c colorNRGBA) {
	s := float32(gtx.Dp(size))
	st := op.Offset(image.Pt(int(cx-s/2), int(cy-s/2))).Push(gtx.Ops)
	icon(gtx, ic, size, c)
	st.Pop()
}
