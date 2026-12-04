package view

import (
	"dirread/internal/view/assets"
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"math"
	"os"

	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

type C = layout.Context
type D = layout.Dimensions

//go:embed assets/win_folder.png
var folderPNG []byte

//go:embed assets/win_file.png
var filePNG []byte

// Shared layout constants in dp (used by both PreferredSize and Draw).
const (
	tileWDp        = 104
	tileHDp        = 90
	tileGapDp      = 4
	cellWDp        = tileWDp + tileGapDp*2 // 112
	cellHDp        = tileHDp + tileGapDp*2 // 98
	cardPadDp      = 7
	borderDp       = 1
	headerHDp      = 26
	emptyCardHDp   = 38
	outerPadDp     = 8
	secGapDp       = 8
	masonryCols    = 4
	masonryMaxRows = 3

	minWinWDp = 300
	maxWinWDp = 1200
	minWinHDp = 100
	maxWinHDp = 900
)

type DirTree struct {
	Paths []string
	Dirs  [][]os.DirEntry

	folderIcon   paint.ImageOp
	fileIcon     paint.ImageOp
	imagesLoaded bool

	canvasList widget.List
	innerLists []widget.List

	// Cached 2-column masonry assignment.
	colIndices    [2][]int
	masonryCached bool
}

// singleSectionMetrics computes a landscape-biased grid for a single folder
// that can expand up to the full 1200x900 window budget.
func singleSectionMetrics(itemCount int) (cols, visibleRows int) {
	if itemCount <= 0 {
		return 1, 0
	}

	maxSingleCols := max(1, (maxWinWDp-outerPadDp*2-2)/cellWDp)
	maxSingleRows := max(1, (maxWinHDp-outerPadDp*2-headerHDp)/cellHDp)

	if itemCount <= 2 {
		cols = itemCount
	} else {
		// Slightly landscape-biased (approx 4:3) so large folders fill the screen naturally.
		cols = int(math.Ceil(math.Sqrt(float64(itemCount) * 1.25)))
	}
	cols = max(1, min(cols, min(itemCount, maxSingleCols)))

	totalRows := (itemCount + cols - 1) / cols
	visibleRows = min(totalRows, maxSingleRows)
	return cols, visibleRows
}

// masonrySectionHeight computes the height (in dp) of one card in 2-column masonry mode.
func masonrySectionHeight(itemCount int) int {
	if itemCount == 0 {
		return emptyCardHDp
	}
	totalRows := max(1, (itemCount+masonryCols-1)/masonryCols)
	visibleRows := min(totalRows, masonryMaxRows)
	return headerHDp + visibleRows*cellHDp + cardPadDp*2 + borderDp*2
}

// buildMasonrySplit assigns each section to whichever of the 2 columns is currently shorter.
func (dirs *DirTree) buildMasonrySplit() {
	dirs.colIndices[0] = dirs.colIndices[0][:0]
	dirs.colIndices[1] = dirs.colIndices[1][:0]

	var colH [2]int
	for i := range dirs.Paths {
		count := 0
		if i < len(dirs.Dirs) {
			count = len(dirs.Dirs[i])
		}
		secH := masonrySectionHeight(count)

		target := 0
		if colH[1] < colH[0] {
			target = 1
		}
		dirs.colIndices[target] = append(dirs.colIndices[target], i)
		if colH[target] > 0 {
			colH[target] += secGapDp
		}
		colH[target] += secH
	}

	dirs.masonryCached = true
}

// PreferredSize calculates the ideal window width and height based on the current sections,
// clamped to [300x100, 1200x900]. Call this before starting the Gio event loop.
func (dirs *DirTree) PreferredSize() (unit.Dp, unit.Dp) {
	n := len(dirs.Paths)
	if n == 0 {
		return unit.Dp(minWinWDp), unit.Dp(minWinHDp)
	}

	// Single-section mode: frameless, expands up to 1200x900 as needed.
	if n == 1 {
		count := 0
		if len(dirs.Dirs) > 0 {
			count = len(dirs.Dirs[0])
		}
		if count == 0 {
			return unit.Dp(minWinWDp), unit.Dp(minWinHDp)
		}

		cols, visibleRows := singleSectionMetrics(count)
		w := cols*cellWDp + outerPadDp*2 + 2
		h := headerHDp + visibleRows*cellHDp + outerPadDp*2

		w = max(minWinWDp, min(w, maxWinWDp))
		h = max(minWinHDp, min(h, maxWinHDp))
		return unit.Dp(w), unit.Dp(h)
	}

	// 2-column masonry mode.
	dirs.buildMasonrySplit()

	cardChromeW := cardPadDp*2 + borderDp*2 + 2
	colW := masonryCols*cellWDp + cardChromeW
	totalW := colW*2 + secGapDp + outerPadDp*2

	var colH [2]int
	for col := 0; col < 2; col++ {
		for pos, idx := range dirs.colIndices[col] {
			count := 0
			if idx < len(dirs.Dirs) {
				count = len(dirs.Dirs[idx])
			}
			if pos > 0 {
				colH[col] += secGapDp
			}
			colH[col] += masonrySectionHeight(count)
		}
	}

	totalH := max(colH[0], colH[1]) + outerPadDp*2

	totalW = max(minWinWDp, min(totalW, maxWinWDp))
	totalH = max(minWinHDp, min(totalH, maxWinHDp))
	return unit.Dp(totalW), unit.Dp(totalH)
}

// Draw is the main rendering entry point.
func (dirs *DirTree) Draw(gtx C, th *material.Theme) D {
	if !dirs.imagesLoaded {
		dirs.fileIcon = assets.LoadPNG(filePNG)
		dirs.folderIcon = assets.LoadPNG(folderPNG)
		dirs.imagesLoaded = true
	}

	if len(dirs.innerLists) < len(dirs.Paths) {
		extra := make([]widget.List, len(dirs.Paths)-len(dirs.innerLists))
		dirs.innerLists = append(dirs.innerLists, extra...)
	}

	return dirSections(gtx, th, dirs)
}

func dirSections(gtx C, th *material.Theme, dirs *DirTree) D {
	n := len(dirs.Paths)
	if n == 0 {
		lbl := material.Body1(th, "No folders selected")
		lbl.Color = color.NRGBA{R: 150, G: 155, B: 170, A: 255}
		return layout.Center.Layout(gtx, lbl.Layout)
	}

	// Single-section mode: no double frame, uses the full window directly.
	if n == 1 {
		var entries []os.DirEntry
		if len(dirs.Dirs) > 0 {
			entries = dirs.Dirs[0]
		}
		cols, _ := singleSectionMetrics(len(entries))

		return layout.UniformInset(unit.Dp(outerPadDp)).Layout(gtx, func(gtx C) D {
			return drawSectionContent(gtx, th, dirs.Paths[0], entries, cols, &dirs.innerLists[0], dirs)
		})
	}

	// 2-column masonry mode (uses cached split).
	if !dirs.masonryCached {
		dirs.buildMasonrySplit()
	}

	dirs.canvasList.Axis = layout.Vertical
	return dirs.canvasList.Layout(gtx, 1, func(gtx C, _ int) D {
		return layout.UniformInset(unit.Dp(outerPadDp)).Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D {
					return drawColumn(gtx, th, dirs.colIndices[0], dirs)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(secGapDp)}.Layout),
				layout.Flexed(1, func(gtx C) D {
					return drawColumn(gtx, th, dirs.colIndices[1], dirs)
				}),
			)
		})
	})
}

