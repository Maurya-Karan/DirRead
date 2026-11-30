package view

import (
	_ "embed"
	"image"
	"image/color"

	_ "image/png"

	"log"
	"os"

	"dirread/internal/view/assets"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

//go:embed assets/win_folder.png
var folderPNG []byte

//go:embed assets/win_file.png
var filePNG []byte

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
	folderIcon  paint.ImageOp
	fileIcon    paint.ImageOp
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
		folderIcon:  assets.LoadPNG(folderPNG),
		fileIcon:    assets.LoadPNG(filePNG),
		Items:       acItems,
	}
}

const (
	tileWidthDp    = 110
	tileHeightDp   = 96
	gridGapDp      = 10
	maxVisibleRows = 4
)

func (u *OverlayUI) Layout(gtx layout.Context, th *material.Theme, maxSize image.Point, onSelect func(ActionItem)) layout.Dimensions {
	contentGtx := gtx
	contentGtx.Constraints.Min = image.Point{}
	contentGtx.Constraints.Max = maxSize

	padPx := gtx.Dp(28)
	innerMaxW := max(1, maxSize.X-2*padPx)

	// Calculate the exact compact width for 3 cols (<=6 items) or 6 cols (>6 items)
	cols := 3
	if len(u.Items) > 6 {
		cols = 6
	}
	tileW := gtx.Dp(tileWidthDp)
	gapPx := gtx.Dp(gridGapDp)

	rows := (len(u.Items) + cols - 1) / cols
	scrollbarLane := 0
	if rows > maxVisibleRows {
		scrollbarLane = gtx.Dp(14)
	}

	gridW := min(cols*tileW+(cols-1)*gapPx+scrollbarLane, innerMaxW)

	macro := op.Record(gtx.Ops)
	dims := layout.UniformInset(unit.Dp(28)).Layout(contentGtx, func(gtx layout.Context) layout.Dimensions {
		// Lock inner content width to exact gridW so header + grid align and window shrink-wraps tightly
		gtx.Constraints.Min.X = gridW
		gtx.Constraints.Max.X = gridW

		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.layoutPathHeader(gtx, th)
			}),
			layout.Rigid(layout.Spacer{Height: unit.Dp(18)}.Layout),
			layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				return u.layoutFolderGrid(gtx, th, cols, scrollbarLane, onSelect)
			}),
		)
	})
	call := macro.Stop()

	drawWindowSurface(
		gtx.Ops,
		image.Rectangle{Max: dims.Size},
		color.NRGBA{R: 25, G: 25, B: 25, A: 255},
		color.NRGBA{R: 60, G: 60, B: 70, A: 255},
	)
	call.Add(gtx.Ops)

	return dims
}

func (u *OverlayUI) layoutPathHeader(gtx layout.Context, th *material.Theme) layout.Dimensions {
	return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
		layout.Rigid(layout.Spacer{Height: unit.Dp(4)}.Layout),
		layout.Rigid(func(gtx layout.Context) layout.Dimensions {
			lbl := material.Body1(th, u.CurrentPath)
			lbl.Color = color.NRGBA{R: 255, G: 255, B: 255, A: 255}
			lbl.Alignment = text.Middle
			return lbl.Layout(gtx)
		}),
	)
}

func (u *OverlayUI) layoutFolderGrid(gtx layout.Context, th *material.Theme, cols, scrollbarLane int, onSelect func(ActionItem)) layout.Dimensions {
	if len(u.Items) == 0 {
		return layout.Center.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			lbl := material.Caption(th, "No folders or files found")
			lbl.Color = color.NRGBA{R: 160, G: 160, B: 175, A: 255}
			return lbl.Layout(gtx)
		})
	}

	gapPx := gtx.Dp(gridGapDp)
	tileH := gtx.Dp(tileHeightDp)
	gridW := gtx.Constraints.Max.X

	usableW := max(1, gridW-scrollbarLane)
	tileW := max(1, (usableW-(cols-1)*gapPx)/cols)

	rows := (len(u.Items) + cols - 1) / cols
	visibleRows := min(rows, maxVisibleRows)
	gridH := min(visibleRows*tileH+(visibleRows-1)*gapPx, gtx.Constraints.Max.Y)

	listGtx := gtx
	listGtx.Constraints.Min = image.Pt(gridW, gridH)
	listGtx.Constraints.Max = image.Pt(gridW, gridH)

	return material.List(th, &u.list).Layout(listGtx, rows, func(gtx layout.Context, row int) layout.Dimensions {
		start := row * cols
		end := min(start+cols, len(u.Items))

		children := make([]layout.FlexChild, 0, (end-start)*2)
		for i := start; i < end; i++ {
			item := &u.Items[i]

			if i > start {
				children = append(children, layout.Rigid(layout.Spacer{Width: unit.Dp(gridGapDp)}.Layout))
			}

			children = append(children, layout.Rigid(func(gtx layout.Context) layout.Dimensions {
				w := min(tileW, gtx.Constraints.Max.X)
				h := min(tileH, gtx.Constraints.Max.Y)
				gtx.Constraints = layout.Exact(image.Pt(w, h))
				return u.layoutTile(gtx, th, item, onSelect)
			}))
		}

		bottomGap := unit.Dp(gridGapDp)
		if row == rows-1 {
			bottomGap = 0
		}

		return layout.Inset{Bottom: bottomGap}.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, children...)
		})
	})
}

func (u *OverlayUI) layoutTile(gtx layout.Context, th *material.Theme, item *ActionItem, onSelect func(ActionItem)) layout.Dimensions {
	if item.btn.Clicked(gtx) {
		onSelect(*item)
	}

	cardBg := color.NRGBA{R: 30, G: 32, B: 42, A: 255}
	if item.btn.Hovered() {
		cardBg = color.NRGBA{R: 45, G: 48, B: 64, A: 255}
	}

	return item.btn.Layout(gtx, func(gtx layout.Context) layout.Dimensions {
		return layout.Background{}.Layout(gtx,
			func(gtx layout.Context) layout.Dimensions {
				rr := clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Min}, gtx.Dp(8))
				paint.FillShape(gtx.Ops, cardBg, rr.Op(gtx.Ops))
				return layout.Dimensions{Size: gtx.Constraints.Min}
			},
			func(gtx layout.Context) layout.Dimensions {
				return layout.UniformInset(unit.Dp(8)).Layout(gtx, func(gtx layout.Context) layout.Dimensions {
					return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
						// Folder / File logo placeholder (swap with widget.Image later)
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							iconSize := gtx.Dp(40)
							gtx.Constraints = layout.Exact(image.Pt(iconSize, iconSize))

							imgOp := u.fileIcon
							if item.Logo {
								imgOp = u.folderIcon
							}

							return widget.Image{
								Src:      imgOp,
								Fit:      widget.Contain,
								Position: layout.Center,
							}.Layout(gtx)
						}),
						layout.Rigid(layout.Spacer{Height: unit.Dp(6)}.Layout),
						// Centered filename (max 2 lines)
						layout.Rigid(func(gtx layout.Context) layout.Dimensions {
							lbl := material.Caption(th, item.Title)
							lbl.Color = color.NRGBA{R: 240, G: 242, B: 250, A: 255}
							lbl.Alignment = text.Middle
							lbl.MaxLines = 2
							return lbl.Layout(gtx)
						}),
					)
				})
			},
		)
	})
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
