package view

import (
	"image/color"
	"time"

	"gioui.org/op"
)

const (
	tileFadeInDur  = 85 * time.Millisecond
	tileFadeOutDur = 110 * time.Millisecond
	bandFadeDur    = 90 * time.Millisecond
)

// CanvasBg is exported so handlers.Overlay uses the exact same backdrop color.
var CanvasBg = color.NRGBA{R: 19, G: 20, B: 23, A: 255}

var uiColors = struct {
	// Surfaces & borders
	CardBg           color.NRGBA
	CardBorderActive color.NRGBA
	TileHover        color.NRGBA
	TilePress        color.NRGBA
	TileContext      color.NRGBA
	BorderSubtle     color.NRGBA
	BorderFocus      color.NRGBA

	// Text hierarchy
	TextPrimary   color.NRGBA
	TextSecondary color.NRGBA
	TextMuted     color.NRGBA
	TextBright    color.NRGBA

	// Semantic: Copy Intent (Ice Blue)
	CopyBand       color.NRGBA
	CopyBandPress  color.NRGBA
	CopySeam       color.NRGBA
	CopyBorder     color.NRGBA
	CopyFileHover  color.NRGBA
	CopyFilePress  color.NRGBA
	CopyFileBorder color.NRGBA
	CopyPillText   color.NRGBA
	CopyPillBg     color.NRGBA

	// Semantic: Confirmed (Mint Green)
	CopiedText color.NRGBA
	CopiedBg   color.NRGBA

	// Semantic: Type-Ahead (Violet match / Coral miss)
	QueryMatchBg   color.NRGBA
	QueryMatchText color.NRGBA
	QueryMissBg    color.NRGBA
	QueryMissText  color.NRGBA

	// Scrollbars
	ScrollThumb      color.NRGBA
	ScrollThumbHover color.NRGBA
}{
	CardBg:           color.NRGBA{R: 28, G: 30, B: 35, A: 255},
	CardBorderActive: color.NRGBA{R: 52, G: 56, B: 66, A: 255},
	TileHover:        color.NRGBA{R: 42, G: 45, B: 53, A: 255},
	TilePress:        color.NRGBA{R: 54, G: 58, B: 68, A: 255},
	TileContext:      color.NRGBA{R: 35, G: 38, B: 45, A: 255},
	BorderSubtle:     color.NRGBA{R: 56, G: 61, B: 74, A: 255},
	BorderFocus:      color.NRGBA{R: 98, G: 106, B: 124, A: 255},

	TextPrimary:   color.NRGBA{R: 234, G: 237, B: 242, A: 255},
	TextSecondary: color.NRGBA{R: 162, G: 168, B: 182, A: 255},
	TextMuted:     color.NRGBA{R: 110, G: 116, B: 130, A: 255},
	TextBright:    color.NRGBA{R: 246, G: 248, B: 252, A: 255},

	CopyBand:       color.NRGBA{R: 36, G: 52, B: 74, A: 255},
	CopyBandPress:  color.NRGBA{R: 28, G: 42, B: 62, A: 255},
	CopySeam:       color.NRGBA{R: 82, G: 136, B: 212, A: 255},
	CopyBorder:     color.NRGBA{R: 68, G: 108, B: 164, A: 255},
	CopyFileHover:  color.NRGBA{R: 33, G: 44, B: 59, A: 255},
	CopyFilePress:  color.NRGBA{R: 26, G: 36, B: 50, A: 255},
	CopyFileBorder: color.NRGBA{R: 69, G: 104, B: 153, A: 255},
	CopyPillText:   color.NRGBA{R: 152, G: 198, B: 255, A: 255},
	CopyPillBg:     color.NRGBA{R: 31, G: 45, B: 64, A: 255},

	CopiedText: color.NRGBA{R: 108, G: 224, B: 152, A: 255},
	CopiedBg:   color.NRGBA{R: 26, G: 52, B: 39, A: 255},

	QueryMatchBg:   color.NRGBA{R: 48, G: 40, B: 72, A: 255},
	QueryMatchText: color.NRGBA{R: 206, G: 190, B: 255, A: 255},
	QueryMissBg:    color.NRGBA{R: 66, G: 34, B: 39, A: 255},
	QueryMissText:  color.NRGBA{R: 244, G: 146, B: 154, A: 255},

	ScrollThumb:      color.NRGBA{R: 110, G: 116, B: 130, A: 145},
	ScrollThumbHover: color.NRGBA{R: 162, G: 168, B: 182, A: 215},
}

// tileAnim tracks O(1) color transitions for only the active tile, the previous
// fading tile, and the 40% folder copy band.
type tileAnim struct {
	curSec   int
	curIdx   int
	curT     float32
	bandT    float32
	prevSec  int
	prevIdx  int
	prevText bool
	prevT    float32
	lastTime time.Time
}

func (a *tileAnim) reset() {
	a.curIdx = selNone
	a.curT = 0
	a.bandT = 0
	a.prevIdx = selNone
	a.prevT = 0
	a.lastTime = time.Time{}
}

func (a *tileAnim) step(gtx C, sec, idx int, isText bool) {
	now := gtx.Now

	if sec != a.curSec || idx != a.curIdx {
		if a.curIdx != selNone && a.curT > 0.05 {
			a.prevSec = a.curSec
			a.prevIdx = a.curIdx
			a.prevText = a.bandT > 0.5
			a.prevT = a.curT
		}
		a.curSec = sec
		a.curIdx = idx
		if idx != selNone {
			a.curT = 0.30 // Instant visual response on frame 1.
			if isText {
				a.bandT = 0.30
			} else {
				a.bandT = 0
			}
		} else {
			a.curT = 0
			a.bandT = 0
		}
		a.lastTime = now
	}

	dt := time.Duration(0)
	if !a.lastTime.IsZero() && now.After(a.lastTime) {
		dt = now.Sub(a.lastTime)
	}
	a.lastTime = now

	active := false

	if a.curIdx != selNone && a.curT < 1 {
		if dt > 0 {
			a.curT = min(1, a.curT+float32(dt)/float32(tileFadeInDur))
		}
		if a.curT < 1 {
			active = true
		}
	}

	if a.prevT > 0 {
		if dt > 0 {
			a.prevT = max(0, a.prevT-float32(dt)/float32(tileFadeOutDur))
		}
		if a.prevT > 0 {
			active = true
		} else {
			a.prevIdx = selNone
		}
	}

	targetBand := float32(0)
	if a.curIdx >= 0 && isText {
		targetBand = 1
	}
	if a.bandT != targetBand {
		if dt > 0 {
			delta := float32(dt) / float32(bandFadeDur)
			if targetBand > a.bandT {
				a.bandT = min(1, a.bandT+delta)
			} else {
				a.bandT = max(0, a.bandT-delta)
			}
		}
		if a.bandT != targetBand {
			active = true
		}
	}

	if active {
		gtx.Execute(op.InvalidateCmd{})
	}
}

func lerpColor(a, b color.NRGBA, t float32) color.NRGBA {
	if t <= 0 {
		return a
	}
	if t >= 1 {
		return b
	}
	return color.NRGBA{
		R: uint8(float32(a.R) + (float32(b.R)-float32(a.R))*t),
		G: uint8(float32(a.G) + (float32(b.G)-float32(a.G))*t),
		B: uint8(float32(a.B) + (float32(b.B)-float32(a.B))*t),
		A: uint8(float32(a.A) + (float32(b.A)-float32(a.A))*t),
	}
}
