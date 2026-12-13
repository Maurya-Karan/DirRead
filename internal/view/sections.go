package view

import (
	"image"
	"image/color"
	"time"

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

func drawSectionCard(gtx C, th *material.Theme, secIdx int, entries []CompactEntry, cols int, dirs *DirTree, chromeless bool) D {
	radius := gtx.Dp(unit.Dp(10))
	cardBg := uiColors.CardBg
	borderColor := color.NRGBA{R: 180, G: 180, B: 180, A: 150}

	card := func(gtx C) D {
		return layout.Stack{}.Layout(gtx,
			// 1. Background layer (multi-section cards only)
			layout.Expanded(func(gtx C) D {
				if !chromeless {
					rr := clip.UniformRRect(image.Rectangle{Max: gtx.Constraints.Min}, radius)
					paint.FillShape(gtx.Ops, cardBg, rr.Op(gtx.Ops))
					if dirs.activeSec == secIdx && len(dirs.Paths) > 1 {
						stroke := clip.Stroke{Path: rr.Path(gtx.Ops), Width: float32(max(1, gtx.Dp(unit.Dp(1))))}.Op()
						paint.FillShape(gtx.Ops, uiColors.CardBorderActive, stroke)
					}
				}
				return D{Size: gtx.Constraints.Min}
			}),

			// 2. Content layer
			layout.Stacked(func(gtx C) D {
				gtx.Constraints.Min.X = gtx.Constraints.Max.X
				if chromeless {
					gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
				} else {
					gtx.Constraints.Min.Y = 0
				}

				if len(entries) == 0 {
					dims := drawEmptyHeader(gtx, th, secIdx, dirs, chromeless)
					if chromeless {
						dims.Size.Y = max(dims.Size.Y, gtx.Constraints.Max.Y)
					}
					return dims
				}
				if chromeless {
					return drawSectionContent(gtx, th, secIdx, entries, cols, 0, dirs, true)
				}
				return layout.UniformInset(unit.Dp(cardPadDp)).Layout(gtx, func(gtx C) D {
					return drawSectionContent(gtx, th, secIdx, entries, cols, masonryMaxRows, dirs, false)
				})
			}),

			// 3. Pass-through layer (middle-click, Mouse Back/Forward, section hover)
			layout.Expanded(func(gtx C) D {
				cardIn := &dirs.cardInputs[secIdx]
				res := cardIn.update(gtx, gtx.Constraints.Min, secIdx)
				if res.entered && dirs.activeSec != secIdx {
					dirs.setMouseActive(gtx, secIdx, selNone, false)
				}
				if res.backClick {
					dirs.kbdNav = false
					dirs.activeText = false
					dirs.pendingBack = &BackAction{SecIdx: secIdx, Path: dirs.Paths[secIdx]}
				} else if res.forwardClick {
					dirs.kbdNav = false
					dirs.activeText = false
					dirs.pendingForward = &ForwardAction{SecIdx: secIdx, Path: dirs.Paths[secIdx]}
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

func drawSectionHeader(gtx C, th *material.Theme, secIdx int, countText string, pathColor color.NRGBA, dirs *DirTree) D {
	var wantVisible bool
	var hintText string
	var hintColor, hintBg color.NRGBA
	var hideDelay time.Duration

	if until := dirs.copiedUntil[secIdx]; gtx.Now.Before(until) {
		wantVisible = true
		if dirs.copiedLabel[secIdx] != "" {
			hintText = dirs.copiedLabel[secIdx]
		} else {
			hintText = "Copied"
		}
		hintColor = uiColors.CopiedText
		hintBg = uiColors.CopiedBg
		gtx.Execute(op.InvalidateCmd{At: until})
	} else if !dirs.kbdNav && dirs.activeSec == secIdx && dirs.activeText {
		wantVisible = true
		hintText = "Copy path"
		hintColor = uiColors.CopyPillText
		hintBg = uiColors.CopyPillBg
		hideDelay = statusHideDelay
	}

	anim := &dirs.statusAnims[secIdx]
	animT, showPill := anim.update(gtx, wantVisible, hintText, hintColor, hintBg, hideDelay)

	rightGroup := func(gtx C) D {
		countWidget := func(gtx C) D {
			lbl := material.Caption(th, countText)
			lbl.Alignment = text.Middle
			lbl.Color = uiColors.TextMuted
			lbl.MaxLines = 1
			return layout.Inset{Left: unit.Dp(8)}.Layout(gtx, lbl.Layout)
		}

		if !showPill {
			return countWidget(gtx)
		}

		return layout.Flex{
			Axis:      layout.Horizontal,
			Alignment: layout.Middle,
		}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Left: unit.Dp(8)}.Layout(gtx, func(gtx C) D {
					return drawStatusPill(gtx, th, anim.label, anim.textCol, anim.bgCol, animT)
				})
			}),
			layout.Rigid(countWidget),
		)
	}

	showQuery := dirs.typeAheadSec == secIdx && dirs.typeAhead != "" && gtx.Now.Before(dirs.typeAheadUntil)
	if showQuery {
		gtx.Execute(op.InvalidateCmd{At: dirs.typeAheadUntil})
		return layout.Flex{
			Axis:      layout.Horizontal,
			Alignment: layout.Middle,
		}.Layout(gtx,
			layout.Flexed(1, func(gtx C) D {
				return drawPathPill(gtx, th, secIdx, pathColor, dirs)
			}),
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Left: unit.Dp(6), Right: unit.Dp(6)}.Layout(gtx, func(gtx C) D {
					return drawTypeAheadPill(gtx, th, dirs.typeAhead, dirs.typeAheadMatched)
				})
			}),
			layout.Flexed(1, func(gtx C) D {
				return layout.E.Layout(gtx, rightGroup)
			}),
		)
	}

	return layout.Flex{
		Axis:      layout.Horizontal,
		Alignment: layout.Middle,
	}.Layout(gtx,
		layout.Flexed(1, func(gtx C) D {
			return drawPathPill(gtx, th, secIdx, pathColor, dirs)
		}),
		layout.Rigid(rightGroup),
	)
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
				return drawSectionHeader(gtx, th, secIdx, "Empty", uiColors.TextMuted, dirs)
			}),
			layout.Rigid(func(gtx C) D {
				hint := material.Caption(th, "You might've entered the wrong folder name.")
				hint.Color = uiColors.TextMuted
				return layout.Inset{Top: unit.Dp(8)}.Layout(gtx, hint.Layout)
			}),
		)
	})
}

