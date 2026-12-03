package view

import (
	"fmt"
	"image/color"

	"gioui.org/layout"
	"gioui.org/text"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type C = layout.Context

type D = layout.Dimensions

type OverlayUI struct {
	count       int
	button      widget.Clickable
	closeButton widget.Clickable
}

func (el *OverlayUI) Draw(gtx C, th *material.Theme) D {

	if el.button.Clicked(gtx) {
		el.count += 1
	}
	return layout.Flex{
		Axis:    layout.Vertical,
		Spacing: layout.SpaceEvenly,
		Gap:     12,
	}.Layout(gtx,

		// Numbers
		layout.Rigid(
			func(gtx C) D {
				title := material.H2(th, fmt.Sprint(el.count))
				title.Alignment = text.Middle
				maroon := color.NRGBA{R: 127, G: 0, B: 0, A: 255}
				title.Color = maroon
				return title.Layout(gtx)
			},
		),

		// Button
		layout.Rigid(
			func(gtx C) D {

				btn := material.Button(th, &el.button, "click me")
				return btn.Layout(gtx)
			},
		),
	)
}
