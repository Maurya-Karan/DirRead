package handlers

import (
	"dirread/internal/handlers/builds"
	"dirread/internal/scanner"
	"dirread/internal/view"
	_ "embed"
	"image/color"

	"gioui.org/app"
	"gioui.org/io/key"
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
	paths, err := builds.SelectedFolders()
	if err != nil {
		beeep.Alert("Error Connecting with OS", err.Error(), "")
		return err
	}
	dirs = scanner.Scan(paths)
	ww, wh := dirs.PreferredSize()
	w.Option(app.Size(ww, wh))

	dirs.OnOpen = func(path string, isDir bool) {
		go func() {
			_ = builds.Open(path, isDir)
		}()
		w.Perform(system.ActionClose)
	}

	//Listening for events
	for {
		switch e := w.Event().(type) {
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			paint.FillShape(gtx.Ops, color.NRGBA{R: 23, G: 23, B: 23, A: 255}, clip.Rect{Max: gtx.Constraints.Max}.Op())
			for {
				ev, ok := gtx.Event(key.Filter{
					Name:     key.NameEscape,
					Optional: key.ModCtrl | key.ModShift,
				})
				if !ok {
					break
				}
				if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
					w.Perform(system.ActionClose)
				}
			}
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
