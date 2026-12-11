package view

import (
	"dirread/internal/view/assets"
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"io"
	"log"
	"math"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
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

//go:embed assets/file.png
var filePNG []byte

// Shared layout constants in dp (used by both PreferredSize and Draw).
const (
	tileWDp         = 100
	tileHDp         = 98
	tileGapDp       = 2
	cardPadDp       = 6
	borderDp        = 0
	headerGapDp     = 6
	scrollbarLaneDp = 8
	outerPadDp      = 8
	secGapDp        = 4
	masonryCols     = 5 // Change to 3, 4, 5, or 6 freely
	masonryMaxRows  = 4
	secCR           = 2
	minWinWDp       = 300
	maxWinWDp       = 1600
	minWinHDp       = 100
	maxWinHDp       = 720

	copiedFlashDuration = 1200 * time.Millisecond
)

// OpenAction represents a deferred right-click action on a tile.
type TileAction struct {
	Path  string
	IsDir bool
}

type BackAction struct {
	Path string
}

// tileInput tracks hover and multi-button clicks for a single tile without
// interfering with parent widget.List scroll gestures.
type tileInput struct {
	tag        int
	hovered    bool
	pressedBtn pointer.Buttons
}

func (t *tileInput) update(gtx C, size image.Point) (leftClick, rightClick, middleClick bool) {
	for {
		ev, ok := gtx.Event(pointer.Filter{
			Target: &t.tag,
			Kinds:  pointer.Enter | pointer.Leave | pointer.Press | pointer.Release | pointer.Cancel,
		})
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}

		switch e.Kind {
		case pointer.Enter:
			t.hovered = true
		case pointer.Leave:
			t.hovered = false
		case pointer.Cancel:
			// Fires if a parent widget.List claims the gesture for scrolling.
			t.hovered = false
			t.pressedBtn = 0
		case pointer.Press:
			switch {
			case e.Buttons.Contain(pointer.ButtonPrimary):
				t.pressedBtn = pointer.ButtonPrimary
			case e.Buttons.Contain(pointer.ButtonSecondary):
				t.pressedBtn = pointer.ButtonSecondary
			case e.Buttons.Contain(pointer.ButtonTertiary):
				t.pressedBtn = pointer.ButtonTertiary
			case e.Buttons.Contain(pointer.ButtonQuaternary):
				t.pressedBtn = pointer.ButtonQuaternary
			}
		case pointer.Release:
			inside := e.Position.X >= 0 && e.Position.Y >= 0 &&
				e.Position.X < float32(size.X) && e.Position.Y < float32(size.Y)
			if inside {
				switch t.pressedBtn {
				case pointer.ButtonPrimary:
					leftClick = true
				case pointer.ButtonSecondary:
					rightClick = true
				case pointer.ButtonTertiary, pointer.ButtonQuaternary:
					middleClick = true
				}
			}
			t.pressedBtn = 0
		}
	}
	return leftClick, rightClick, middleClick
}

type DirTree struct {
	Paths []string
	Dirs  [][]os.DirEntry

	// OnOpen is invoked after the frame finishes when a tile is right-clicked.
	// Keep OS-specific file opening / Explorer navigation inside this callback.
	OnOpen func(path string, isDir bool)
	OnBack func(path string)

	folderIcon   paint.ImageOp
	fileIcon     paint.ImageOp
	imagesLoaded bool

	canvasList   widget.List
	innerLists   []widget.List
	tileInputs   [][]tileInput
	headerInputs []tileInput
	cardInputs   []tileInput
	copiedUntil  []time.Time
	pendingOpen  *TileAction
	pendingBack  *BackAction

	activeSec int
	// Cached 2-column masonry assignment.
	colIndices      [2][]int
	masonryColsUsed int
	masonryCached   bool
}

