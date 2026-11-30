package view

import (
	"image"
	"image/color"
	"log"
	"os"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type ActionItem struct {
	Logo    bool
	Title   string
	Tooltip string
	btn     widget.Clickable
}

type OverlayUI struct {
	CurrentPath string
	Items       []ActionItem
	list        widget.List
}

func NewOverlayUI(folderPath string) *OverlayUI {
	dirs, err := os.ReadDir(folderPath)
	if err != nil {
		log.Fatal(err)
	}
	var acItems []ActionItem

	for _, value := range dirs {
		acItem := ActionItem{}
		if value.IsDir() {
			acItem.Logo = true
			acItem.Title = value.Name()
			acItem.Tooltip = folderPath + "\\" + value.Name()
		} else {
			acItem.Logo = false
			acItem.Title = value.Name()
			acItem.Tooltip = folderPath + "/" + value.Name()
		}
		acItems = append(acItems, acItem)
	}
	return &OverlayUI{
		CurrentPath: folderPath,
		list:        widget.List{List: layout.List{Axis: layout.Vertical}},
		Items:       acItems,
	}
}

func (u *OverlayUI) Layout(gtx layout.Context, th *material.Theme, maxSize image.Point, onSelect func(ActionItem)) layout.Dimensions {
	// Record the inner content with Min=(0,0) so it shrink-wraps to its actual size
	contentGtx := gtx
	contentGtx.Constraints.Min = image.Point{}
	contentGtx.Constraints.Max = maxSize

	macro := op.Record(gtx.Ops)
	dims := layout.UniformInset(unit.Dp(36)).Layout(contentGtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.layoutPathHeader(gtx, th)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(20)}.Layout),
			// Rigid (not Flexed) lets the list shrink-wrap to its items and only scroll if it hits maxSize.Y
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return material.List(th, &u.list).Layout(gtx, len(u.Items), func(gtx layout.Context, i int) layout.Dimensions {
					return layout.Inset{Bottom: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
						return u.layoutItemRow(gtx, th, &u.Items[i], onSelect)
					})
				})
			}),
		)
	})
	call := macro.Stop()

	// Draw background, yellow glow, and white border tightly around the measured content
	drawWindowSurface(
		gtx.Ops,
		image.Rectangle{Max: dims.Size},
		color.NRGBA{R: 25, G: 25, B: 25, A: 255},
		color.NRGBA{R: 25, G: 25, B: 25, A: 255},
	)
	call.Add(gtx.Ops)

	return dims
}

func (u *OverlayUI) layoutPathHeader(gtx layout.Context, th *material.Theme) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lbl := material.Caption(th, "ACTIVE PATH")
			lbl.Color = color.NRGBA{R: 160, G: 160, B: 175, A: 255}
			return lbl.Layout(gtx)
		}),
		layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lbl := material.Body1(th, u.CurrentPath) // <-- renders the selected folder path
			lbl.Color = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
			return lbl.Layout(gtx)
		}),
	)
}

func (u *OverlayUI) layoutItemRow(gtx layout.Context, th *material.Theme, item *ActionItem, onSelect func(ActionItem)) layout.Dimensions {
	if item.btn.Clicked(gtx) {
		onSelect(*item)
	}

	// Slightly brighten card on hover
	cardBg := color.NRGBA{R: 30, G: 32, B: 42, A: 255}
	if item.btn.Hovered() {
		cardBg = color.NRGBA{R: 42, G: 45, B: 58, A: 255}
	}

	dims := item.btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				rr := clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Min}, gtx.Dp(6))
				paint.FillShape(gtx.Ops, cardBg, rr.Op(gtx.Ops))
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: unit.Dp(8), Bottom: unit.Dp(8), Left: unit.Dp(10), Right: unit.Dp(12)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Alignment: layout.Middle}.Layout(gtx,
						// Compact logo badge
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							size := gtx.Dp(28)
							gtx.Constraints = layout.Exact(image.Pt(size, size))
							return layout.Background{}.Layout(gtx,
								func(gtx layout.Context) layout.Dimensions {
									rr := clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Min}, gtx.Dp(6))
									paint.FillShape(gtx.Ops, color.NRGBA{R: 255, G: 245, B: 170, A: 255}, rr.Op(gtx.Ops))
									return layout.Dimensions{Size: gtx.Constraints.Min}
								},
								func(gtx layout.Context) layout.Dimensions {
									return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
										var lbl material.LabelStyle
										if item.Logo {
											lbl = material.Caption(th, "Fol")
										} else {
											lbl = material.Caption(th, "Fil")
										}

										lbl.Color = color.NRGBA{R: 15, G: 15, B: 20, A: 255}
										return lbl.Layout(gtx)
									})
								},
							)
						}),
						layout.Rigid(layout.Spacer{Width: unit.Dp(10)}.Layout),

						// Rigid (not Flexed) so the row shrink-wraps tightly to the text width
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									t := material.Body2(th, item.Title)
									t.Color = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
									return t.Layout(gtx)
								}),
								layout.Rigid(func(gtx layout.Context) layout.Dimensions {
									p := material.Caption(th, item.Tooltip)
									p.Color = color.NRGBA{R: 255, G: 245, B: 170, A: 200}
									return p.Layout(gtx)
								}),
							)
						}),
					)
				})
			},
		)
	})

	// Floating tooltip rendered on top via op.Defer when hovered
	if item.btn.Hovered() && item.Tooltip != "" {
		macro := op.Record(gtx.Ops)
		offset := op.Offset(image.Pt(gtx.Dp(40), dims.Size.Y-gtx.Dp(4))).Push(gtx.Ops)
		layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				rr := clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Min}, gtx.Dp(6))
				paint.FillShape(gtx.Ops, color.NRGBA{R: 12, G: 12, B: 16, A: 245}, rr.Op(gtx.Ops))
				stroke := clip.Stroke{Path: rr.Path(gtx.Ops), Width: 1}.Op()
				paint.FillShape(gtx.Ops, color.NRGBA{R: 255, G: 245, B: 170, A: 180}, stroke)
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.Inset{Top: unit.Dp(4), Bottom: unit.Dp(4), Left: unit.Dp(8), Right: unit.Dp(8)}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					tip := material.Caption(th, item.Tooltip)
					tip.Color = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
					return tip.Layout(gtx)
				})
			},
		)
		offset.Pop()
		op.Defer(gtx.Ops, macro.Stop())
	}

	return dims
}

func drawWindowSurface(ops *op.Ops, rect image.Rectangle, bg, borderColor color.NRGBA) {
	paint.Fill(ops, bg)

	border := clip.Stroke{
		Path:  clip.UniformRRect(rect.Inset(1), 0).Path(ops),
		Width: 2,
	}.Op()
	paint.FillShape(ops, borderColor, border)
}
