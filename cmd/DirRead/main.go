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
	beeep.AppName = "DirRead"
	go func() {
		if err := hotkey.ListenKey(pf); err != nil {

			beeep.Alert("Hotkey Registration Failed", err.Error(), "")
			log.Fatalf("hotkey listener failed: %v", err)
		}
	}()
	beeep.Notify("Hotkey Registered", "You can customize the hotkey in config.json following below path. \n C:\\Users\\<YOUR_USERNAME>\\AppData\\Roaming\\DirRead\\config.json", "")
	app.Main()
	beeep.Notify("Hotkey Unregistered", "Start the application to register hotkey again.", "")
}