// syncState ensures per-section scroll lists, feedback timers, and per-tile pointer
// trackers match the current Paths/Dirs slices without reallocating every frame.
func (dirs *DirTree) syncState() {
	n := len(dirs.Paths)

	if len(dirs.innerLists) < n {
		dirs.innerLists = append(dirs.innerLists, make([]widget.List, n-len(dirs.innerLists))...)
	}
	if len(dirs.copiedUntil) < n {
		dirs.copiedUntil = append(dirs.copiedUntil, make([]time.Time, n-len(dirs.copiedUntil))...)
	}
	if len(dirs.headerInputs) < n {
		dirs.headerInputs = append(dirs.headerInputs, make([]tileInput, n-len(dirs.headerInputs))...)
	}
	if len(dirs.cardInputs) < n {
		dirs.cardInputs = append(dirs.cardInputs, make([]tileInput, n-len(dirs.cardInputs))...)
	}
	if len(dirs.tileInputs) < n {
		dirs.tileInputs = append(dirs.tileInputs, make([][]tileInput, n-len(dirs.tileInputs))...)
	}
	if dirs.activeSec >= n {
		dirs.activeSec = max(0, n-1)
	}

	for i := 0; i < n; i++ {
		itemCount := 0
		if i < len(dirs.Dirs) {
			itemCount = len(dirs.Dirs[i])
		}
		if len(dirs.tileInputs[i]) != itemCount {
			dirs.tileInputs[i] = make([]tileInput, itemCount)
		}
	}
}

// singleSectionMetrics computes a landscape-biased grid for a single folder
// that can expand up to the full 1200x900 window budget.
func singleSectionMetrics(itemCount int) (cols, visibleRows int) {
	if itemCount <= 0 {
		return 1, 0
	}
	cellWDp := tileWDp + tileGapDp*2
	cellHDp := tileHDp + tileGapDp*2
	maxSingleCols := max(1, (maxWinWDp-outerPadDp*2-2)/cellWDp)
	maxSingleRows := max(1, (maxWinHDp-outerPadDp*2-32)/cellHDp)

	if itemCount <= 2 {
		cols = itemCount
	} else {
		cols = int(math.Ceil(math.Sqrt(float64(itemCount) * 1.25)))
	}
	cols = max(1, min(cols, min(itemCount, maxSingleCols)))

	totalRows := (itemCount + cols - 1) / cols
	visibleRows = min(totalRows, maxSingleRows)
	return cols, visibleRows
}

// masonrySectionEstimateDp is used only for column balancing and initial window-size hints.
func masonrySectionEstimateDp(itemCount, cols int) int {
	if itemCount == 0 {
		return 32 + cardPadDp*2 + 2
	}
	cols = max(1, cols)
	totalRows := (itemCount + cols - 1) / cols
	visibleRows := min(totalRows, masonryMaxRows)
	cellHDp := tileHDp + tileGapDp*2
	return 32 + visibleRows*(cellHDp+2) + cardPadDp*2 + 2
}

func (dirs *DirTree) buildMasonrySplit(cols int) {
	cols = max(1, cols)
	dirs.colIndices[0] = dirs.colIndices[0][:0]
	dirs.colIndices[1] = dirs.colIndices[1][:0]

	var colH [2]int
	for i := range dirs.Paths {
		count := 0
		if i < len(dirs.Dirs) {
			count = len(dirs.Dirs[i])
		}
		secH := masonrySectionEstimateDp(count, cols)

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

	dirs.masonryColsUsed = cols
	dirs.masonryCached = true
}

// PreferredSize calculates the ideal window width and height based on the current sections
func (dirs *DirTree) PreferredSize() (unit.Dp, unit.Dp) {
	n := len(dirs.Paths)
	if n == 0 {
		return unit.Dp(minWinWDp), unit.Dp(minWinHDp)
	}

	cellWDp := tileWDp + tileGapDp*2
	cellHDp := tileHDp + tileGapDp*2

	if n == 1 {
		count := 0
		if len(dirs.Dirs) > 0 {
			count = len(dirs.Dirs[0])
		}
		if count == 0 {
			return unit.Dp(minWinWDp), unit.Dp(minWinHDp)
		}

		cols, visibleRows := singleSectionMetrics(count)
		w := cols*(cellWDp+2) + outerPadDp*2 + scrollbarLaneDp + 4
		h := 32 + visibleRows*(cellHDp+2) + outerPadDp*2 + 4

		w = max(minWinWDp, min(w, maxWinWDp))
		h = max(minWinHDp, min(h, maxWinHDp))
		return unit.Dp(w), unit.Dp(h)
	}

	dirs.buildMasonrySplit(masonryCols)

	colW := masonryCols*(cellWDp+2) + cardPadDp*2 + scrollbarLaneDp + 4
	totalW := colW*2 + secGapDp + outerPadDp*2 + 4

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
			colH[col] += masonrySectionEstimateDp(count, masonryCols)
		}
	}

	totalH := max(colH[0], colH[1]) + outerPadDp*2 + 4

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

	dirs.syncState()
	dirs.handleBackShortcuts(gtx)
	dims := dirSections(gtx, th, dirs)

	// Dispatch right-click action safely after layout finishes.
	if dirs.pendingOpen != nil {
		act := *dirs.pendingOpen
		dirs.pendingOpen = nil
		if dirs.OnOpen != nil {
			dirs.OnOpen(act.Path, act.IsDir)
		}
	}

	if dirs.pendingBack != nil {
		log.Println("Registered Back Button:")
		action := *dirs.pendingBack
		dirs.pendingBack = nil
		if dirs.OnBack != nil {
			dirs.OnBack(action.Path)
		}
	}

	return dims
}

