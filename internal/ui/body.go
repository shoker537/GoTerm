package ui

import (
	"image"

	"gioui.org/layout"
)

// layoutBody: full-width header (tabs + window buttons in the top-right
// corner), and below it the page, the AI panel and the AI icon rail.
func (a *App) layoutBody(gtx layout.Context) layout.Dimensions {
	fillRect(gtx.Ops, image.Rectangle{Max: gtx.Constraints.Max}, colMain)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(a.layoutHeader),
		layout.Rigid(divider),
		layout.Flexed(1, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{}.Layout(gtx,
				layout.Flexed(1, a.layoutPage),
				layout.Rigid(a.ai.layoutPanel),
				layout.Rigid(a.ai.layoutRail),
			)
		}),
	)
}

func (a *App) layoutPage(gtx layout.Context) layout.Dimensions {
	switch {
	case a.page == pageSettings:
		return a.set.layout(gtx, a)
	case a.page == pageTerminal && a.active != nil:
		return a.layoutTerminal(gtx, a.active)
	}
	return a.home.layout(gtx, a)
}
