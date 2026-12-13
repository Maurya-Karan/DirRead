package view

import (
	"dirread/internal/view/assets"
	_ "embed"
	"fmt"
	"image"
	"image/color"
	"io"
	"math"
	"path/filepath"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"gioui.org/io/clipboard"
	"gioui.org/io/event"
	"gioui.org/io/key"
	"gioui.org/io/pointer"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/paint"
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

type CompactEntry struct {
	Name  string
	IsDir bool
}

// TileAction represents a deferred OS external open action.
type TileAction struct {
	Path  string
	IsDir bool
}

// TraverseAction represents an in-overlay drill-down into a folder.
type TraverseAction struct {
	SecIdx int
	Path   string
}

type BackAction struct {
	SecIdx int
	Path   string
}

type ForwardAction struct {
	SecIdx int
	Path   string
}

type tileInput struct {
	tag        int
	pressedBtn pointer.Buttons
	pressedMod key.Modifiers
	pressedIdx int
	filter     [1]event.Filter
}

type pointerResult struct {
	entered      bool
	left         bool
	pressed      bool
	leftClick    bool
	rightClick   bool
	backClick    bool
	forwardClick bool
	mod          key.Modifiers
}

func (t *tileInput) update(gtx C, size image.Point, itemIdx int) (res pointerResult) {
	if t.filter[0] == nil {
		t.filter[0] = pointer.Filter{
			Target: &t.tag,
			Kinds:  pointer.Enter | pointer.Leave | pointer.Press | pointer.Release | pointer.Cancel,
		}
	}
	for {
		ev, ok := gtx.Event(t.filter[:]...)
		if !ok {
			break
		}
		e, ok := ev.(pointer.Event)
		if !ok {
			continue
		}

		switch e.Kind {
		case pointer.Enter:
			res.entered = true
		case pointer.Leave:
			res.left = true
		case pointer.Cancel:
			t.pressedBtn = 0
		case pointer.Press:
			res.pressed = true
			t.pressedIdx = itemIdx
			t.pressedMod = e.Modifiers
			switch {
			case e.Buttons.Contain(pointer.ButtonPrimary):
				t.pressedBtn = pointer.ButtonPrimary
			case e.Buttons.Contain(pointer.ButtonSecondary):
				t.pressedBtn = pointer.ButtonSecondary
			case e.Buttons.Contain(pointer.ButtonTertiary):
				t.pressedBtn = pointer.ButtonTertiary
			case e.Buttons.Contain(pointer.ButtonQuaternary):
				t.pressedBtn = pointer.ButtonQuaternary
			case e.Buttons.Contain(pointer.ButtonQuinary):
				t.pressedBtn = pointer.ButtonQuinary
			}
		case pointer.Release:
			inside := e.Position.X >= 0 && e.Position.Y >= 0 &&
				e.Position.X < float32(size.X) && e.Position.Y < float32(size.Y)
			if inside && t.pressedIdx == itemIdx {
				res.mod = t.pressedMod | e.Modifiers
				switch t.pressedBtn {
				case pointer.ButtonPrimary:
					res.leftClick = true
				case pointer.ButtonSecondary:
					res.rightClick = true
				case pointer.ButtonTertiary, pointer.ButtonQuaternary:
					res.backClick = true
				case pointer.ButtonQuinary:
					res.forwardClick = true
				}
			}
			t.pressedBtn = 0
		}
	}
	return res
}

type statusAnim struct {
	label     string
	textCol   color.NRGBA
	bgCol     color.NRGBA
	alpha     float32
	lastFrame time.Time
	holdUntil time.Time
	hideDelay time.Duration
	visible   bool
}

func (a *statusAnim) update(gtx C, wantVisible bool, label string, textCol, bgCol color.NRGBA, hideDelay time.Duration) (float32, bool) {
	if wantVisible {
		a.label = label
		a.textCol = textCol
		a.bgCol = bgCol
		a.hideDelay = hideDelay
		a.holdUntil = time.Time{}

		if !a.visible {
			a.visible = true
			a.lastFrame = gtx.Now
		}
		if a.alpha < 1 {
			if dt := gtx.Now.Sub(a.lastFrame); dt > 0 {
				a.alpha = min(1, a.alpha+float32(dt)/float32(statusFadeIn))
				a.lastFrame = gtx.Now
			}
			if a.alpha < 1 {
				gtx.Execute(op.InvalidateCmd{})
			}
		}
		if a.alpha <= 0 {
			return 0, false
		}
		return easeOutCubic(a.alpha), true
	}

	if !a.visible && a.alpha <= 0 {
		return 0, false
	}

	if a.visible {
		a.visible = false
		if a.hideDelay > 0 && a.alpha >= 0.5 {
			a.holdUntil = gtx.Now.Add(a.hideDelay)
			gtx.Execute(op.InvalidateCmd{At: a.holdUntil})
			return easeOutCubic(a.alpha), true
		}
		a.lastFrame = gtx.Now
	}

	// Hold steady during the grace window without rendering intermediate frames.
	if !a.holdUntil.IsZero() {
		if gtx.Now.Before(a.holdUntil) {
			gtx.Execute(op.InvalidateCmd{At: a.holdUntil})
			return easeOutCubic(a.alpha), true
		}
		a.holdUntil = time.Time{}
		a.lastFrame = gtx.Now
	}

	if dt := gtx.Now.Sub(a.lastFrame); dt > 0 {
		a.alpha -= float32(dt) / float32(statusFadeOut)
		a.lastFrame = gtx.Now
	}
	if a.alpha <= 0 {
		a.alpha = 0
		a.label = ""
		return 0, false
	}

	gtx.Execute(op.InvalidateCmd{})
	return easeOutCubic(a.alpha), true
}

func easeOutCubic(t float32) float32 {
	inv := 1 - t
	return 1 - inv*inv*inv
}

func scaleAlpha(c color.NRGBA, t float32) color.NRGBA {
	c.A = uint8(float32(c.A) * t)
	return c
}

type DirTree struct {
	Paths []string
	Dirs  [][]CompactEntry

	// Deferred callbacks invoked safely after layout finishes.
	OnOpen     func(path string, isDir bool) // Right-click / Shift+Enter -> OS external open
	OnTraverse func(secIdx int, path string) // Left-click folder / Enter folder -> in-overlay navigation
	OnBack     func(secIdx int, path string) // Middle-click / Mouse Back / Backspace -> parent folder
	OnForward  func(secIdx int, path string) // Mouse Forward / Shift+Backspace -> forward history
	OnClose    func()                        // Esc -> dismiss overlay

	folderIcon   paint.ImageOp
	fileIcon     paint.ImageOp
	imagesLoaded bool

	canvasList   widget.List
	innerLists   []widget.List
	tilePools    [][]tileInput
	labelPools   [][]tileInput
	headerInputs []tileInput
	cardInputs   []tileInput

	copiedUntil []time.Time
	copiedLabel []string

	// status and animation
	statusAnims []statusAnim

	// Unified hover + keyboard selection (-1 = section header pill, 0..N-1 = tile).
	activeSec    int
	activeIdx    int
	activeText   bool
	kbdNav       bool
	secCols      []int
	secVisRows   []int
	keyTag       int
	keyFocusInit bool

	// Type-ahead jump state.
	typeAhead        string
	typeAheadSec     int
	typeAheadUntil   time.Time
	typeAheadMatched bool
	tileAnim         tileAnim

	pendingOpen     *TileAction
	pendingTraverse *TraverseAction
	pendingBack     *BackAction
	pendingForward  *ForwardAction
	pendingClose    bool

	// Cached layout metrics & scratch buffer to avoid per-frame allocations.
	cachedPxPerDp float32
	cachedPillH   int
	cachedHeaderH int

	keyFilters   []event.Filter
	displayNames []string
	countLabels  []string
	synced       bool

	// Cached 2-column masonry assignment.
	colIndices      [2][]int
	masonryColsUsed int
	masonryCached   bool
}

func (dirs *DirTree) setMouseActive(gtx C, secIdx, itemIdx int, isText bool) {
	prevSec, prevIdx, prevText := dirs.activeSec, dirs.activeIdx, dirs.activeText
	dirs.kbdNav = false
	dirs.activeSec = secIdx
	dirs.activeIdx = itemIdx
	dirs.activeText = isText
	// Repaint once if another tile needs clearing or header status switches to/from "Copy path".
	if prevSec != secIdx || prevIdx != itemIdx || prevText != isText {
		gtx.Execute(op.InvalidateCmd{})
	}
}

func (dirs *DirTree) clearMouseActive(gtx C, secIdx, itemIdx int, wasText bool) {

	if !dirs.kbdNav && dirs.activeSec == secIdx && dirs.activeIdx == itemIdx && dirs.activeText == wasText {
		dirs.activeIdx = selNone
		dirs.activeText = false
		gtx.Execute(op.InvalidateCmd{})
	}

}

// ResetSectionSelection updates the active item and scroll position after
// navigating into or out of a directory. Pass selectName to restore focus on
// the folder you just stepped back from, or "" to focus the first item.
func (dirs *DirTree) ResetSectionSelection(secIdx int, selectName string) {
	dirs.activeText = false
	if secIdx < 0 || secIdx >= len(dirs.Paths) {
		return
	}
	dirs.activeSec = secIdx
	dirs.typeAhead = ""
	dirs.masonryCached = false
	dirs.tileAnim.reset()
	dirs.refreshSectionState(secIdx)

	if !dirs.kbdNav {
		dirs.activeIdx = selNone
		if secIdx < len(dirs.innerLists) {
			dirs.innerLists[secIdx].ScrollTo(0)
		}
		return
	}

	var entries []CompactEntry
	if secIdx < len(dirs.Dirs) {
		entries = dirs.Dirs[secIdx]
	}
	if len(entries) == 0 {
		dirs.activeIdx = selHeader
		if secIdx < len(dirs.innerLists) {
			dirs.innerLists[secIdx].ScrollTo(0)
		}
		return
	}

	target := 0
	if selectName != "" {
		for i, e := range entries {
			if strings.EqualFold(e.Name, selectName) {
				target = i
				break
			}
		}
	}
	dirs.activeIdx = target
	dirs.ensureActiveVisible()
}

func (dirs *DirTree) refreshSectionState(secIdx int) {
	if secIdx < 0 || secIdx >= len(dirs.Paths) {
		return
	}
	itemCount := dirs.sectionItemCount(secIdx)
	need := min(itemCount, tilePoolMax)
	if len(dirs.tilePools[secIdx]) < need {
		// Reallocate fresh slice so cached &t.tag pointers in filter[0] never point to old backing memory.
		dirs.tilePools[secIdx] = make([]tileInput, need)
	}
	if len(dirs.labelPools[secIdx]) < need {
		dirs.labelPools[secIdx] = make([]tileInput, need)
	}
	dirs.displayNames[secIdx] = displayFolderName(dirs.Paths[secIdx])
	dirs.countLabels[secIdx] = formatItemCount(itemCount)
}

func (dirs *DirTree) syncState() {
	n := len(dirs.Paths)
	if dirs.synced && len(dirs.innerLists) == n {
		return
	}

	if len(dirs.innerLists) < n {
		dirs.innerLists = append(dirs.innerLists, make([]widget.List, n-len(dirs.innerLists))...)
	}
	if len(dirs.copiedUntil) < n {
		dirs.copiedUntil = append(dirs.copiedUntil, make([]time.Time, n-len(dirs.copiedUntil))...)
	}
	if len(dirs.copiedLabel) < n {
		dirs.copiedLabel = append(dirs.copiedLabel, make([]string, n-len(dirs.copiedLabel))...)
	}
	if len(dirs.statusAnims) < n {
		dirs.statusAnims = append(dirs.statusAnims, make([]statusAnim, n-len(dirs.statusAnims))...)
	}
	if len(dirs.headerInputs) < n {
		dirs.headerInputs = make([]tileInput, n)
	}
	if len(dirs.cardInputs) < n {
		dirs.cardInputs = make([]tileInput, n)
	}
	if len(dirs.tilePools) < n {
		dirs.tilePools = append(dirs.tilePools, make([][]tileInput, n-len(dirs.tilePools))...)
	}
	if len(dirs.labelPools) < n {
		dirs.labelPools = append(dirs.labelPools, make([][]tileInput, n-len(dirs.labelPools))...)
	}
	if len(dirs.secCols) < n {
		dirs.secCols = append(dirs.secCols, make([]int, n-len(dirs.secCols))...)
	}
	if len(dirs.secVisRows) < n {
		dirs.secVisRows = append(dirs.secVisRows, make([]int, n-len(dirs.secVisRows))...)
	}
	if len(dirs.displayNames) < n {
		dirs.displayNames = append(dirs.displayNames, make([]string, n-len(dirs.displayNames))...)
	}
	if len(dirs.countLabels) < n {
		dirs.countLabels = append(dirs.countLabels, make([]string, n-len(dirs.countLabels))...)
	}

	if n == 0 {
		dirs.activeSec = 0
		dirs.activeIdx = selNone
		dirs.synced = true
		return
	}
	if dirs.activeSec < 0 || dirs.activeSec >= n {
		dirs.activeSec = 0
	}

	for i := 0; i < n; i++ {
		dirs.refreshSectionState(i)
		if dirs.secCols[i] <= 0 {
			if n == 1 {
				cols, rows := singleSectionMetrics(dirs.sectionItemCount(i))
				dirs.secCols[i] = max(1, cols)
				dirs.secVisRows[i] = max(1, rows)
			} else {
				dirs.secCols[i] = masonryCols
				dirs.secVisRows[i] = masonryMaxRows
			}
		}
	}

	if !dirs.synced {
		dirs.activeIdx = selNone
	} else if dirs.activeIdx >= 0 {
		activeCount := dirs.sectionItemCount(dirs.activeSec)
		if dirs.activeIdx >= activeCount {
			if dirs.kbdNav {
				if activeCount == 0 {
					dirs.activeIdx = selHeader
				} else {
					dirs.activeIdx = activeCount - 1
				}
			} else {
				dirs.activeIdx = selNone
			}
		}
	}
	dirs.synced = true
}

func (dirs *DirTree) sectionItemCount(secIdx int) int {
	if secIdx < 0 || secIdx >= len(dirs.Dirs) {
		return 0
	}
	return len(dirs.Dirs[secIdx])
}

// singleSectionMetrics computes a landscape-biased grid for a single folder.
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
		count := dirs.sectionItemCount(i)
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

// PreferredSize calculates the ideal window width and height based on the current sections.
func (dirs *DirTree) PreferredSize() (unit.Dp, unit.Dp) {
	n := len(dirs.Paths)
	if n == 0 {
		return unit.Dp(minWinWDp), unit.Dp(minWinHDp)
	}

	cellWDp := tileWDp + tileGapDp*2
	cellHDp := tileHDp + tileGapDp*2

	if n == 1 {
		count := dirs.sectionItemCount(0)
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
			count := dirs.sectionItemCount(idx)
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

	// Register keyboard focus tag at root so Type-Ahead EditEvents are delivered.
	event.Op(gtx.Ops, &dirs.keyTag)
	if !dirs.keyFocusInit {
		dirs.keyFocusInit = true
		gtx.Execute(key.FocusCmd{Tag: &dirs.keyTag})
	}

	dirs.handleKeyboard(gtx)
	dirs.tileAnim.step(gtx, dirs.activeSec, dirs.activeIdx, dirs.activeText)
	dims := dirSections(gtx, th, dirs)

	// Dispatch deferred actions safely after layout finishes.
	if dirs.pendingClose {
		dirs.pendingClose = false
		if dirs.OnClose != nil {
			dirs.OnClose()
		}
		return dims
	}

	if dirs.pendingOpen != nil {
		act := *dirs.pendingOpen
		dirs.pendingOpen = nil
		if dirs.OnOpen != nil {
			dirs.OnOpen(act.Path, act.IsDir)
		}
	}

	if dirs.pendingTraverse != nil {
		act := *dirs.pendingTraverse
		dirs.pendingTraverse = nil
		if dirs.OnTraverse != nil {
			dirs.OnTraverse(act.SecIdx, act.Path)
		}
	}

	if dirs.pendingBack != nil {
		act := *dirs.pendingBack
		dirs.pendingBack = nil
		if dirs.OnBack != nil {
			dirs.OnBack(act.SecIdx, act.Path)
		}
	}

	if dirs.pendingForward != nil {
		act := *dirs.pendingForward
		dirs.pendingForward = nil
		if dirs.OnForward != nil {
			dirs.OnForward(act.SecIdx, act.Path)
		}
	}

	return dims
}

func (dirs *DirTree) copyTarget(gtx C, secIdx, itemIdx int, bareName, afterHeader bool) {
	if secIdx < 0 || secIdx >= len(dirs.Paths) {
		return
	}

	var textToCopy string
	if itemIdx < 0 {
		if bareName {
			textToCopy = dirs.displayNames[secIdx]
		} else {
			textToCopy = dirs.Paths[secIdx]
		}
	} else if secIdx < len(dirs.Dirs) && itemIdx < len(dirs.Dirs[secIdx]) {
		name := dirs.Dirs[secIdx][itemIdx].Name
		if bareName {
			textToCopy = name
		} else {
			textToCopy = filepath.Join(dirs.Paths[secIdx], name)
		}
	} else {
		return
	}

	gtx.Execute(clipboard.WriteCmd{
		Type: "application/text",
		Data: io.NopCloser(strings.NewReader(textToCopy)),
	})

	expiry := gtx.Now.Add(copiedFlashDuration)
	dirs.copiedUntil[secIdx] = expiry
	if bareName {
		dirs.copiedLabel[secIdx] = "Copied name"
	} else {
		dirs.copiedLabel[secIdx] = "Copied"
	}
	if afterHeader {
		gtx.Execute(op.InvalidateCmd{})
	}
	gtx.Execute(op.InvalidateCmd{At: expiry})
}

func (dirs *DirTree) ensureActiveVisible() {
	secIdx := dirs.activeSec
	if secIdx < 0 || secIdx >= len(dirs.innerLists) || dirs.activeIdx < 0 {
		return
	}

	cols := max(1, dirs.secCols[secIdx])
	visRows := max(1, dirs.secVisRows[secIdx])
	row := dirs.activeIdx / cols

	list := &dirs.innerLists[secIdx]
	first := list.Position.First
	offset := list.Position.Offset

	if row < first || (row == first && offset > 0) {
		list.ScrollTo(row)
	} else if row >= first+visRows || (row == first+visRows-1 && offset > 0) {
		list.ScrollTo(max(0, row-visRows+1))
	}
}

func (dirs *DirTree) handleKeyboard(gtx C) {
	// Expire stale type-ahead buffer without allocations.
	if dirs.typeAhead != "" && !gtx.Now.Before(dirs.typeAheadUntil) {
		dirs.typeAhead = ""
	}

	if len(dirs.keyFilters) == 0 {
		dirs.keyFilters = []event.Filter{
			key.FocusFilter{Target: &dirs.keyTag},
			key.Filter{Name: key.NameUpArrow},
			key.Filter{Name: key.NameDownArrow},
			key.Filter{Name: key.NameLeftArrow},
			key.Filter{Name: key.NameRightArrow},
			key.Filter{Name: key.NameHome},
			key.Filter{Name: key.NameEnd},
			key.Filter{Name: key.NameTab, Optional: key.ModShift},
			key.Filter{Name: key.NameReturn, Optional: key.ModShift},
			key.Filter{Name: key.NameEnter, Optional: key.ModShift},
			key.Filter{Name: key.NameDeleteBackward, Optional: key.ModShift},
			key.Filter{Name: key.NameEscape},
			key.Filter{Name: "C", Required: key.ModShortcut, Optional: key.ModShift},
		}
	}

	for {
		ev, ok := gtx.Event(dirs.keyFilters...)
		if !ok {
			break
		}

		switch e := ev.(type) {
		case key.EditEvent:
			dirs.handleTypeAhead(gtx, e.Text)

		case key.Event:
			if e.State != key.Press {
				continue
			}
			dirs.handleKeyEvent(gtx, e)
		}
	}
}

func (dirs *DirTree) handleKeyEvent(gtx C, e key.Event) {
	if e.Name == key.NameEscape {
		if dirs.typeAhead != "" && gtx.Now.Before(dirs.typeAheadUntil) {
			dirs.typeAhead = ""
			gtx.Execute(op.InvalidateCmd{})
			return
		}
		dirs.pendingClose = true
		return
	}

	n := len(dirs.Paths)
	if n == 0 {
		return
	}

	secIdx := dirs.activeSec
	itemCount := dirs.sectionItemCount(secIdx)
	cols := max(1, dirs.secCols[secIdx])
	shift := e.Modifiers.Contain(key.ModShift)

	switch e.Name {
	case key.NameRightArrow:
		dirs.typeAhead = ""
		dirs.kbdNav = true
		dirs.activeText = false
		if itemCount == 0 {
			dirs.activeIdx = selHeader
			return
		}
		if dirs.activeIdx < 0 {
			dirs.activeIdx = 0
		} else if dirs.activeIdx+1 < itemCount {
			dirs.activeIdx++
		}
		dirs.ensureActiveVisible()

	case key.NameLeftArrow:
		dirs.typeAhead = ""
		dirs.kbdNav = true
		dirs.activeText = false
		if dirs.activeIdx == selNone {
			if itemCount > 0 {
				dirs.activeIdx = 0
				dirs.ensureActiveVisible()
			} else {
				dirs.activeIdx = selHeader
			}
			return
		}
		if dirs.activeIdx > 0 {
			dirs.activeIdx--
			dirs.ensureActiveVisible()
		}

	case key.NameDownArrow:
		dirs.typeAhead = ""
		dirs.kbdNav = true
		dirs.activeText = false
		if itemCount == 0 {
			dirs.activeIdx = selHeader
			return
		}
		if dirs.activeIdx < 0 {
			dirs.activeIdx = 0
		} else if next := dirs.activeIdx + cols; next < itemCount {
			dirs.activeIdx = next
		} else if dirs.activeIdx/cols < (itemCount-1)/cols {
			dirs.activeIdx = itemCount - 1
		}
		dirs.ensureActiveVisible()

	case key.NameUpArrow:
		dirs.typeAhead = ""
		dirs.kbdNav = true
		dirs.activeText = false
		if dirs.activeIdx == selNone {
			if itemCount > 0 {
				dirs.activeIdx = 0
				dirs.ensureActiveVisible()
			} else {
				dirs.activeIdx = selHeader
			}
			return
		}
		if dirs.activeIdx >= cols {
			dirs.activeIdx -= cols
			dirs.ensureActiveVisible()
		} else if dirs.activeIdx >= 0 {
			dirs.activeIdx = selHeader
		}

	case key.NameHome:
		dirs.typeAhead = ""
		dirs.kbdNav = true
		dirs.activeText = false
		if itemCount > 0 {
			dirs.activeIdx = 0
			dirs.ensureActiveVisible()
		} else {
			dirs.activeIdx = selHeader
		}

	case key.NameEnd:
		dirs.typeAhead = ""
		dirs.kbdNav = true
		dirs.activeText = false
		if itemCount > 0 {
			dirs.activeIdx = itemCount - 1
			dirs.ensureActiveVisible()
		} else {
			dirs.activeIdx = selHeader
		}

	case key.NameTab:
		dirs.typeAhead = ""
		wasNone := dirs.activeIdx == selNone
		dirs.kbdNav = true
		dirs.activeText = false
		if n > 1 {
			if !wasNone {
				if shift {
					dirs.activeSec = (secIdx - 1 + n) % n
				} else {
					dirs.activeSec = (secIdx + 1) % n
				}
			}
			if dirs.sectionItemCount(dirs.activeSec) > 0 {
				dirs.activeIdx = 0
			} else {
				dirs.activeIdx = selHeader
			}
			dirs.ensureActiveVisible()
		} else if itemCount > 0 {
			if wasNone {
				dirs.activeIdx = 0
			} else if shift {
				if dirs.activeIdx <= 0 {
					dirs.activeIdx = itemCount - 1
				} else {
					dirs.activeIdx--
				}
			} else {
				dirs.activeIdx = (dirs.activeIdx + 1) % itemCount
			}
			dirs.ensureActiveVisible()
		} else {
			dirs.activeIdx = selHeader
		}

	case key.NameReturn, key.NameEnter:
		dirs.typeAhead = ""
		if dirs.activeIdx == selNone {
			return
		}
		if shift {
			if dirs.activeIdx == selHeader {
				dirs.pendingOpen = &TileAction{Path: dirs.Paths[secIdx], IsDir: true}
			} else if dirs.activeIdx < itemCount {
				entry := dirs.Dirs[secIdx][dirs.activeIdx]
				dirs.pendingOpen = &TileAction{
					Path:  filepath.Join(dirs.Paths[secIdx], entry.Name),
					IsDir: entry.IsDir,
				}
			}
			return
		}

		if dirs.activeIdx >= 0 && dirs.activeIdx < itemCount {
			entry := dirs.Dirs[secIdx][dirs.activeIdx]
			if entry.IsDir {
				dirs.pendingTraverse = &TraverseAction{
					SecIdx: secIdx,
					Path:   filepath.Join(dirs.Paths[secIdx], entry.Name),
				}
				return
			}
		}
		dirs.copyTarget(gtx, secIdx, dirs.activeIdx, false, false)

	case "C":
		if e.Modifiers.Contain(key.ModShortcut) {
			targetIdx := dirs.activeIdx
			if targetIdx == selNone {
				targetIdx = selHeader // Ctrl+C with nothing selected copies the folder's own path.
			}
			dirs.copyTarget(gtx, secIdx, targetIdx, shift, false)
		}

	case key.NameDeleteBackward:
		dirs.typeAhead = ""
		if shift {
			dirs.pendingForward = &ForwardAction{SecIdx: secIdx, Path: dirs.Paths[secIdx]}
		} else {
			dirs.pendingBack = &BackAction{SecIdx: secIdx, Path: dirs.Paths[secIdx]}
		}
	}
}

func (dirs *DirTree) handleTypeAhead(gtx C, raw string) {
	if len(dirs.Paths) == 0 {
		return
	}

	// Filter out control characters (e.g., Ctrl+C control codes).
	clean := sanitizeTypeAhead(raw)
	if clean == "" {
		return
	}

	secIdx := dirs.activeSec
	if secIdx < 0 || secIdx >= len(dirs.Dirs) || len(dirs.Dirs[secIdx]) == 0 {
		return
	}
	entries := dirs.Dirs[secIdx]

	if dirs.typeAheadSec != secIdx || !gtx.Now.Before(dirs.typeAheadUntil) {
		dirs.typeAhead = ""
	}

	candidate := dirs.typeAhead + clean
	startIdx := max(0, dirs.activeIdx)

	found := findPrefixMatch(entries, candidate, startIdx)
	if found >= 0 {
		dirs.activeText = false
		dirs.typeAhead = candidate
	} else if utf8.RuneCountInString(dirs.typeAhead) == 1 && strings.EqualFold(dirs.typeAhead, clean) {
		// Same-letter cycling: pressing 'm' again cycles to the next 'm' entry.
		found = findPrefixMatch(entries, dirs.typeAhead, (startIdx+1)%len(entries))
	} else {
		// Keep showing what the user typed briefly even if no entry matches.
		dirs.typeAhead = candidate
	}
	dirs.typeAheadMatched = found >= 0
	dirs.typeAheadSec = secIdx
	dirs.typeAheadUntil = gtx.Now.Add(typeAheadDuration)
	gtx.Execute(op.InvalidateCmd{At: dirs.typeAheadUntil})

	if found >= 0 {
		dirs.kbdNav = true
		dirs.activeIdx = found
		dirs.ensureActiveVisible()
	}
}

func (dirs *DirTree) headerMetrics(gtx C, th *material.Theme) (pillH, fullHeaderH int) {
	if dirs.cachedPxPerDp == gtx.Metric.PxPerDp && dirs.cachedPillH > 0 {
		return dirs.cachedPillH, dirs.cachedHeaderH
	}

	lblGtx := gtx
	lblGtx.Constraints.Min = image.Point{}
	lblGtx.Constraints.Max = image.Pt(1<<20, 1<<20)

	macro := op.Record(gtx.Ops)
	lbl := material.Body2(th, "Ag")
	lbl.MaxLines = 1
	lblDims := lbl.Layout(lblGtx)
	macro.Stop()

	dirs.cachedPxPerDp = gtx.Metric.PxPerDp
	dirs.cachedPillH = lblDims.Size.Y + gtx.Dp(unit.Dp(2))*2
	dirs.cachedHeaderH = dirs.cachedPillH + gtx.Dp(unit.Dp(headerGapDp))
	return dirs.cachedPillH, dirs.cachedHeaderH
}

func sanitizeTypeAhead(s string) string {
	for _, r := range s {
		if r < 0x20 || r == 0x7f {
			return ""
		}
	}
	return s
}

func findPrefixMatch(entries []CompactEntry, prefix string, start int) int {
	n := len(entries)
	if n == 0 || prefix == "" {
		return -1
	}
	for step := 0; step < n; step++ {
		idx := (start + step) % n
		if hasPrefixFold(entries[idx].Name, prefix) {
			return idx
		}
	}
	return -1
}

// hasPrefixFold performs zero-allocation Unicode case-insensitive prefix matching.
func hasPrefixFold(s, prefix string) bool {
	for len(prefix) > 0 {
		if len(s) == 0 {
			return false
		}
		rs, sizeS := utf8.DecodeRuneInString(s)
		rp, sizeP := utf8.DecodeRuneInString(prefix)
		if rs != rp && unicode.ToLower(rs) != unicode.ToLower(rp) {
			return false
		}
		s = s[sizeS:]
		prefix = prefix[sizeP:]
	}
	return true
}

func displayFolderName(p string) string {
	clean := filepath.Clean(p)
	base := filepath.Base(clean)
	if base == "." || base == string(filepath.Separator) || base == "" {
		return clean
	}
	return base
}

func dirSections(gtx C, th *material.Theme, dirs *DirTree) D {
	n := len(dirs.Paths)
	if n == 0 {
		lbl := material.Body1(th, "No folders selected")
		lbl.Color = uiColors.TextMuted
		return layout.Center.Layout(gtx, lbl.Layout)
	}

	outerPad := gtx.Dp(unit.Dp(outerPadDp))
	tileGap := gtx.Dp(unit.Dp(tileGapDp))
	minCellW := gtx.Dp(unit.Dp(tileWDp)) + tileGap*2
	sbLane := gtx.Dp(unit.Dp(scrollbarLaneDp))

	// Single-section mode: adapt cols down if OS clamped the window narrower.
	if n == 1 {
		var entries []CompactEntry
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

	pillH, fullHeaderH := dirs.headerMetrics(gtx, th)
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
	secGap := gtx.Dp(unit.Dp(secGapDp))
	y := 0

	for pos, secIdx := range indices {
		var entries []CompactEntry
		if secIdx < len(dirs.Dirs) {
			entries = dirs.Dirs[secIdx]
		}

		off := op.Offset(image.Pt(0, y)).Push(gtx.Ops)
		cardGtx := gtx
		cardGtx.Constraints.Min = image.Pt(gtx.Constraints.Max.X, 0)
		cardGtx.Constraints.Max.Y = max(0, gtx.Constraints.Max.Y-y)
		dims := drawSectionCard(cardGtx, th, secIdx, entries, actualCols, dirs, false)
		off.Pop()

		y += dims.Size.Y
		if pos < len(indices)-1 {
			y += secGap
		}
	}

	return D{Size: image.Pt(gtx.Constraints.Max.X, y)}
}

func exactColumnPixelHeight(gtx C, indices []int, actualCols, pillH, fullHeaderH int, dirs *DirTree) int {
	rowH := gtx.Dp(unit.Dp(tileHDp)) + gtx.Dp(unit.Dp(tileGapDp))*2
	cardPad := gtx.Dp(unit.Dp(cardPadDp))
	secGap := gtx.Dp(unit.Dp(secGapDp))

	total := 0
	for pos, idx := range indices {
		count := dirs.sectionItemCount(idx)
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

func formatItemCount(n int) string {
	if n == 1 {
		return "1 item"
	}
	return fmt.Sprintf("%d items", n)
}

func slimMaterialList(th *material.Theme, list *widget.List) material.ListStyle {
	ml := material.List(th, list)
	ml.AnchorStrategy = material.Overlay
	ml.ScrollbarStyle.Indicator.MinorWidth = unit.Dp(3)
	ml.ScrollbarStyle.Indicator.CornerRadius = unit.Dp(2)
	ml.ScrollbarStyle.Indicator.Color = uiColors.ScrollThumb
	ml.ScrollbarStyle.Indicator.HoverColor = uiColors.ScrollThumbHover
	ml.ScrollbarStyle.Track.MajorPadding = unit.Dp(2)
	ml.ScrollbarStyle.Track.MinorPadding = unit.Dp(1)
	ml.ScrollbarStyle.Track.Color = color.NRGBA{} // transparent track
	return ml
}