func dirSections(gtx C, th *material.Theme, dirs *DirTree) D {
	n := len(dirs.Paths)
	if n == 0 {
		lbl := material.Body1(th, "No folders selected\nUse . for current directory")
		lbl.Color = color.NRGBA{R: 150, G: 155, B: 170, A: 255}
		return layout.Center.Layout(gtx, lbl.Layout)
	}

	outerPad := gtx.Dp(unit.Dp(outerPadDp))
	tileGap := gtx.Dp(unit.Dp(tileGapDp))
	minCellW := gtx.Dp(unit.Dp(tileWDp)) + tileGap*2
	sbLane := gtx.Dp(unit.Dp(scrollbarLaneDp))

	// Single-section mode: adapt cols down if OS clamped the window narrower.
	if n == 1 {
		var entries []os.DirEntry
		if len(dirs.Dirs) > 0 {
			entries = dirs.Dirs[0]
		}
		cols, _ := singleSectionMetrics(len(entries))
		availW := max(1, gtx.Constraints.Max.X-outerPad*2-sbLane)
		cols = min(cols, max(1, availW/minCellW))

		return layout.UniformInset(unit.Dp(outerPadDp)).Layout(gtx, func(gtx C) D {
			return drawSectionCard(gtx, th, 0, entries, cols, dirs, true)
		})
	}

	// Compute actualCols once from the real available column width.
	secGap := gtx.Dp(unit.Dp(secGapDp))
	cardPad := gtx.Dp(unit.Dp(cardPadDp))
	colW := max(1, (gtx.Constraints.Max.X-outerPad*2-secGap)/2)
	usableForCols := max(1, colW-cardPad*2-sbLane)
	actualCols := min(masonryCols, max(1, usableForCols/minCellW))

	if !dirs.masonryCached || dirs.masonryColsUsed != actualCols {
		dirs.buildMasonrySplit(actualCols)
	}

	drawColumns := func(gtx C) D {
		return layout.UniformInset(unit.Dp(outerPadDp)).Layout(gtx, func(gtx C) D {
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D {
					return drawColumn(gtx, th, dirs.colIndices[0], actualCols, dirs)
				}),
				layout.Rigid(layout.Spacer{Width: unit.Dp(secGapDp)}.Layout),
				layout.Flexed(1, func(gtx C) D {
					return drawColumn(gtx, th, dirs.colIndices[1], actualCols, dirs)
				}),
			)
		})
	}

	pillH, fullHeaderH := measureHeaderMetrics(gtx, th)
	col0H := exactColumnPixelHeight(gtx, dirs.colIndices[0], actualCols, pillH, fullHeaderH, dirs)
	col1H := exactColumnPixelHeight(gtx, dirs.colIndices[1], actualCols, pillH, fullHeaderH, dirs)
	exactMasonryH := max(col0H, col1H) + outerPad*2

	// Skip outer scroll list when everything fits so inner cards get uncontested wheel events.
	if exactMasonryH <= gtx.Constraints.Max.Y {
		return drawColumns(gtx)
	}

	dirs.canvasList.Axis = layout.Vertical
	return slimMaterialList(th, &dirs.canvasList).Layout(gtx, 1, func(gtx C, _ int) D {
		return drawColumns(gtx)
	})
}

