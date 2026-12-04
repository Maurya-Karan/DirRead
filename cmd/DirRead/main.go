package main

import (
	"log"

	"gioui.org/app"

	"dirread/internal/config"
	"dirread/internal/hotkey"

	"github.com/gen2brain/beeep"
)

func main() {
	pf := config.MustLoad()
	go func() {
		if err := hotkey.ListenKey(pf); err != nil {
			beeep.AppName = "DirRead"

			beeep.Alert("Hotkey Registration Failed", err.Error(), "")
			log.Fatalf("hotkey listener failed: %v", err)
		}
	}()
	app.Main()
}
