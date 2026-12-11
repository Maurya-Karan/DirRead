package assets

import (
	"bytes"
	"image/png"
	"log"

	"gioui.org/op/paint"
)

func LoadPNG(data []byte) paint.ImageOp {
	img, err := png.Decode(bytes.NewReader(data))
	if err != nil {
		log.Printf("failed to decode png: %v", err)
		return paint.ImageOp{}
	}
	return paint.NewImageOp(img)
}