func drawColumn(gtx C, th *material.Theme, indices []int, actualCols int, dirs *DirTree) D {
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
			return layout.Inset{Bottom: bottomGap}.Layout(gtx, func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				gtx.Constraints.Min.Y = 0
				return drawSectionCard(gtx, th, secIdx, entries, actualCols, dirs, false)
			})
		}))
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
}

// func drawSectionCard(gtx C, th *material.Theme, secIdx int, entries []os.DirEntry, cols int, dirs *DirTree) D {
// 	radius := gtx.Dp(unit.Dp(10))
// 	cardBg := color.NRGBA{R: 35, G: 35, B: 35, A: 255}
// 	borderColor := color.NRGBA{R: 180, G: 180, B: 180, A: 150}

// 	card := func(gtx C) D {
// 		return layout.Stack{}.Layout(gtx,
// 			layout.Expanded(func(gtx C) D {
// 				rr := clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Min}, radius)
// 				paint.FillShape(gtx.Ops, cardBg, rr.Op(gtx.Ops))
// 				return D{Size: gtx.Constraints.Min}
// 			}),
// 			layout.Stacked(func(gtx C) D {
// 				// Stack resets Min to (0,0); restore Min.X so cards always span full column width.
// 				gtx.Constraints.Min.X = gtx.Constraints.Max.X
// 				gtx.Constraints.Min.Y = 0

// 				if len(entries) == 0 {
// 					return drawEmptyHeader(gtx, th, secIdx, dirs)
// 				}
// 				return layout.UniformInset(unit.Dp(cardPadDp)).Layout(gtx, func(gtx C) D {
// 					return drawSectionContent(gtx, th, secIdx, entries, cols, masonryMaxRows, dirs)
// 				})
// 			}),

// 			// 3. Pass-through middle-click layer (top)
// 			layout.Expanded(func(gtx C) D {
// 				cardIn := &dirs.cardInputs[secIdx]
// 				_, _, middleClick := cardIn.update(gtx, gtx.Constraints.Min)
// 				if middleClick {
// 					log.Println("Middle Click registered in UI.")
// 					dirs.pendingBack = &BackAction{
// 						Path: dirs.Paths[secIdx],
// 					}
// 				}
// 				defer clip.Rect{Max: gtx.Constraints.Min}.Push(gtx.Ops).Pop()
// 				defer pointer.PassOp{}.Push(gtx.Ops).Pop()
// 				event.Op(gtx.Ops, &cardIn.tag)

// 				return D{Size: gtx.Constraints.Min}
// 			}),
// 		)
// 	}

// 	if borderDp > 0 {
// 		return widget.Border{
// 			Color:        borderColor,
// 			CornerRadius: unit.Dp(secCR),
// 			Width:        unit.Dp(borderDp),
// 		}.Layout(gtx, card)
// 	}
// 	return card(gtx)
// }

func measureHeaderMetrics(gtx C, th *material.Theme) (pillH, fullHeaderH int) {
	lblGtx := gtx
	lblGtx.Constraints.Min = image.Point{}
	lblGtx.Constraints.Max = image.Pt(1<<20, 1<<20)

	macro := op.Record(gtx.Ops)
	lbl := material.Body2(th, "Ag")
	lbl.MaxLines = 1
	lblDims := lbl.Layout(lblGtx)
	macro.Stop()

	pillH = lblDims.Size.Y + gtx.Dp(unit.Dp(2))*2
	fullHeaderH = pillH + gtx.Dp(unit.Dp(headerGapDp))
	return pillH, fullHeaderH
}