func drawPathPill(gtx C, th *material.Theme, secIdx int, textColor color.NRGBA, dirs *DirTree) D {
	in := &dirs.headerInputs[secIdx]
	padX := gtx.Dp(unit.Dp(6))
	padY := gtx.Dp(unit.Dp(2))
	radius := gtx.Dp(unit.Dp(6))

	lblGtx := gtx
	lblGtx.Constraints.Min = image.Point{}
	lblGtx.Constraints.Max.X = max(0, gtx.Constraints.Max.X-padX*2)

	macro := op.Record(gtx.Ops)
	lbl := material.Body2(th, dirs.displayNames[secIdx])
	lbl.Color = textColor
	lbl.MaxLines = 1
	lblDims := lbl.Layout(lblGtx)
	call := macro.Stop()

	pillSize := image.Pt(lblDims.Size.X+padX*2, lblDims.Size.Y+padY*2)

	res := in.update(gtx, pillSize, selHeader)
	if res.entered {
		dirs.setMouseActive(gtx, secIdx, selHeader, false)
	} else if res.left {
		dirs.clearMouseActive(gtx, secIdx, selHeader, false)
	}
	if res.pressed {
		gtx.Execute(key.FocusCmd{Tag: &dirs.keyTag})
	}
	if res.leftClick {
		dirs.copyTarget(gtx, secIdx, selHeader, res.mod.Contain(key.ModShift), true)
	} else if res.rightClick {
		dirs.pendingOpen = &TileAction{
			Path:  dirs.Paths[secIdx],
			IsDir: true,
		}
	}

	isActive := dirs.activeSec == secIdx && dirs.activeIdx == selHeader
	rr := clip.UniformRRect(image.Rectangle{Max: pillSize}, radius)
	area := rr.Push(gtx.Ops)
	event.Op(gtx.Ops, &in.tag)
	t := float32(0)
	if isActive {
		t = easeOutCubic(dirs.tileAnim.curT)
	} else if dirs.tileAnim.prevT > 0 && dirs.tileAnim.prevSec == secIdx && dirs.tileAnim.prevIdx == selHeader {
		t = easeOutCubic(dirs.tileAnim.prevT)
	}
	if t > 0 {
		if isActive {
			pointer.CursorPointer.Add(gtx.Ops)
		}
		targetBg := uiColors.TileHover
		if isActive && in.pressedBtn != 0 {
			targetBg = uiColors.TilePress
		}
		paint.Fill(gtx.Ops, scaleAlpha(targetBg, t))
	}
	area.Pop()

	offset := op.Offset(image.Pt(padX, padY)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()

	return D{Size: image.Pt(max(pillSize.X, gtx.Constraints.Min.X), pillSize.Y)}
}

func drawTypeAheadPill(gtx C, th *material.Theme, query string, matched bool) D {
	padX := gtx.Dp(unit.Dp(8))
	padY := gtx.Dp(unit.Dp(2))
	radius := gtx.Dp(unit.Dp(6))

	pillBg, pillTxt := uiColors.QueryMatchBg, uiColors.QueryMatchText

	if !matched {
		pillBg, pillTxt = uiColors.QueryMissBg, uiColors.QueryMissText
	}
	lblGtx := gtx
	lblGtx.Constraints.Min = image.Point{}
	lblGtx.Constraints.Max.X = max(0, gtx.Constraints.Max.X-padX*2)

	macro := op.Record(gtx.Ops)
	lbl := material.Body2(th, query)
	lbl.Color = pillTxt
	lbl.MaxLines = 1
	lblDims := lbl.Layout(lblGtx)
	call := macro.Stop()

	pillSize := image.Pt(lblDims.Size.X+padX*2, lblDims.Size.Y+padY*2)
	rr := clip.UniformRRect(image.Rectangle{Max: pillSize}, radius)
	paint.FillShape(gtx.Ops, pillBg, rr.Op(gtx.Ops))

	offset := op.Offset(image.Pt(padX, padY)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	offset.Pop()

	return D{Size: pillSize}
}

func drawStatusPill(gtx C, th *material.Theme, label string, textCol, bgCol color.NRGBA, animT float32) D {
	padX := gtx.Dp(unit.Dp(6))
	padY := gtx.Dp(unit.Dp(2))
	radius := gtx.Dp(unit.Dp(6))

	lblGtx := gtx
	lblGtx.Constraints.Min = image.Point{}
	lblGtx.Constraints.Max.X = max(0, gtx.Constraints.Max.X-padX*2)

	macro := op.Record(gtx.Ops)
	lbl := material.Caption(th, label)
	lbl.Color = scaleAlpha(textCol, animT)
	lbl.MaxLines = 1
	lblDims := lbl.Layout(lblGtx)
	call := macro.Stop()

	pillSize := image.Pt(lblDims.Size.X+padX*2, lblDims.Size.Y+padY*2)

	if bgCol.A > 0 {
		rr := clip.UniformRRect(image.Rectangle{Max: pillSize}, radius)
		paint.FillShape(gtx.Ops, scaleAlpha(bgCol, animT), rr.Op(gtx.Ops))
	}

	off := op.Offset(image.Pt(padX, padY)).Push(gtx.Ops)
	call.Add(gtx.Ops)
	off.Pop()

	return D{Size: pillSize}
}

func drawSectionContent(gtx C, th *material.Theme, secIdx int, entries []CompactEntry, cols, maxVisibleRows int, dirs *DirTree, chromeless bool) D {
	if len(entries) == 0 {
		return drawEmptyHeader(gtx, th, secIdx, dirs, chromeless)
	}

	headerChild := layout.Rigid(func(gtx C) D {
		return layout.Inset{Bottom: unit.Dp(headerGapDp), Left: unit.Dp(1), Right: unit.Dp(4)}.Layout(gtx, func(gtx C) D {
			gtx.Constraints.Min.Y = 0
			return drawSectionHeader(gtx, th, secIdx, dirs.countLabels[secIdx], color.NRGBA{R: 200, G: 200, B: 200, A: 255}, dirs)
		})
	})

	gridFn := func(gtx C) D {
		return tiles(gtx, th, secIdx, entries, cols, maxVisibleRows, dirs, chromeless)
	}
	var gridChild layout.FlexChild
	if maxVisibleRows > 0 {
		gridChild = layout.Rigid(gridFn)
	} else {
		gridChild = layout.Flexed(1, gridFn)
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, headerChild, gridChild)
}
