package handlers

import (
	"dirread/internal/view"
	"image/color"

	"gioui.org/app"
	"gioui.org/io/system"

	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"gioui.org/widget/material"
)

func Overlay(w *app.Window, th *material.Theme) error {
	//ops are the operations from the UI
	var ops op.Ops
	var v view.OverlayUI
	w.Perform(system.ActionCenter)

	//Listening for events

	for {
		switch e := w.Event().(type) {
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			paint.FillShape(gtx.Ops, color.NRGBA{R: 25, G: 25, B: 25, A: 255}, clip.Rect{Max: gtx.Constraints.Max}.Op())
			v.Draw(gtx, th)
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