func exactColumnPixelHeight(gtx C, indices []int, actualCols, pillH, fullHeaderH int, dirs *DirTree) int {
	rowH := gtx.Dp(unit.Dp(tileHDp)) + gtx.Dp(unit.Dp(tileGapDp))*2
	cardPad := gtx.Dp(unit.Dp(cardPadDp))
	secGap := gtx.Dp(unit.Dp(secGapDp))

	total := 0
	for pos, idx := range indices {
		count := 0
		if idx < len(dirs.Dirs) {
			count = len(dirs.Dirs[idx])
		}
		if pos > 0 {
			total += secGap
		}
		if count == 0 {
			total += pillH + cardPad*2
		} else {
			totalRows := (count + actualCols - 1) / actualCols
			visibleRows := min(totalRows, masonryMaxRows)
			total += fullHeaderH + visibleRows*rowH + cardPad*2
		}
	}
	return total
}

func drawPathPill(gtx C, th *material.Theme, secIdx int, textColor color.NRGBA, dirs *DirTree) D {
	in := &dirs.headerInputs[secIdx]
	padX := gtx.Dp(unit.Dp(6))
	padY := gtx.Dp(unit.Dp(2))
	radius := gtx.Dp(unit.Dp(6))

	// Measure the label within available width minus pill padding.
	lblGtx := gtx
	lblGtx.Constraints.Min = image.Point{}
	lblGtx.Constraints.Max.X = max(0, gtx.Constraints.Max.X-padX*2)

	macro := op.Record(gtx.Ops)
	lbl := material.Body2(th, dirs.Paths[secIdx])
	lbl.Color = textColor
	lbl.MaxLines = 1
	lblDims := lbl.Layout(lblGtx)
	call := macro.Stop()

	pillSize := image.Pt(lblDims.Size.X+padX*2, lblDims.Size.Y+padY*2)

	leftClick, rightClick, _ := in.update(gtx, pillSize)
	if leftClick {
		gtx.Execute(clipboard.WriteCmd{
			Type: "application/text",
			Data: io.NopCloser(strings.NewReader(dirs.Paths[secIdx])),
		})
		expiry := gtx.Now.Add(copiedFlashDuration)
		dirs.copiedUntil[secIdx] = expiry
		gtx.Execute(op.InvalidateCmd{})
		gtx.Execute(op.InvalidateCmd{At: expiry})
	} else if rightClick {
		dirs.pendingOpen = &TileAction{
			Path:  dirs.Paths[secIdx],
			IsDir: true,
		}
	}

	// Draw hit area and hover pill tightly around the measured text.
	rr := clip.UniformRRect(image.Rectangle{Max: pillSize}, radius)
	area := rr.Push(gtx.Ops)
	event.Op(gtx.Ops, &in.tag)
	if in.hovered {
		pointer.CursorPointer.Add(gtx.Ops)
		bg := color.NRGBA{R: 55, G: 55, B: 55, A: 255}
		if in.pressedBtn != 0 {
			bg = color.NRGBA{R: 40, G: 44, B: 58, A: 255}
		}
		paint.Fill(gtx.Ops, bg)
	}
	area.Pop()

	offset := op.Offset(image.Pt(padX, padY)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()

	return D{Size: image.Pt(max(pillSize.X, gtx.Constraints.Min.X), pillSize.Y)}
}

func drawSectionCard(gtx C, th *material.Theme, secIdx int, entries []os.DirEntry, cols int, dirs *DirTree, chromeless bool) D {
	radius := gtx.Dp(unit.Dp(10))
	cardBg := color.NRGBA{R: 35, G: 35, B: 35, A: 255}
	borderColor := color.NRGBA{R: 180, G: 180, B: 180, A: 150}

	card := func(gtx C) D {
		return layout.Stack{}.Layout(gtx,
			// 1. Background layer (multi-section cards only)
			layout.Expanded(func(gtx C) D {
				if !chromeless {
					rr := clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Min}, radius)
					paint.FillShape(gtx.Ops, cardBg, rr.Op(gtx.Ops))
				}
				return D{Size: gtx.Constraints.Min}
			}),

			// 2. Content layer
			// 2. Content layer
			layout.Stacked(func(gtx C) D {
				// Stack resets Min to (0,0); restore Min.X so cards always span full column width.
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				if chromeless {
					gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
				} else {
					gtx.Constraints.Min.Y = 0
				}

				if len(entries) == 0 {
					return drawEmptyHeader(gtx, th, secIdx, dirs, chromeless)
				}
				if chromeless {
					return drawSectionContent(gtx, th, secIdx, entries, cols, 0, dirs)
				}
				return layout.UniformInset(unit.Dp(cardPadDp)).Layout(gtx, func(gtx C) D {
					return drawSectionContent(gtx, th, secIdx, entries, cols, masonryMaxRows, dirs)
				})
			}),

			// 3. Pass-through back-click layer (middle-click & Mouse Back button)
			layout.Expanded(func(gtx C) D {
				cardIn := &dirs.cardInputs[secIdx]
				_, _, backClick := cardIn.update(gtx, gtx.Constraints.Min)
				if cardIn.hovered {
					dirs.activeSec = secIdx
				}
				if backClick {
					dirs.pendingBack = &BackAction{
						Path: dirs.Paths[secIdx],
					}
				}

				defer clip.Rect{Max: gtx.Constraints.Min}.Push(gtx.Ops).Pop()
				defer pointer.PassOp{}.Push(gtx.Ops).Pop()
				event.Op(gtx.Ops, &cardIn.tag)

				return D{Size: gtx.Constraints.Min}
			}),
		)
	}

	if !chromeless && borderDp > 0 {
		return widget.Border{
			Color:        borderColor,
			CornerRadius: unit.Dp(secCR),
			Width:        unit.Dp(borderDp),
		}.Layout(gtx, card)
	}
	return card(gtx)
}

