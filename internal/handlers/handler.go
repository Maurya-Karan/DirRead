package handlers

import (
	"dirread/internal/scanner"
	"dirread/internal/view"
	"log"
	"os/exec"
	"path/filepath"
	"runtime"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget/material"
)

const maxHistoryDepth = 32

func Overlay(w *app.Window, th *material.Theme, dirs *view.DirTree) error {
	var ops op.Ops

	curW, curH := dirs.PreferredSize()
	w.Option(app.Size(curW, curH))
	w.Perform(system.ActionCenter) // center after sizing, not before

	resizeToFit := func() bool {
		ww, wh := dirs.PreferredSize()

		needGrow := ww > curW || wh > curH
		tooEmpty := ww*wh < curW*curH*0.25

		if !needGrow && !tooEmpty {
			return false
		}

		if tooEmpty {
			curW, curH = ww, wh
		} else {
			curW, curH = max(curW, ww), max(curH, wh)
		}

		w.Option(app.Size(curW, curH))
		if needGrow {
			w.Perform(system.ActionCenter)
		}
		return true
	}

	forwardStack := make([][]string, len(dirs.Paths))

	dirs.OnTraverse = func(secIdx int, path string) {
		if secIdx < 0 || secIdx >= len(dirs.Paths) {
			return
		}
		cleanTarget := filepath.Clean(path)
		dirItems, err := scanner.ReadDir(cleanTarget)
		if err != nil {
			log.Println("Error opening folder:", err)
			return
		}

		dirs.Paths[secIdx] = cleanTarget
		dirs.Dirs[secIdx] = dirItems
		forwardStack[secIdx] = forwardStack[secIdx][:0]
		dirs.ResetSectionSelection(secIdx, "")
		if !resizeToFit() {
			w.Invalidate()
		}
	}

	dirs.OnBack = func(secIdx int, path string) {
		if secIdx < 0 || secIdx >= len(dirs.Paths) {
			return
		}
		cleanPath := filepath.Clean(path)
		parent := filepath.Dir(cleanPath)
		if parent == cleanPath {
			return
		}

		dirItems, err := scanner.ReadDir(parent)
		if err != nil {
			log.Println("Error opening folder:", err)
			return
		}

		forwardStack[secIdx] = pushHistory(forwardStack[secIdx], cleanPath)
		dirs.Paths[secIdx] = parent
		dirs.Dirs[secIdx] = dirItems
		dirs.ResetSectionSelection(secIdx, filepath.Base(cleanPath))
		if !resizeToFit() {
			w.Invalidate()
		}
	}

	dirs.OnForward = func(secIdx int, path string) {
		if secIdx < 0 || secIdx >= len(dirs.Paths) || len(forwardStack[secIdx]) == 0 {
			return
		}
		nextPath := forwardStack[secIdx][len(forwardStack[secIdx])-1]
		dirItems, err := scanner.ReadDir(nextPath)
		if err != nil {
			log.Println("Error opening folder:", err)
			return
		}

		forwardStack[secIdx] = forwardStack[secIdx][:len(forwardStack[secIdx])-1]
		dirs.Paths[secIdx] = nextPath
		dirs.Dirs[secIdx] = dirItems
		dirs.ResetSectionSelection(secIdx, "")
		if !resizeToFit() {
			w.Invalidate()
		}
	}

	// Right-click / Shift+Enter -> open externally in OS default app or file manager.
	dirs.OnOpen = func(path string, isDir bool) {
		if err := openExternal(filepath.Clean(path)); err != nil {
			log.Println("Error launching path:", err)
		}
	}

	// Esc (when no Type-Ahead query is active) -> close overlay.
	dirs.OnClose = func() {
		w.Perform(system.ActionClose)
	}

	hadFocus := false

	for {
		switch e := w.Event().(type) {
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			paint.FillShape(gtx.Ops, view.CanvasBg, clip.Rect{Max: gtx.Constraints.Max}.Op())
			dirs.Draw(gtx, th)
			e.Frame(gtx.Ops)

		case app.ConfigEvent:
			if e.Config.Focused {
				hadFocus = true
			} else if hadFocus {
				w.Perform(system.ActionClose)
			}

		case app.DestroyEvent:
			return e.Err
		}
	}
}

func pushHistory(stack []string, p string) []string {
	if len(stack) >= maxHistoryDepth {
		copy(stack, stack[1:])
		stack[len(stack)-1] = p
		return stack
	}
	return append(stack, p)
}

func openExternal(path string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("explorer", path).Start()
	case "darwin":
		return exec.Command("open", path).Start()
	default:
		return exec.Command("xdg-open", path).Start()
	}
}
