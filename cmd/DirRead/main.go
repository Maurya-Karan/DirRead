package main

import (
	"image"
	"log"
	"sync"
	"time"

	"dirread/internal/view"
	"dirread/internal/view/windows"

	"gioui.org/app"
	"gioui.org/io/key"
	"gioui.org/io/system"
	"gioui.org/op"
	"gioui.org/widget/material"
	"golang.design/x/hotkey"
)

const overlayMargin = 40

func main() {
	var (
		mu           sync.Mutex
		activeWin    *app.Window
		activeHWND   uintptr
		activeParent uintptr
	)

	closeActive := func(restoreFocus bool) {
		mu.Lock()
		w := activeWin
		ovHWND := activeHWND
		parHWND := activeParent
		mu.Unlock()

		if w == nil {
			return
		}
		if restoreFocus {
			windows.RestoreParentFocus(ovHWND, parHWND)
		}
		w.Perform(system.ActionClose)
	}

	go func() {
		hk := hotkey.New([]hotkey.Modifier{hotkey.ModCtrl, hotkey.ModShift}, hotkey.KeySpace)
		if err := hk.Register(); err != nil {
			log.Fatalf("hotkey register (Ctrl+Shift+Space) failed: %v", err)
		}
		defer hk.Unregister()

		const holdThreshold = 250 * time.Millisecond

		for {
			<-hk.Keydown()
			pressedAt := time.Now()

			mu.Lock()
			isOpen := activeWin != nil
			mu.Unlock()

			if isOpen {
				closeActive(true)
				<-hk.Keyup()
				continue
			}

			parentHWND, folderPath := windows.GetTargetParentWindow()
			if parentHWND == 0 {
				<-hk.Keyup()
				continue
			}

			w := new(app.Window)
			w.Option(app.Decorated(false))

			mu.Lock()
			activeWin = w
			activeHWND = 0
			activeParent = parentHWND
			mu.Unlock()

			go func(win *app.Window, parent uintptr, path string) {
				onHWND := func(h uintptr) {
					mu.Lock()
					if activeWin == win {
						activeHWND = h
					}
					mu.Unlock()
				}
				if err := runWindow(win, parent, path, onHWND); err != nil {
					log.Printf("window error: %v", err)
				}
				mu.Lock()
				if activeWin == win {
					activeWin = nil
					activeHWND = 0
					activeParent = 0
				}
				mu.Unlock()
			}(w, parentHWND, folderPath)

			<-hk.Keyup()
			if time.Since(pressedAt) >= holdThreshold {
				closeActive(true)
			}
		}
	}()

	log.Println("Running in background. Select a folder in File Explorer and press Ctrl+Shift+Space.")
	app.Main()
}

func runWindow(w *app.Window, parentHWND uintptr, folderPath string, onHWND func(uintptr)) error {
	var (
		ops        op.Ops
		hwnd       uintptr
		placed     bool
		wasFocused bool
	)

	maxW, maxH := windows.GetMaxOverlaySize(parentHWND, overlayMargin)
	th := material.NewTheme()
	ui := view.NewOverlayUI(folderPath)

	for {
		switch e := w.Event().(type) {
		case app.DestroyEvent:
			return e.Err

		case app.ViewEvent:
			if h := windows.ExtractHWND(e); h != 0 {
				hwnd = h
				onHWND(h)
			}

		case app.ConfigEvent:
			if e.Config.Focused {
				wasFocused = true
			} else if wasFocused {
				// User clicked away -> close without stealing focus from the new app
				w.Perform(system.ActionClose)
			}

		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)

			for {
				ev, ok := gtx.Event(key.Filter{Name: key.NameEscape})
				if !ok {
					break
				}
				if ke, ok := ev.(key.Event); ok && ke.State == key.Press {
					windows.RestoreParentFocus(hwnd, parentHWND)
					w.Perform(system.ActionClose)
				}
			}

			dims := ui.Layout(gtx, th, image.Pt(maxW, maxH), func(item view.ActionItem) {
				log.Printf("Clicked: %s (%s)", item.Title, item.Tooltip)
			})

			// Wait until Gio has a real surface size before placing
			if !placed {
				log.Printf("frame check: hwnd=%v e.Size=%v dims.Size=%v", hwnd, e.Size, dims.Size)
			}
			if !placed && hwnd != 0 && e.Size.X > 0 && e.Size.Y > 0 && dims.Size.X > 0 && dims.Size.Y > 0 {
				placed = true
				go windows.PlaceWindow(hwnd, parentHWND, dims.Size.X, dims.Size.Y, overlayMargin)
			}

			e.Frame(gtx.Ops)
		}
	}
}