func drawEmptyHeader(gtx C, th *material.Theme, secIdx int, dirs *DirTree, chromeless bool) D {
	insets := layout.Inset{
		Left:   unit.Dp(cardPadDp),
		Right:  unit.Dp(cardPadDp + 4),
		Top:    unit.Dp(cardPadDp),
		Bottom: unit.Dp(cardPadDp),
	}
	if chromeless {
		insets = layout.Inset{Right: unit.Dp(4)}
	}

	return insets.Layout(gtx, func(gtx C) D {
		gtx.Constraints.Min.Y = 0
		return layout.Flex{
			Axis: layout.Vertical,
		}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return layout.Flex{
					Axis:      layout.Horizontal,
					Alignment: layout.Middle,
				}.Layout(gtx,
					layout.Flexed(1, func(gtx C) D {
						return drawPathPill(gtx, th, secIdx, color.NRGBA{R: 120, G: 124, B: 135, A: 255}, dirs)
					}),
					layout.Rigid(func(gtx C) D {
						statusText := "Empty"
						statusColor := color.NRGBA{R: 130, G: 135, B: 150, A: 255}

						if until := dirs.copiedUntil[secIdx]; gtx.Now.Before(until) {
							statusText = "Copied"
							statusColor = color.NRGBA{R: 110, G: 215, B: 145, A: 255}
							gtx.Execute(op.InvalidateCmd{At: until})
						}

						lbl := material.Caption(th, statusText)
						lbl.Color = statusColor
						return layout.Inset{Left: unit.Dp(8)}.Layout(gtx, lbl.Layout)
					}),
				)
			}),
			layout.Rigid(func(gtx C) D {
				hint := material.Caption(th, "Middle-click, Mouse Back, or Backspace to go back")
				hint.Color = color.NRGBA{R: 130, G: 135, B: 150, A: 255}
				return layout.Inset{Top: unit.Dp(8)}.Layout(gtx, hint.Layout)
			}),
		)
	})
}

