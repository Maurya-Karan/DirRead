package cli

import (
	"dirread/internal/handlers"
	"dirread/internal/scanner"
	"dirread/internal/view"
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

	dirsCh := make(chan *view.DirTree, 1)
	go func() {
		dirsCh <- scanner.Scan(paths)
	}()
	thCh := make(chan *material.Theme, 1)
	go func() {
		thCh <- view.NewTheme()
	}()

	w := new(app.Window)
	w.Option(
		app.Decorated(false),
		app.Title("DirRead"),
		app.MaxSize(unit.Dp(1440), unit.Dp(720)),
		app.MinSize(unit.Dp(300), unit.Dp(100)),
		app.TopMost(true),
	)
	return handlers.Overlay(w, <-thCh, <-dirsCh)
}
