package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
)

// ---------- parameter helpers ----------

func numOr(s string, def, lo, hi float64, key string) (float64, error) {
	if strings.TrimSpace(s) == "" {
		return def, nil
	}
	return parseFloat(s, lo, hi, key)
}

var validPos = map[string]bool{"tl": true, "tc": true, "tr": true, "cl": true, "c": true, "cr": true, "bl": true, "bc": true, "br": true}

// pdfPos maps our position codes to pdfcpu's (middle-left / middle-right are l / r).
func pdfPos(pos string) string {
	switch pos {
	case "cl":
		return "l"
	case "cr":
		return "r"
	}
	return pos
}

// pdfcpuColor converts #RRGGBB to pdfcpu's "r g b" floats.
func pdfcpuColor(hex string) string {
	var r, g, b int
	fmt.Sscanf(strings.TrimPrefix(hex, "#"), "%02x%02x%02x", &r, &g, &b)
	return fmt.Sprintf("%.3f %.3f %.3f", float64(r)/255, float64(g)/255, float64(b)/255)
}

// spec reads the stamp fields; blank fields fall back to the given defaults.
func (p params) spec(defPos string, defSize float64, defColor string) (stampSpec, error) {
	var sp stampSpec
	pos := strings.ToLower(strings.TrimSpace(p.pos))
	if pos == "" {
		pos = defPos
	}
	if !validPos[pos] {
		return sp, errors.New(tr("err_pos"))
	}
	size, err := numOr(p.size, defSize, 6, 400, "f_size")
	if err != nil {
		return sp, err
	}
	color, err := normColor(p.color, defColor)
	if err != nil {
		return sp, err
	}
	bg := ""
	if strings.TrimSpace(p.bg) != "" {
		if bg, err = normColor(p.bg, ""); err != nil {
			return sp, err
		}
	}
	offx, err := numOr(p.offx, 0, -3000, 3000, "f_offx")
	if err != nil {
		return sp, err
	}
	offy, err := numOr(p.offy, 0, -3000, 3000, "f_offy")
	if err != nil {
		return sp, err
	}
	boxw, err := numOr(p.boxw, 0, 0, 3000, "f_boxw")
	if err != nil {
		return sp, err
	}
	boxh, err := numOr(p.boxh, 0, 0, 3000, "f_boxh")
	if err != nil {
		return sp, err
	}
	return stampSpec{Pos: pos, Size: size, Color: color, BG: bg, Font: strings.TrimSpace(p.font),
		OffX: offx, OffY: offy, BoxW: boxw, BoxH: boxh}, nil
}

func unescapeNL(s string) string { return strings.ReplaceAll(s, `\n`, "\n") }