func drawSectionContent(gtx C, th *material.Theme, secIdx int, entries []os.DirEntry, cols, maxVisibleRows int, dirs *DirTree) D {
	if len(entries) == 0 {
		return drawEmptyHeader(gtx, th, secIdx, dirs, true)
	}

	// 1. Header: path on the left, item count (or temporary "Copied" badge) on the right.
	headerChild := layout.Rigid(func(gtx C) D {
		return layout.Inset{Bottom: unit.Dp(headerGapDp), Left: unit.Dp(1), Right: unit.Dp(4)}.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.Y = 0
			return layout.Flex{
				Axis:      layout.Horizontal,
				Alignment: layout.Middle,
			}.Layout(gtx,
				layout.Flexed(1, func(gtx C) D {
					return drawPathPill(gtx, th, secIdx, color.NRGBA{R: 200, G: 200, B: 200, A: 255}, dirs)
				}),
				layout.Rigid(func(gtx C) D {
					statusText := formatItemCount(len(entries))
					statusColor := color.NRGBA{R: 130, G: 135, B: 150, A: 255}

					if until := dirs.copiedUntil[secIdx]; gtx.Now.Before(until) {
						statusText = "Copied"
						statusColor = color.NRGBA{R: 110, G: 215, B: 145, A: 255}
						gtx.Execute(op.InvalidateCmd{At: until})
					}

					lbl := material.Caption(th, statusText)
					lbl.Alignment = text.Middle
					lbl.Color = statusColor
					return layout.Inset{Left: unit.Dp(8)}.Layout(gtx, lbl.Layout)
				}),
			)
		})
	})

	// 2. Scrollable tile grid (Rigid in masonry mode so the card wraps tightly; Flexed in single-folder mode).
	gridFn := func(gtx C) D {
		return tiles(gtx, th, secIdx, entries, cols, maxVisibleRows, dirs)
	}
	var gridChild layout.FlexChild
	if maxVisibleRows > 0 {
		gridChild = layout.Rigid(gridFn)
	} else {
		gridChild = layout.Flexed(1, gridFn)
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, headerChild, gridChild)
}

func formatItemCount(n int) string {
	if n == 1 {
		return "1 item"
	}
	return fmt.Sprintf("%d items", n)
}

