package handlers

import (
	"dirread/internal/scanner"
	"dirread/internal/view"
	_ "embed"
	"image/color"
	"log"
	"os"
	"path/filepath"
	"slices"

	"gioui.org/app"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"

	"gioui.org/widget/material"
)

func Overlay(w *app.Window, th *material.Theme, paths []string) error {
	//ops are the operations from the UI
	var ops op.Ops
	var dirs *view.DirTree
	w.Perform(system.ActionCenter)
	dirs = scanner.Scan(paths)
	ww, wh := dirs.PreferredSize()
	w.Option(app.Size(ww, wh))

	dirs.OnOpen = func(path string, isDir bool) {
		if isDir {

			s := filepath.Dir(path)
			i := slices.Index(dirs.Paths, s)
			if i == -1 {
				log.Println("Directory not found:", s)
				return
			}

			dirItems, err := os.ReadDir(path)
			if err != nil {
				log.Println("Error opening folder:", err)
				return
			}

			dirs.Paths[i] = path
			dirs.Dirs[i] = dirItems
		}
		w.Invalidate()
	}

	dirs.OnBack = func(path string) {
		cleanPath := filepath.Clean(path)
		parent := filepath.Dir(cleanPath)
		if parent == path {
			return // Already at filesystem root (e.g., C:\ or /)
		}

		i := slices.Index(dirs.Paths, path)
		if i == -1 {
			log.Println("Directory not found:", path)
			return
		}

		dirItems, err := os.ReadDir(parent)
		if err != nil {
			log.Println("Error opening folder:", err)
			return
		}

		dirs.Paths[i] = parent
		dirs.Dirs[i] = dirItems
		w.Invalidate()

	}

	//Listening for events
	for {
		switch e := w.Event().(type) {
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			paint.FillShape(gtx.Ops, color.NRGBA{R: 23, G: 23, B: 23, A: 255}, clip.Rect{Max: gtx.Constraints.Max}.Op())
			for {
				ev, ok := gtx.Event(key.Filter{
					Name:     key.NameEscape,
					Optional: key.ModCtrl | key.ModShift,
				})
				if !ok {
					break
				}
				if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
					w.Perform(system.ActionClose)
				}
			}
			dirs.Draw(gtx, th)
			e.Frame(gtx.Ops)

		case app.ConfigEvent:
			if !e.Config.Focused {
				w.Perform(system.ActionClose)
			}

		case app.DestroyEvent:
			return e.Err
		}
	}
}
