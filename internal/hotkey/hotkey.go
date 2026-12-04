package hotkey

import (
	"dirread/internal/config"
	"dirread/internal/handlers"
	"dirread/internal/handlers/builds"
	"log"
	"sync/atomic"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"golang.design/x/hotkey"
)

func ListenKey(pf *config.Platform) error {

	mods, key := builds.GetKeys(pf.Hotkey)
	hk := hotkey.New(mods, key)
	err := hk.Register()
	defer hk.Unregister()
	if err != nil {
		return err
	}
	log.Printf("Hotkey: %v (%s) is registered\n", hk, pf.Hotkey)

	var isOpen atomic.Bool

	th := material.NewTheme()
	th.Face = font.Typeface("Segoe UI")

	for {
		<-hk.Keydown()
		if isOpen.CompareAndSwap(false, true) {
			go func() {
				defer isOpen.Store(false)
				w := new(app.Window)
				w.Option(app.Decorated(false))
				w.Option(app.Title("DirRead"))
				w.Option(app.MaxSize(unit.Dp(1600), unit.Dp(720)))
				w.Option(app.MinSize(unit.Dp(300), unit.Dp(100)))
				if err := handlers.Overlay(w, th); err != nil {
					log.Fatal(err)
				}
			}()
		}
		<-hk.Keyup()
	}

}