// stampText renders per-page texts with LibreOffice (real Arabic shaping and
// RTL) and stamps them onto the chosen pages.
func (ui *UI) stampText(ctx context.Context, p params, suffix string, sp stampSpec, textFor func(page, total int) string, rot int, opacity float64) (string, error) {
	in, err := ui.chooseOne(".pdf")
	if err != nil {
		return "", err
	}
	dims, err := pageDims(ctx, in)
	if err != nil {
		return "", err
	}
	n := len(dims)
	sel, err := parsePageSel(p.pages, n)
	if err != nil {
		return "", err
	}
	texts := make([]string, n)
	any := false
	for i := range texts {
		if sel[i] {
			texts[i] = textFor(i+1, n)
			if texts[i] != "" {
				any = true
			}
		}
	}
	if !any {
		return "", errors.New(tr("err_nothing"))
	}
	work, err := os.MkdirTemp("", "helwan-stamp-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(work)

	ui.progress(tr("msg_rendering"))
	jobs, err := buildOverlays(ctx, dims, texts, sp, work)
	if err != nil {
		return "", err
	}
	ui.progress(tr("working"))
	out, err := ui.process("stamp", stem(in)+suffix+".pdf", func(tmp string) error {
		return applyOverlays(ctx, in, tmp, jobs, rot, opacity, true)
	})
	if err != nil {
		return "", err
	}
	return savedMsg(out), nil
}

// ---------- watermark / numbering ----------

func (ui *UI) opWatermark(ctx context.Context, p params) (string, error) {
	text := unescapeNL(p.wmText)
	if strings.TrimSpace(text) == "" {
		return "", errors.New(tr("err_wmtext"))
	}
	op, err := numOr(p.opacity, 0.3, 0, 1, "f_opacity")
	if err != nil {
		return "", err
	}
	rot, err := numOr(p.rot, 45, -180, 180, "f_rot")
	if err != nil {
		return "", err
	}
	sp, err := p.spec("c", 48, "#808080")
	if err != nil {
		return "", err
	}
	// Plain Latin text with a standard font stays real vector text.
	if isLatinText(text) && sp.Font == "" && !strings.Contains(text, "\n") {
		desc := fmt.Sprintf("font:Helvetica, points:%d, rot:%d, op:%.2f, color:%s", int(sp.Size), int(rot), op, pdfcpuColor(sp.Color))
		return ui.singleOp("watermark", "-watermarked", func(in, tmp string) error {
			return textStamp(ctx, in, tmp, text, desc, true, p.pages)
		})
	}
	return ui.stampText(ctx, p, "-watermarked", sp, func(int, int) string { return text }, int(rot), op)
}

func (ui *UI) opPageNumbers(ctx context.Context, p params) (string, error) {
	format := strings.TrimSpace(p.numfmt)
	if format == "" {
		format = "%p / %P"
	}
	sp, err := p.spec("bc", 11, "#000000")
	if err != nil {
		return "", err
	}
	if isLatinText(format) && !p.arDigits && sp.Font == "" {
		row, col := parsePos(sp.Pos)
		dx, dy := 0.0, 0.0
		switch col {
		case "l":
			dx = 24
		case "r":
			dx = -24
		}
		switch row {
		case "b":
			dy = 24
		case "t":
			dy = -24
		}
		desc := fmt.Sprintf("font:Helvetica, points:%d, pos:%s, off:%g %g, rot:0, op:1, scale:1 abs, color:%s",
			int(sp.Size), pdfPos(sp.Pos), dx+sp.OffX, dy-sp.OffY, pdfcpuColor(sp.Color))
		return ui.singleOp("pagenum", "-numbered", func(in, tmp string) error {
			return textStamp(ctx, in, tmp, format, desc, true, p.pages)
		})
	}
	return ui.stampText(ctx, p, "-numbered", sp, func(i, n int) string {
		return expandNumFmt(format, i, n, p.arDigits)
	}, 0, 1)
}

// ---------- add text / note / cover ----------

func (ui *UI) opAddText(ctx context.Context, p params) (string, error) {
	text := unescapeNL(p.wmText)
	if strings.TrimSpace(text) == "" {
		return "", errors.New(tr("err_wmtext"))
	}
	op, err := numOr(p.opacity, 1, 0, 1, "f_opacity")
	if err != nil {
		return "", err
	}
	sp, err := p.spec("tl", 14, "#000000")
	if err != nil {
		return "", err
	}
	return ui.stampText(ctx, p, "-text", sp, func(int, int) string { return text }, 0, op)
}

func (ui *UI) opAddNote(ctx context.Context, p params) (string, error) {
	text := unescapeNL(p.wmText)
	if strings.TrimSpace(text) == "" {
		return "", errors.New(tr("err_wmtext"))
	}
	sp, err := p.spec("tr", 12, "#333333")
	if err != nil {
		return "", err
	}
	if sp.BG == "" {
		sp.BG = "#FFF3A0"
	}
	sp.Border = "#B8A000"
	return ui.stampText(ctx, p, "-note", sp, func(int, int) string { return text }, 0, 1)
}

// opCover paints a box (white by default) at exact coordinates and optionally
// types new text in it: the practical way to "edit" existing text in a PDF.
func (ui *UI) opCover(ctx context.Context, p params) (string, error) {
	sp, err := p.spec("tl", 12, "#000000")
	if err != nil {
		return "", err
	}
	if sp.BoxW <= 0 || sp.BoxH <= 0 {
		return "", errors.New(tr("err_cover"))
	}
	if sp.BG == "" {
		sp.BG = "#FFFFFF"
	}
	sp.Margin = -1 // offsets are exact distances from the chosen corner / edge
	text := unescapeNL(p.wmText)
	if strings.TrimSpace(text) == "" {
		text = "​" // zero-width space: draw the box without visible text
	}
	return ui.stampText(ctx, p, "-edited", sp, func(int, int) string { return text }, 0, 1)
}

// ---------- images, signatures ----------

type imgDefaults struct {
	pos            string
	scale, opacity float64
}

// addImageOp stamps an image (logo, stamp, signature) at a position.
func (ui *UI) addImageOp(d imgDefaults, suffix string) opFunc {
	return func(ctx context.Context, p params) (string, error) {
		pos := strings.ToLower(strings.TrimSpace(p.pos))
		if pos == "" {
			pos = d.pos
		}
		if !validPos[pos] {
			return "", errors.New(tr("err_pos"))
		}
		scale, err := numOr(p.imgscale, d.scale, 0.01, 1, "f_imgscale")
		if err != nil {
			return "", err
		}
		op, err := numOr(p.opacity, d.opacity, 0, 1, "f_opacity")
		if err != nil {
			return "", err
		}
		rot, err := numOr(p.rot, 0, -180, 180, "f_rot")
		if err != nil {
			return "", err
		}
		offx, err := numOr(p.offx, 0, -3000, 3000, "f_offx")
		if err != nil {
			return "", err
		}
		offy, err := numOr(p.offy, 0, -3000, 3000, "f_offy")
		if err != nil {
			return "", err
		}
		in, err := ui.chooseOne(".pdf")
		if err != nil {
			return "", err
		}
		img, err := ui.chooseOne(".png", ".jpg", ".jpeg", ".tif", ".tiff")
		if err != nil {
			return "", err
		}
		desc := fmt.Sprintf("pos:%s, off:%g %g, scale:%g rel, rot:%d, op:%.2f", pdfPos(pos), offx, -offy, scale, int(rot), op)
		out, err := ui.process("img", stem(in)+suffix+".pdf", func(tmp string) error {
			return imageStamp(ctx, in, tmp, img, desc, true, p.pages)
		})
		if err != nil {
			return "", err
		}
		return savedMsg(out), nil
	}
}

// ---------- crop, forms ----------

func (ui *UI) opCrop(ctx context.Context, p params) (string, error) {
	m := strings.TrimSpace(p.margins)
	if m == "" {
		return "", errors.New(tr("err_crop"))
	}
	return ui.singleOp("crop", "-cropped", func(in, tmp string) error {
		return cropPDF(ctx, in, tmp, p.pages, m)
	})
}

func (ui *UI) opFormExport(ctx context.Context, p params) (string, error) {
	in, err := ui.chooseOne(".pdf")
	if err != nil {
		return "", err
	}
	out, err := ui.processExt("form", ".json", stem(in)+"-form.json", func(tmp string) error {
		return exportFormJSON(ctx, in, tmp)
	})
	if err != nil {
		return "", err
	}
	return savedMsg(out), nil
}

func (ui *UI) opFormFill(ctx context.Context, p params) (string, error) {
	in, err := ui.chooseOne(".pdf")
	if err != nil {
		return "", err
	}
	js, err := ui.chooseOne(".json")
	if err != nil {
		return "", err
	}
	out, err := ui.process("fill", stem(in)+"-filled.pdf", func(tmp string) error {
		return fillFormJSON(ctx, in, js, tmp)
	})
	if err != nil {
		return "", err
	}
	return savedMsg(out), nil
}
