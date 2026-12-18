package main

import (
	"log"
	"os"

	"gioui.org/app"
	"gioui.org/unit"

	"GoTerm/internal/ui"
)

func main() {
	go func() {
		w := new(app.Window)
		w.Option(
			app.Title("GoTerm"),
			app.Size(unit.Dp(1440), unit.Dp(880)),
			app.MinSize(unit.Dp(980), unit.Dp(600)),
			app.Decorated(false),
		)
		if err := ui.New(w).Run(); err != nil {
			log.Fatal(err)
		}
		os.Exit(0)
	}()
	app.Main()
}
