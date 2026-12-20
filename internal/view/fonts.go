package view

import (
	_ "embed"
	"fmt"

	"gioui.org/font"
	"gioui.org/font/opentype"
	"gioui.org/text"
	"gioui.org/widget/material"
)

//go:embed assets/Inter_18pt-Regular.ttf

var regularFont []byte

func NewTheme() *material.Theme {
	var collection []font.FontFace

	faces, err := opentype.ParseCollection(regularFont)
	if err != nil {
		panic(fmt.Errorf("failed to parse regular font: %w", err))
	}
	collection = append(collection, faces...)

	th := material.NewTheme()
	th.Shaper = text.NewShaper(
		text.NoSystemFonts(),
		text.WithCollection(collection),
	)
	return th
}