func tiles(gtx C, th *material.Theme, secIdx int, items []os.DirEntry, cols, maxVisibleRows int, dirs *DirTree) D {
	tileH := gtx.Dp(unit.Dp(tileHDp))
	tileGap := gtx.Dp(unit.Dp(tileGapDp))
	rowH := tileH + tileGap*2
	radius := gtx.Dp(unit.Dp(8))

	cols = max(1, cols)
	totalRows := (len(items) + cols - 1) / cols
	totalContentH := totalRows * rowH

	viewportH := totalContentH
	if maxVisibleRows > 0 {
		viewportH = min(totalRows, maxVisibleRows) * rowH
	}
	if gtx.Constraints.Max.Y > 0 && viewportH > gtx.Constraints.Max.Y {
		viewportH = gtx.Constraints.Max.Y
	}

	scrollbarLane := 0
	if totalContentH > viewportH {
		scrollbarLane = gtx.Dp(unit.Dp(scrollbarLaneDp))
	}

	usableW := max(1, gtx.Constraints.Max.X-scrollbarLane)
	tileW := gtx.Dp(unit.Dp(tileWDp))
	minCellW := tileW + tileGap*2
	if len(dirs.Paths) > 1 || usableW < cols*minCellW || cols >= 3 {
		tileW = max(1, usableW/cols-tileGap*2)
	}

	list := &dirs.innerLists[secIdx]
	list.Axis = layout.Vertical

	listGtx := gtx
	listGtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, viewportH)
	listGtx.Constraints.Max = image.Pt(gtx.Constraints.Max.X, viewportH)

	return slimMaterialList(th, list).Layout(listGtx, totalRows, func(gtx C, row int) D {
		start := row * cols
		end := min(start+cols, len(items))
		rowItems := items[start:end]

		rowCells := make([]layout.FlexChild, 0, len(rowItems))
		for offset, item := range rowItems {
			entry := item
			itemIdx := start + offset
			in := &dirs.tileInputs[secIdx][itemIdx]

			rowCells = append(rowCells, layout.Rigid(func(gtx C) D {
				return layout.UniformInset(unit.Dp(tileGapDp)).Layout(gtx, func(gtx C) D {
					tileSize := image.Pt(tileW, tileH)
					gtx.Constraints = layout.Exact(tileSize)

					// Process pointer events from the previous frame.
					leftClick, rightClick, _ := in.update(gtx, tileSize)
					if leftClick {
						fullPath := filepath.Join(dirs.Paths[secIdx], entry.Name())
						gtx.Execute(clipboard.WriteCmd{
							Type: "application/text",
							Data: io.NopCloser(strings.NewReader(fullPath)),
						})
						expiry := gtx.Now.Add(copiedFlashDuration)
						dirs.copiedUntil[secIdx] = expiry
						// Redraw immediately so the already-drawn header shows "Copied",
						// and schedule one redraw at expiry to revert back to item count.
						gtx.Execute(op.InvalidateCmd{})
						gtx.Execute(op.InvalidateCmd{At: expiry})
					} else if rightClick {
						fullPath := filepath.Join(dirs.Paths[secIdx], entry.Name())
						log.Println("Sent path function: ", fullPath)
						dirs.pendingOpen = &TileAction{
							Path:  fullPath,
							IsDir: entry.IsDir(),
						}
					}

					// Choose tile fill based on hover / press state.
					bg := color.NRGBA{R: 25, G: 25, B: 25, A: 255}
					if in.hovered {
						if in.pressedBtn != 0 {
							bg = color.NRGBA{R: 75, G: 75, B: 75, A: 255}
						} else {
							bg = color.NRGBA{R: 65, G: 65, B: 65, A: 250}
						}
					}

					// Register clipped hit-test area, cursor, and background fill.
					rr := clip.UniformRRect(image.Rectangle{Max: tileSize}, radius)
					area := rr.Push(gtx.Ops)
					event.Op(gtx.Ops, &in.tag)
					if in.hovered {
						pointer.CursorPointer.Add(gtx.Ops)
					}
					paint.Fill(gtx.Ops, bg)
					area.Pop()

					// Subtle hover outline without shifting inner layout.
					if in.hovered {
						stroke := clip.Stroke{
							Path:  rr.Path(gtx.Ops),
							Width: float32(gtx.Dp(unit.Dp(1))),
						}.Op()
						paint.FillShape(gtx.Ops, color.NRGBA{R: 55, G: 55, B: 55, A: 255}, stroke)
					}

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

func slimMaterialList(th *material.Theme, list *widget.List) material.ListStyle {
	ml := material.List(th, list)
	ml.AnchorStrategy = material.Overlay
	ml.ScrollbarStyle.Indicator.MinorWidth = unit.Dp(3)
	ml.ScrollbarStyle.Indicator.CornerRadius = unit.Dp(2)
	ml.ScrollbarStyle.Indicator.Color = color.NRGBA{R: 170, G: 170, B: 170, A: 165}
	ml.ScrollbarStyle.Indicator.HoverColor = color.NRGBA{R: 200, G: 200, B: 210, A: 215}
	ml.ScrollbarStyle.Track.MajorPadding = unit.Dp(2)
	ml.ScrollbarStyle.Track.MinorPadding = unit.Dp(1)
	ml.ScrollbarStyle.Track.Color = color.NRGBA{} // transparent track
	return ml
}

func (dirs *DirTree) handleBackShortcuts(gtx C) {
	if len(dirs.Paths) == 0 || dirs.pendingBack != nil {
		return
	}

	for {
		ev, ok := gtx.Event(
			key.Filter{Name: key.NameDeleteBackward},
			key.Filter{Name: key.NameLeftArrow, Required: key.ModAlt},
		)
		if !ok {
			break
		}
		e, ok := ev.(key.Event)
		if !ok || e.State != key.Press {
			continue
		}

		targetSec := 0
		if len(dirs.Paths) > 1 {
			targetSec = dirs.activeSec
			for i := range dirs.cardInputs {
				if dirs.cardInputs[i].hovered {
					targetSec = i
					break
				}
			}
		}

		if targetSec >= 0 && targetSec < len(dirs.Paths) {
			dirs.pendingBack = &BackAction{
				Path: dirs.Paths[targetSec],
			}
			break
		}
	}
}
