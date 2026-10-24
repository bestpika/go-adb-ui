package ui

import (
	_ "embed"
	"sync"

	"gioui.org/font"
	"gioui.org/font/opentype"
	"gioui.org/text"
	"gioui.org/widget/material"
)

//go:embed fonts/Iansui-Regular.ttf
var iansui []byte

//go:embed fonts/OFL.txt
var iansuiLicense string

var fontOnce sync.Once
var iansuiFaces []font.FontFace

func newTheme() *material.Theme {
	fontOnce.Do(func() {
		var err error
		iansuiFaces, err = opentype.ParseCollection(iansui)
		if err != nil {
			panic(err)
		}
	})
	t := material.NewTheme()
	t.Shaper = text.NewShaper(text.WithCollection(iansuiFaces))
	t.Face = iansuiFaces[0].Font.Typeface
	return t
}
