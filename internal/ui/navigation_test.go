package ui

import (
	"GoTerm/internal/store"
	"GoTerm/internal/term"
	"gioui.org/f32"
	"gioui.org/layout"
	"gioui.org/op"
	"image"
	"strings"
	"testing"
	"time"
)

func TestSettingsTab(t *testing.T) {
	a := &App{}
	a.openSettings()
	settings := a.selectedTab()
	a.openSettings()
	if len(a.visibleTabs()) != 1 || settings != a.selectedTab() {
		t.Fatal("duplicate settings")
	}
	a.onShortcut("ctrl+shift+w")
	if a.page != pageHome || len(a.visibleTabs()) != 0 {
		t.Fatal("expected home")
	}
	session := &Tab{View: &TermView{}}
	a.tabs = []*Tab{session}
	a.selectTab(session)
	a.openSettings()
	a.onShortcut("nexttab")
	if a.selectedTab() != session {
		t.Fatal("expected terminal")
	}
	a.closeTab(session)
	if a.page != pageSettings || a.active != nil {
		t.Fatal("settings should remain")
	}
	a.closeTab(a.settingsTab)
	if a.page != pageHome {
		t.Fatal("last tab did not return home")
	}
}
func TestHeaderLayout(t *testing.T) {
	a := &App{th: newTheme(), anims: map[any]*anim{}}
	var ops op.Ops
	g := layout.Context{Ops: &ops, Now: time.Now(), Constraints: layout.Exact(image.Pt(700, 40))}
	for i := 0; i < 4; i++ {
		ops.Reset()
		if i == 1 {
			a.openSettings()
		}
		if i == 2 {
			a.page = pageHome
		}
		if i == 3 {
			a.closeTab(a.settingsTab)
		}
		g.Now = g.Now.Add(time.Second)
		if d := a.layoutHeader(g); d.Size != g.Constraints.Max {
			t.Fatalf("header %d: %v", i, d)
		}
	}
}
func TestScrollPixels(t *testing.T) {
	tr := term.New(20, 4)
	tr.MaxSB = 100
	tr.Write([]byte(strings.Repeat("x\r\n", 30)))
	v := &TermView{T: tr, cellH: 20, cellW: 10, cols: 20, rows: 4}
	g := layout.Context{Now: time.Now()}
	v.wheel.Add(-73)
	tick := func() int {
		g.Now = g.Now.Add(16 * time.Millisecond)
		tr.Lock()
		defer tr.Unlock()
		v.advanceScroll(g, 20)
		return tr.ViewOffset()*20 - v.pixelOffset
	}
	if p := tick(); p <= 0 || p >= 73 {
		t.Fatalf("first frame %d", p)
	}
	for i := 0; i < 60; i++ {
		tick()
	}
	if p := tick(); p != 73 {
		t.Fatalf("distance %d", p)
	}
	_, cell, _, _ := v.posAt(f32.Pt(0, 14))
	if cell.Row != tr.TopAbs()+1 {
		t.Fatal("selection shifted")
	}
	v.wheel.Add(1000)
	for i := 0; i < 60; i++ {
		tick()
	}
	if tick() != 0 {
		t.Fatal("past bottom")
	}
}
func TestFolders(t *testing.T) {
	h := &store.Host{Group: "A", ID: "test"}
	s := &store.Store{Hosts: []*store.Host{h}}
	s.RememberFolder("B")
	s.RememberFolder("B")
	s.RememberFolder(h.Group)
	h.Group = "B"
	if len(s.Groups()) != 2 || len(s.HostsIn("A", "")) != 0 || s.HostsIn("B", "")[0] != h {
		t.Fatal("move lost folder or host")
	}
}
