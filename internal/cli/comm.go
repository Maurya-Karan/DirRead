package cli

import (
	"dirread/internal/handlers"
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"gioui.org/app"
	"gioui.org/unit"
	"gioui.org/widget/material"
)

func CliComm() error {
	args := os.Args[1:]

	var paths []string
	if len(args) == 0 {
		wd, err := os.Getwd()
		if err != nil {
			return fmt.Errorf("getting working directory: %w", err)
		}
		paths = []string{wd}
	} else {
		paths = make([]string, 0, len(args))
		for _, dir := range args {
			absPath, err := filepath.Abs(dir)
			if err != nil {
				continue
			}
			if !slices.Contains(paths, absPath) {
				paths = append(paths, absPath)
			}
		}
	}

	th := material.NewTheme()

	w := new(app.Window)
	w.Option(app.Decorated(false))
	w.Option(app.Title("DirRead"))
	w.Option(app.MaxSize(unit.Dp(1600), unit.Dp(720)))
	w.Option(app.MinSize(unit.Dp(300), unit.Dp(100)))

	return handlers.Overlay(w, th, paths)
}
