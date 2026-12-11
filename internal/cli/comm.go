package cli

import (
	"dirread/internal/handlers"
	"log"
	"os"
	"path/filepath"
	"sync/atomic"

	"gioui.org/app"
	"gioui.org/font"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

func CliComm() error {

	args := os.Args
	dirs := args[1:]

	wd, err := os.Getwd()
	if err != nil {
		return err
	}

	var paths []string

	for _, dir := range dirs {
		dirPath := filepath.Join(wd, dir)
		paths = append(paths, dirPath)
	}

	var isOpen atomic.Bool

	th := material.NewTheme()
	th.Face = font.Typeface("Segoe UI")

	if isOpen.CompareAndSwap(false, true) {

		defer isOpen.Store(false)
		w := new(app.Window)
		w.Option(app.Decorated(false))
		w.Option(app.Title("DirRead"))
		w.Option(app.MaxSize(unit.Dp(1600), unit.Dp(720)))
		w.Option(app.MinSize(unit.Dp(450), unit.Dp(300)))
		if err := handlers.Overlay(w, th, paths); err != nil {
			log.Fatal(err)
		}
	}
	return nil

}
