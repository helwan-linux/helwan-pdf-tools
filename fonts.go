package main

import (
	"os"
	"path/filepath"

	"gioui.org/font"
	"gioui.org/font/gofont"
	"gioui.org/font/opentype"
)

// systemTypeface is the name given to a font loaded from the operating system.
// The bundled Go fonts have no Arabic glyphs, so in Arabic mode the UI switches
// to a system font that covers both Latin and Arabic (DejaVu Sans on Linux,
// Segoe UI / Tahoma / Arial on Windows).
const systemTypeface font.Typeface = "System"

func systemFontCandidates() []string {
	list := []string{
		"/usr/share/fonts/TTF/DejaVuSans.ttf",
		"/usr/share/fonts/dejavu/DejaVuSans.ttf",
		"/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
		"/usr/share/fonts/dejavu-sans-fonts/DejaVuSans.ttf",
	}
	if win := os.Getenv("WINDIR"); win != "" {
		for _, n := range []string{"segoeui.ttf", "tahoma.ttf", "arial.ttf"} {
			list = append(list, filepath.Join(win, "Fonts", n))
		}
	}
	return list
}

// buildCollection returns the bundled fonts plus (when found) one system font
// registered under systemTypeface. The bool reports whether a system font was found.
func buildCollection() ([]font.FontFace, bool) {
	coll := gofont.Collection()
	for _, p := range systemFontCandidates() {
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		face, err := opentype.Parse(data)
		if err != nil {
			continue
		}
		coll = append(coll, font.FontFace{Font: font.Font{Typeface: systemTypeface}, Face: face})
		return coll, true
	}
	return coll, false
}
