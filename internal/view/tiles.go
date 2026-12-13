package view

import (
	"image"
	"path/filepath"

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

func tiles(gtx C, th *material.Theme, secIdx int, items []CompactEntry, cols, maxVisibleRows int, dirs *DirTree, chromeless bool) D {
	tileH := gtx.Dp(unit.Dp(tileHDp))
	tileGap := gtx.Dp(unit.Dp(tileGapDp))
	rowH := tileH + tileGap*2
	radius := gtx.Dp(unit.Dp(6))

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

	// Store exact layout metrics for keyboard Arrow navigation & auto-scrolling.
	dirs.secCols[secIdx] = cols
	if rowH > 0 {
		dirs.secVisRows[secIdx] = max(1, viewportH/rowH)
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

	pool := dirs.tilePools[secIdx]
	tileSize := image.Pt(tileW, tileH)
	cellW := tileW + tileGap*2
	iconSize := gtx.Dp(unit.Dp(34))
	iconX := (tileW - iconSize) / 2

	splitY := (tileH * 60) / 100
	iconY := max(0, (splitY-iconSize)/2)
	padX := gtx.Dp(unit.Dp(6))
	padBot := gtx.Dp(unit.Dp(4))
	lblY := splitY + gtx.Dp(unit.Dp(4))
	lblW := max(0, tileW-padX*2)
	lblH := max(0, tileH-lblY-padBot)
	seamH := max(1, gtx.Dp(unit.Dp(1)))
	strokeW := float32(seamH)

	lblPool := dirs.labelPools[secIdx]
	upperSize := image.Pt(tileW, splitY)
	textZoneSize := image.Pt(tileW, max(1, tileH-splitY))

	return slimMaterialList(th, list).Layout(listGtx, totalRows, func(gtx C, row int) D {
		start := row * cols
		end := min(start+cols, len(items))
		rowItems := items[start:end]

		for offset := range rowItems {
			entry := rowItems[offset]
			itemIdx := start + offset
			in := &pool[itemIdx&tilePoolMask]

			tileOff := op.Offset(image.Pt(offset*cellW+tileGap, tileGap)).Push(gtx.Ops)
			tileGtx := gtx
			tileGtx.Constraints = layout.Exact(tileSize)

			var isActive, isTextHover, isIconPressed, isTextPressed bool
			var lblIn *tileInput

			if entry.IsDir {
				lblIn = &lblPool[itemIdx&tilePoolMask]
				res := in.update(tileGtx, upperSize, itemIdx)
				lblRes := lblIn.update(tileGtx, textZoneSize, itemIdx)

				if res.entered {
					dirs.setMouseActive(tileGtx, secIdx, itemIdx, false)
				} else if lblRes.entered {
					dirs.setMouseActive(tileGtx, secIdx, itemIdx, true)
				} else {
					if res.left {
						dirs.clearMouseActive(tileGtx, secIdx, itemIdx, false)
					}
					if lblRes.left {
						dirs.clearMouseActive(tileGtx, secIdx, itemIdx, true)
					}
				}

				if res.pressed || lblRes.pressed {
					tileGtx.Execute(key.FocusCmd{Tag: &dirs.keyTag})
				}

				if lblRes.leftClick {
					dirs.copyTarget(tileGtx, secIdx, itemIdx, lblRes.mod.Contain(key.ModShift), true)
				} else if res.leftClick {
					if res.mod.Contain(key.ModShift) {
						dirs.copyTarget(tileGtx, secIdx, itemIdx, true, true)
					} else {
						dirs.pendingTraverse = &TraverseAction{
							SecIdx: secIdx,
							Path:   filepath.Join(dirs.Paths[secIdx], entry.Name),
						}
					}
				} else if res.rightClick || lblRes.rightClick {
					dirs.pendingOpen = &TileAction{
						Path:  filepath.Join(dirs.Paths[secIdx], entry.Name),
						IsDir: true,
					}
				}

				isActive = dirs.activeSec == secIdx && dirs.activeIdx == itemIdx
				isTextHover = isActive && dirs.activeText
				isIconPressed = isActive && !isTextHover && in.pressedBtn != 0 && in.pressedIdx == itemIdx
				isTextPressed = isTextHover && lblIn.pressedBtn != 0 && lblIn.pressedIdx == itemIdx

				// Outer tile fill, full-bleed docked 40% copy band, and outer border.
				fadeT := float32(0)
				bandT := float32(0)
				if isActive {
					fadeT = easeOutCubic(dirs.tileAnim.curT)
					bandT = easeOutCubic(dirs.tileAnim.bandT)
				} else if dirs.tileAnim.prevT > 0 && dirs.tileAnim.prevSec == secIdx && dirs.tileAnim.prevIdx == itemIdx {
					fadeT = easeOutCubic(dirs.tileAnim.prevT)
					if dirs.tileAnim.prevText {
						bandT = fadeT
					}
				}

				if fadeT > 0 || chromeless {
					baseBg := uiColors.CardBg
					activeBg := uiColors.TileHover
					if isIconPressed {
						activeBg = uiColors.TilePress
					} else if bandT > 0 {
						activeBg = lerpColor(uiColors.TileHover, uiColors.TileContext, bandT)
					}
					bg := lerpColor(baseBg, activeBg, fadeT)

					rr := clip.UniformRRect(image.Rectangle{Max: tileSize}, radius)
					paint.FillShape(tileGtx.Ops, bg, rr.Op(tileGtx.Ops))

					if bandT > 0 {
						targetBand := uiColors.CopyBand
						if isTextPressed {
							targetBand = uiColors.CopyBandPress
						}
						bandRR := clip.RRect{
							Rect: image.Rect(0, splitY, tileW, tileH),
							SW:   radius,
							SE:   radius,
						}
						paint.FillShape(tileGtx.Ops, lerpColor(bg, targetBand, bandT), bandRR.Op(tileGtx.Ops))

						seam := clip.Rect{
							Min: image.Pt(0, splitY),
							Max: image.Pt(tileW, splitY+seamH),
						}.Op()
						paint.FillShape(tileGtx.Ops, scaleAlpha(uiColors.CopySeam, bandT), seam)
					}

					if fadeT > 0 {
						borderTarget := lerpColor(uiColors.BorderFocus, uiColors.CopyBorder, bandT)
						stroke := clip.Stroke{Path: rr.Path(tileGtx.Ops), Width: strokeW}.Op()
						paint.FillShape(tileGtx.Ops, scaleAlpha(borderTarget, fadeT), stroke)
					}
				}

				// Upper hit zone (icon -> traverse).
				upArea := clip.Rect{Max: upperSize}.Push(tileGtx.Ops)
				event.Op(tileGtx.Ops, &in.tag)
				if isActive && !isTextHover {
					pointer.CursorPointer.Add(tileGtx.Ops)
				}
				upArea.Pop()

				// Lower hit zone (full lower band -> copy path, zero dead space).
				lowOff := op.Offset(image.Pt(0, splitY)).Push(tileGtx.Ops)
				lowArea := clip.Rect{Max: textZoneSize}.Push(tileGtx.Ops)
				event.Op(tileGtx.Ops, &lblIn.tag)
				if isTextHover {
					pointer.CursorPointer.Add(tileGtx.Ops)
				}
				lowArea.Pop()
				lowOff.Pop()
			} else {
				// File tile: single full-tile copy target.
				res := in.update(tileGtx, tileSize, itemIdx)
				if res.entered {
					dirs.setMouseActive(tileGtx, secIdx, itemIdx, false)
				} else if res.left {
					dirs.clearMouseActive(tileGtx, secIdx, itemIdx, false)
				}
				if res.pressed {
					tileGtx.Execute(key.FocusCmd{Tag: &dirs.keyTag})
				}
				if res.leftClick {
					dirs.copyTarget(tileGtx, secIdx, itemIdx, res.mod.Contain(key.ModShift), true)
				} else if res.rightClick {
					dirs.pendingOpen = &TileAction{
						Path:  filepath.Join(dirs.Paths[secIdx], entry.Name),
						IsDir: false,
					}
				}

				isActive = dirs.activeSec == secIdx && dirs.activeIdx == itemIdx
				isIconPressed = isActive && in.pressedBtn != 0 && in.pressedIdx == itemIdx

				fadeT := float32(0)
				if isActive {
					fadeT = easeOutCubic(dirs.tileAnim.curT)
				} else if dirs.tileAnim.prevT > 0 && dirs.tileAnim.prevSec == secIdx && dirs.tileAnim.prevIdx == itemIdx {
					fadeT = easeOutCubic(dirs.tileAnim.prevT)
				}

				if fadeT > 0 || chromeless {
					targetBg := uiColors.CopyFileHover
					if isIconPressed {
						targetBg = uiColors.CopyFilePress
					}
					bg := lerpColor(uiColors.CardBg, targetBg, fadeT)

					rr := clip.UniformRRect(image.Rectangle{Max: tileSize}, radius)
					area := rr.Push(tileGtx.Ops)
					event.Op(tileGtx.Ops, &in.tag)
					if isActive {
						pointer.CursorPointer.Add(tileGtx.Ops)
					}
					paint.Fill(tileGtx.Ops, bg)
					area.Pop()

					if fadeT > 0 {
						stroke := clip.Stroke{Path: rr.Path(tileGtx.Ops), Width: strokeW}.Op()
						paint.FillShape(tileGtx.Ops, scaleAlpha(uiColors.CopyFileBorder, fadeT), stroke)
					}
				} else {
					area := clip.Rect{Max: tileSize}.Push(tileGtx.Ops)
					event.Op(tileGtx.Ops, &in.tag)
					area.Pop()
				}
			}

			icon := dirs.fileIcon
			if entry.IsDir {
				icon = dirs.folderIcon
			}

			iconOff := op.Offset(image.Pt(iconX, iconY)).Push(tileGtx.Ops)
			iconGtx := tileGtx
			iconGtx.Constraints = layout.Exact(image.Pt(iconSize, iconSize))
			widget.Image{Src: icon, Fit: widget.Contain}.Layout(iconGtx)
			iconOff.Pop()

			lblOff := op.Offset(image.Pt(padX, lblY)).Push(tileGtx.Ops)
			lblGtx := tileGtx
			lblGtx.Constraints = layout.Constraints{
				Min: image.Pt(lblW, 0),
				Max: image.Pt(lblW, lblH),
			}
			lbl := material.Body2(th, entry.Name)
			lbl.TextSize = unit.Sp(12)
			if isTextHover {
				lbl.Color = uiColors.TextBright
			} else {
				lbl.Color = uiColors.TextPrimary
			}
			lbl.Alignment = text.Middle
			lbl.MaxLines = 2
			lbl.Layout(lblGtx)
			lblOff.Pop()

			tileOff.Pop()
		}

		return D{Size: image.Pt(max(len(rowItems)*cellW, gtx.Constraints.Min.X), rowH)}
	})
}
