package hotkey

import (
	"dirread/internal/config"
	"dirread/internal/handlers"
	"fmt"
	"log"
	"sync/atomic"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/unit"
	"gioui.org/widget/material"
	"golang.design/x/hotkey"
)

func ListenKey(pf *config.Platform) error {
	var kdown int
	var kup int
	mods, key := handlers.GetKeys(pf.Hotkey)
	hk := hotkey.New(mods, key)
	err := hk.Register()
	defer hk.Unregister()
	if err != nil {
		return err
	}
	log.Printf("Hotkey: %v is registered\n", hk)

	var isOpen atomic.Bool

	th := material.NewTheme()
	th.Face = font.Typeface("Roboto")

	for {
		kdown += 1
		<-hk.Keydown()
		fmt.Println(kdown)

		if err != nil {
			fmt.Println(err)
		}
		if isOpen.CompareAndSwap(false, true) {
			fmt.Println("Went inside isOpen if.")
			go func() {
				defer isOpen.Store(false)
				w := new(app.Window)
				w.Option(app.Decorated(true))
				w.Option(app.Title("folder path"))
				w.Option(app.Size(unit.Dp(700), unit.Dp(300)))
				w.Option(app.MaxSize(unit.Dp(900), unit.Dp(400)))
				w.Option(app.MinSize(unit.Dp(300), unit.Dp(150)))
				if err := handlers.Overlay(w, th); err != nil {
					log.Fatal(err)
				}

			}()
		}
		kup += 1
		<-hk.Keyup()
		fmt.Println(kup)
	}

}