func drawColumn(gtx C, th *material.Theme, indices []int, dirs *DirTree) D {
	children := make([]layout.FlexChild, 0, len(indices))

	for pos, idx := range indices {
		secIdx := idx
		bottomGap := unit.Dp(secGapDp)
		if pos == len(indices)-1 {
			bottomGap = 0
		}

		children = append(children, layout.Rigid(func(gtx C) D {
			var entries []os.DirEntry
			if secIdx < len(dirs.Dirs) {
				entries = dirs.Dirs[secIdx]
			}
			secH := gtx.Dp(unit.Dp(masonrySectionHeight(len(entries))))

			return layout.Inset{Bottom: bottomGap}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				gtx.Constraints.Min.Y = secH
				gtx.Constraints.Max.Y = secH
				return drawSectionCard(gtx, th, dirs.Paths[secIdx], entries, masonryCols, &dirs.innerLists[secIdx], dirs)
			})
		}))
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// drawSectionCard wraps a section in a rounded card (used in 2-column masonry mode).
func drawSectionCard(
	gtx C,
	th *material.Theme,
	path string,
	entries []os.DirEntry,
	maxCols int,
	list *widget.List,
	dirs *DirTree,
) D {
	radius := gtx.Dp(unit.Dp(10))
	cardBg := color.NRGBA{R: 25, G: 25, B: 25, A: 255}
	borderColor := color.NRGBA{R: 25, G: 25, B: 25, A: 255}

	return widget.Border{
		Color:        borderColor,
		CornerRadius: unit.Dp(6),
		Width:        unit.Dp(borderDp),
	}.Layout(gtx, func(gtx C) D {
		size := gtx.Constraints.Min
		rr := clip.UniformRRect(image.Rectangle{Max: size}, radius)
		paint.FillShape(gtx.Ops, cardBg, rr.Op(gtx.Ops))

		if len(entries) == 0 {
			return drawEmptyHeader(gtx, th, path)
		}

		return layout.UniformInset(unit.Dp(cardPadDp)).Layout(gtx, func(gtx C) D {
			return drawSectionContent(gtx, th, path, entries, maxCols, list, dirs)
		})
	})
}

