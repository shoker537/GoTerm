package ui

import (
	"testing"
	"time"

	"gioui.org/layout"
	"gioui.org/op"
)

func TestTabExitOverlap(t *testing.T) {
	left, mid, right := &Tab{}, &Tab{}, &Tab{}
	a := &App{tabs: []*Tab{left, mid, right}}
	var ops op.Ops
	g := layout.Context{Ops: &ops, Now: time.Now()}
	for _, tab := range a.tabs {
		tab.appear.to(g, 1, 10)
	}
	a.closeTab(mid)
	items := a.tabStripItems(g)
	if len(a.visibleTabs()) != 2 || len(items) != 3 || items[1] != mid || mid.exit.width != 1 {
		t.Fatal("wrong initial strip")
	}
	g.Now = g.Now.Add(tabExitDuration / 2)
	a.closeTab(left)
	items = a.tabStripItems(g)
	if len(items) != 3 || items[0] != left || items[1] != mid || items[2] != right || mid.exit.width != 0.5 {
		t.Fatal("overlapping closes changed tab order or width")
	}
	g.Now = g.Now.Add(tabExitDuration / 2)
	items = a.tabStripItems(g)
	if len(items) != 2 || items[0] != left || items[1] != right {
		t.Fatal("first close did not finish independently")
	}
	g.Now = g.Now.Add(tabExitDuration / 2)
	items = a.tabStripItems(g)
	if len(items) != 1 || items[0] != right || len(a.closing) != 0 {
		t.Fatal("closing tabs retained")
	}
}
