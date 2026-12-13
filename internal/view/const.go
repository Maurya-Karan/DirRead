package view

import "time"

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
	masonryCols     = 4 // Change to 3, 4, 5, or 6 freely
	masonryMaxRows  = 4
	secCR           = 2
	minWinWDp       = 300
	maxWinWDp       = 1600
	minWinHDp       = 100
	maxWinHDp       = 720

	selNone   = -2
	selHeader = -1

	tilePoolMax  = 1024 // Must be a power of two; exceeds visible tiles even on 4K displays.
	tilePoolMask = tilePoolMax - 1

	copiedFlashDuration = 1200 * time.Millisecond
	statusHideDelay     = 250 * time.Millisecond
	statusFadeIn        = 110 * time.Millisecond
	statusFadeOut       = 140 * time.Millisecond
	typeAheadDuration   = 800 * time.Millisecond
)
