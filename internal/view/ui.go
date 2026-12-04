package view

import (
	"dirread/internal/view/assets"
	_ "embed"
	"image"
	"image/color"
	"os"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

//go:embed assets/win_folder.png
var folderPNG []byte

//go:embed assets/win_file.png
var filePNG []byte

type C = layout.Context

type D = layout.Dimensions

type DirTree struct {
	Paths      []string
	Dirs       [][]os.DirEntry
	folderIcon paint.ImageOp
	fileIcon   paint.ImageOp
}

func (dirs *DirTree) Init() {
	dirs.fileIcon = assets.LoadPNG(filePNG)
	dirs.folderIcon = assets.LoadPNG(folderPNG)
}

func (dirs *DirTree) Draw(gtx C, th *material.Theme) D {

	return dirSections(gtx, th, dirs)
}

func dirSections(gtx C, th *material.Theme, sections *DirTree) D {
	rows := make([]layout.FlexChild, 0, len(sections.Paths))

	for i, sec := range sections.Paths {
		sec := sec // capture loop variable
		rows = append(rows, layout.Rigid(func(gtx C) D {
			return layout.Inset{Bottom: unit.Dp(16)}.Layout(gtx, func(gtx C) D {
				return layout.Flex{
					Axis:      layout.Vertical,
					Alignment: layout.Middle, // Centers the header and the tile grid
				}.Layout(gtx,
					// 1. Section Path Header
					layout.Rigid(func(gtx C) D {
						return layout.Inset{Bottom: unit.Dp(12)}.Layout(gtx, func(gtx C) D {
							lbl := material.H6(th, sec)
							lbl.Color = color.NRGBA{R: 240, G: 240, B: 245, A: 255}
							return lbl.Layout(gtx)
						})
					}),
					// 2. Section's m Tiles
					layout.Rigid(func(gtx C) D {

						return tiles(gtx, th, sections.Dirs[i], sections)
					}),
				)
			})
		}))
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func tiles(gtx C, th *material.Theme, items []os.DirEntry, dirs *DirTree) D {

	tileW := gtx.Dp(unit.Dp(110))
	tileH := gtx.Dp(unit.Dp(95))
	radius := gtx.Dp(unit.Dp(10))
	tileBg := color.NRGBA{R: 32, G: 34, B: 44, A: 255}
	textColor := color.NRGBA{R: 230, G: 230, B: 235, A: 255}

	var gridRows []layout.FlexChild

	gridRows = append(gridRows, layout.Rigid(func(gtx C) D {
		var rowCells []layout.FlexChild

		// Inner loop: build each tile in the current row
		for _, item := range items {
			item := item
			rowCells = append(rowCells, layout.Rigid(func(gtx C) D {
				// Gap between tiles
				return layout.UniformInset(unit.Dp(5)).Layout(gtx, func(gtx C) D {
					// Lock tile to a uniform size
					gtx.Constraints = layout.Exact(image.Pt(tileW, tileH))

					return layout.Stack{Alignment: layout.Center}.Layout(gtx,
						// Background card
						layout.Expanded(func(gtx C) D {
							rr := clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Min}, radius)
							paint.FillShape(gtx.Ops, tileBg, rr.Op(gtx.Ops))
							return D{Size: gtx.Constraints.Min}
						}),
						// Icon + Label stacked vertically inside the card
						layout.Stacked(func(gtx C) D {
							return layout.Flex{
								Axis:      layout.Vertical,
								Alignment: layout.Middle,
							}.Layout(gtx,
								layout.Rigid(func(gtx C) D {
									// Constrain icon to 36x36 dp
									iconSize := gtx.Dp(unit.Dp(36))
									var icon paint.ImageOp
									if item.IsDir() {
										icon = dirs.folderIcon
									} else {
										icon = dirs.fileIcon
									}
									gtx.Constraints = layout.Exact(image.Pt(iconSize, iconSize))
									return widget.Image{Src: icon, Fit: widget.Contain}.Layout(gtx)
								}),
								layout.Rigid(layout.Spacer{Height: unit.Dp(8)}.Layout),
								layout.Rigid(func(gtx C) D {
									lbl := material.Body2(th, item.Name())
									lbl.Color = textColor
									lbl.MaxLines = 1
									return lbl.Layout(gtx)
								}),
							)
						}),
					)
				})
			}))
		}

		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, rowCells...)
	}))

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, gridRows...)
}