// drawEmptyHeader renders the slim muted bar for empty folders.
func drawEmptyHeader(gtx C, th *material.Theme, path string) D {
	return layout.Inset{
		Left:  unit.Dp(10),
		Right: unit.Dp(10),
		Top:   unit.Dp(10),
	}.Layout(gtx, func(gtx C) D {
		return layout.Flex{
			Axis:      layout.Horizontal,
			Alignment: layout.Middle,
		}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D {
				lbl := material.Body1(th, path)
				lbl.Color = color.NRGBA{R: 120, G: 124, B: 135, A: 255}
				lbl.MaxLines = 1
				return lbl.Layout(gtx)
			}),
			layout.Rigid(func(gtx C) D {
				lbl := material.Caption(th, "Empty")
				lbl.Color = color.NRGBA{R: 130, G: 135, B: 150, A: 255}
				return layout.Inset{Left: unit.Dp(8)}.Layout(gtx, lbl.Layout)
			}),
		)
	})
}

// drawSectionContent renders the header (path + item count) and the scrollable tile grid.
func drawSectionContent(
	gtx C,
	th *material.Theme,
	path string,
	entries []os.DirEntry,
	maxCols int,
	list *widget.List,
	dirs *DirTree,
) D {
	if len(entries) == 0 {
		return drawEmptyHeader(gtx, th, path)
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		// 1. Header: path on the left, item count on the right.
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Bottom: unit.Dp(4), Left: unit.Dp(4), Right: unit.Dp(4)}.Layout(gtx, func(gtx C) D {
				return layout.Flex{
					Axis:      layout.Horizontal,
					Alignment: layout.Middle,
				}.Layout(gtx,
					// Section Header
					layout.Flexed(1, func(gtx C) D {
						lbl := material.Body2(th, path)
						lbl.Alignment = text.Middle
						lbl.Color = color.NRGBA{R: 235, G: 238, B: 245, A: 255}
						lbl.MaxLines = 1
						return lbl.Layout(gtx)
					}),
					layout.Rigid(func(gtx C) D {
						lbl := material.Caption(th, formatItemCount(len(entries)))
						lbl.Color = color.NRGBA{R: 130, G: 135, B: 150, A: 255}
						return layout.Inset{Left: unit.Dp(8)}.Layout(gtx, lbl.Layout)
					}),
				)
			})
		}),

		// 2. Scrollable tile grid.
		layout.Flexed(1, func(gtx C) D {
			return tiles(gtx, th, entries, maxCols, list, dirs)
		}),
	)
}

func formatItemCount(n int) string {
	if n == 1 {
		return "1 item"
	}
	return fmt.Sprintf("%d items", n)
}

func tiles(gtx C, th *material.Theme, items []os.DirEntry, maxSectionCols int, list *widget.List, dirs *DirTree) D {
	tileW := gtx.Dp(unit.Dp(tileWDp))
	tileH := gtx.Dp(unit.Dp(tileHDp))
	cellW := gtx.Dp(unit.Dp(cellWDp))
	radius := gtx.Dp(unit.Dp(8))

	cols := min(maxSectionCols, max(1, gtx.Constraints.Max.X/cellW))
	totalRows := (len(items) + cols - 1) / cols

	list.Axis = layout.Vertical
	return list.Layout(gtx, totalRows, func(gtx C, row int) D {
		start := row * cols
		end := min(start+cols, len(items))
		rowItems := items[start:end]

		rowCells := make([]layout.FlexChild, 0, len(rowItems))
		for _, item := range rowItems {
			entry := item
			rowCells = append(rowCells, layout.Rigid(func(gtx C) D {
				return layout.UniformInset(unit.Dp(tileGapDp)).Layout(gtx, func(gtx C) D {
					tileSize := image.Pt(tileW, tileH)
					gtx.Constraints = layout.Exact(tileSize)

					rr := clip.UniformRRect(image.Rectangle{Max: tileSize}, radius)
					paint.FillShape(gtx.Ops, color.NRGBA{R: 20, G: 20, B: 20, A: 255}, rr.Op(gtx.Ops))

					icon := dirs.fileIcon
					if entry.IsDir() {
						icon = dirs.folderIcon
					}

					layout.Inset{
						Top:    unit.Dp(12),
						Left:   unit.Dp(6),
						Right:  unit.Dp(6),
						Bottom: unit.Dp(4),
					}.Layout(gtx, func(gtx C) D {
						return layout.Flex{
							Axis:      layout.Vertical,
							Alignment: layout.Middle,
						}.Layout(gtx,
							layout.Rigid(func(gtx C) D {
								iconSize := gtx.Dp(unit.Dp(34))
								gtx.Constraints = layout.Exact(image.Pt(iconSize, iconSize))
								return widget.Image{Src: icon, Fit: widget.Contain}.Layout(gtx)
							}),
							layout.Rigid(layout.Spacer{Height: unit.Dp(5)}.Layout),
							layout.Rigid(func(gtx C) D {
								lbl := material.Body2(th, entry.Name())
								lbl.TextSize = unit.Sp(12)
								lbl.Color = color.NRGBA{R: 230, G: 230, B: 235, A: 255}
								lbl.Alignment = text.Middle
								lbl.MaxLines = 2
								return lbl.Layout(gtx)
							}),
						)
					})

					return D{Size: tileSize}
				})
			}))
		}

		return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, rowCells...)
	})
}
