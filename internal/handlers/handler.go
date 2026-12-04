package handlers

import (
	"dirread/internal/scanner"
	"dirread/internal/view"
	_ "embed"
	"image/color"

	"gioui.org/app"
	"gioui.org/io/system"
	"github.com/gen2brain/beeep"

	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"gioui.org/widget/material"
)

func Overlay(w *app.Window, th *material.Theme) error {
	//ops are the operations from the UI
	var ops op.Ops
	var dirs *view.DirTree
	w.Perform(system.ActionCenter)
	paths, err := SelectedFolders()
	if err != nil {
		beeep.Alert("Error Connecting with OS", err.Error(), "")
		return err
	}
	dirs = scanner.Scan(paths)
	ww, wh := dirs.PreferredSize()
	w.Option(app.Size(ww, wh))
	//Listening for events
	for {
		switch e := w.Event().(type) {
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			paint.FillShape(gtx.Ops, color.NRGBA{R: 25, G: 25, B: 25, A: 255}, clip.Rect{Max: gtx.Constraints.Max}.Op())
			dirs.Draw(gtx, th)
			e.Frame(gtx.Ops)

		case app.ConfigEvent:
			if !e.Config.Focused {
				w.Perform(system.ActionClose)
			}

		case app.DestroyEvent:
			return e.Err
		}
	}
}
