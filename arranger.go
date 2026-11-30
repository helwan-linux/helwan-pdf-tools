package main

import (
	"context"
	"errors"
	"fmt"
	"image"
	"os"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/widget"
	"gioui.org/widget/material"
)

// arrItem is one page in the visual arranger.
type arrItem struct {
	src   int         // original page number (1-based)
	base  *image.RGBA // thumbnail as rendered
	rot   int         // extra clockwise rotation: 0, 90, 180, 270
	img   *image.RGBA // thumbnail with rot applied
	op    paint.ImageOp
	sel   bool
	click widget.Clickable
}

// ---------- state helpers (all called on the UI goroutine unless noted) ----------

func (ui *UI) arrSnapshot() (string, []*arrItem) {
	ui.mu.Lock()
	defer ui.mu.Unlock()
	return ui.arrPath, append([]*arrItem(nil), ui.arrItems...)
}

func (ui *UI) arrSetAll(sel bool) {
	_, items := ui.arrSnapshot()
	for _, it := range items {
		it.sel = sel
	}
}

func (ui *UI) arrRotate() {
	_, items := ui.arrSnapshot()
	for _, it := range items {
		if it.sel {
			it.rot = (it.rot + 90) % 360
			it.img = rotateImage(it.base, it.rot)
			it.op = paint.NewImageOp(it.img)
		}
	}
}

// arrMove shifts the selected pages one step left (-1) or right (+1).
func (ui *UI) arrMove(dir int) {
	ui.mu.Lock()
	defer ui.mu.Unlock()
	n := len(ui.arrItems)
	if dir < 0 {
		for i := 1; i < n; i++ {
			if ui.arrItems[i].sel && !ui.arrItems[i-1].sel {
				ui.arrItems[i], ui.arrItems[i-1] = ui.arrItems[i-1], ui.arrItems[i]
			}
		}
	} else {
		for i := n - 2; i >= 0; i-- {
			if ui.arrItems[i].sel && !ui.arrItems[i+1].sel {
				ui.arrItems[i], ui.arrItems[i+1] = ui.arrItems[i+1], ui.arrItems[i]
			}
		}
	}
}

func (ui *UI) arrDelete() {
	ui.mu.Lock()
	defer ui.mu.Unlock()
	kept := ui.arrItems[:0:0]
	for _, it := range ui.arrItems {
		if !it.sel {
			kept = append(kept, it)
		}
	}
	ui.arrItems = kept
}

func (ui *UI) arrReverse() {
	ui.mu.Lock()
	defer ui.mu.Unlock()
	for i, j := 0, len(ui.arrItems)-1; i < j; i, j = i+1, j-1 {
		ui.arrItems[i], ui.arrItems[j] = ui.arrItems[j], ui.arrItems[i]
	}
}

// ---------- operations (run in a worker goroutine through ui.run) ----------

func (ui *UI) opArrOpen(ctx context.Context, p params) (string, error) {
	in, err := ui.chooseOne(".pdf")
	if err != nil {
		return "", err
	}
	n, err := pageCount(ctx, in)
	if err != nil {
		return "", err
	}
	work, err := os.MkdirTemp("", "helwan-thumbs-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(work)
	ui.progress(tr("msg_rendering"))
	thumbs, err := renderThumbs(ctx, in, work, 160, n)
	if err != nil {
		return "", err
	}
	if len(thumbs) != n {
		return "", fmt.Errorf("preview produced %d images for %d pages", len(thumbs), n)
	}
	items := make([]*arrItem, n)
	for i, im := range thumbs {
		items[i] = &arrItem{src: i + 1, base: im, img: im, op: paint.NewImageOp(im)}
	}
	ui.mu.Lock()
	ui.arrPath, ui.arrItems = in, items
	ui.mu.Unlock()
	return fmt.Sprintf(tr("msg_arr_open"), n), nil
}

// arrSaveOp builds the result from a snapshot taken when the button was pressed.
func (ui *UI) arrSaveOp(in string, order, rots []int) opFunc {
	return func(ctx context.Context, p params) (string, error) {
		if len(order) == 0 {
			return "", errors.New(tr("err_arr_empty"))
		}
		out, err := ui.process("arr", stem(in)+"-arranged.pdf", func(tmp string) error {
			return arrBuild(ctx, in, tmp, order, rots)
		})
		if err != nil {
			return "", err
		}
		return savedMsg(out), nil
	}
}

// arrBuild collects the pages in the new order, then applies the rotations.
func arrBuild(ctx context.Context, in, out string, order, rots []int) error {
	cur := out + ".collect.tmp"
	temps := []string{cur}
	defer func() {
		for _, t := range temps {
			os.Remove(t)
		}
	}()
	if err := collectPDF(ctx, in, cur, joinPages(order)); err != nil {
		return err
	}
	for _, deg := range []int{90, 180, 270} {
		var pos []int
		for i, r := range rots {
			if r == deg {
				pos = append(pos, i+1)
			}
		}
		if len(pos) == 0 {
			continue
		}
		next := fmt.Sprintf("%s.rot%d.tmp", out, deg)
		temps = append(temps, next)
		if err := rotatePDF(ctx, cur, next, deg, joinPages(pos)); err != nil {
			return err
		}
		cur = next
	}
	return copyFile(cur, out)
}

// ---------- view ----------

func (ui *UI) arrBtn(key string, onClick func()) layout.Widget {
	return func(gtx C) D {
		g := gtx
		if ui.isBusy() {
			g = gtx.Disabled()
		}
		b := ui.clk(key)
		if b.Clicked(g) {
			onClick()
		}
		return material.Button(ui.th, b, tr(key)).Layout(g)
	}
}

func (ui *UI) arrangerView(gtx C) D {
	path, items := ui.arrSnapshot()

	// tile clicks toggle the selection
	for _, it := range items {
		if it.click.Clicked(gtx) {
			it.sel = !it.sel
		}
	}
	nsel := 0
	for _, it := range items {
		if it.sel {
			nsel++
		}
	}

	save := func(onlySel bool) func() {
		return func() {
			var order, rots []int
			for _, it := range items {
				if onlySel && !it.sel {
					continue
				}
				order = append(order, it.src)
				rots = append(rots, it.rot)
			}
			ui.run(tr("arr_save"), params{}, ui.arrSaveOp(path, order, rots))
		}
	}

	toolbar := []layout.Widget{
		ui.arrBtn("arr_open", func() { ui.run(tr("arr_open"), params{}, ui.opArrOpen) }),
		ui.arrBtn("arr_all", func() { ui.arrSetAll(true) }),
		ui.arrBtn("arr_none", func() { ui.arrSetAll(false) }),
		ui.arrBtn("arr_rot", ui.arrRotate),
		ui.arrBtn("arr_left", func() { ui.arrMove(-1) }),
		ui.arrBtn("arr_right", func() { ui.arrMove(1) }),
		ui.arrBtn("arr_del", ui.arrDelete),
		ui.arrBtn("arr_reverse", ui.arrReverse),
		ui.arrBtn("arr_save", save(false)),
		ui.arrBtn("arr_save_sel", save(true)),
	}

	tileW := gtx.Dp(dp(130))
	tileH := gtx.Dp(dp(180))
	cols := max(1, gtx.Constraints.Max.X/(tileW+gtx.Dp(dp(24))))
	nrows := (len(items) + cols - 1) / cols

	info := tr("arr_hint")
	if path != "" {
		info = fmt.Sprintf(tr("arr_info"), path, len(items), nsel)
	}

	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D { return grid(gtx, ui.cols(gtx, 170), toolbar) }),
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Bottom: dp(8)}.Layout(gtx, material.Body2(ui.th, info).Layout)
		}),
		layout.Flexed(1, func(gtx C) D {
			return material.List(ui.th, &ui.arrList).Layout(gtx, nrows, func(gtx C, r int) D {
				cells := make([]layout.FlexChild, 0, cols)
				for c := 0; c < cols; c++ {
					idx := r*cols + c
					if idx >= len(items) {
						break
					}
					it, pos := items[idx], idx+1
					cells = append(cells, layout.Rigid(func(gtx C) D {
						return ui.arrTile(gtx, it, pos, tileW, tileH)
					}))
				}
				return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, cells...)
			})
		}),
	)
}

func (ui *UI) arrTile(gtx C, it *arrItem, pos, w, h int) D {
	return layout.UniformInset(dp(6)).Layout(gtx, func(gtx C) D {
		return it.click.Layout(gtx, func(gtx C) D {
			m := op.Record(gtx.Ops)
			dims := layout.UniformInset(dp(6)).Layout(gtx, func(gtx C) D {
				label := fmt.Sprintf("%d", pos)
				if it.src != pos {
					label += fmt.Sprintf("  (p.%d)", it.src)
				}
				if it.rot != 0 {
					label += fmt.Sprintf("  ↻%d°", it.rot)
				}
				return layout.Flex{Axis: layout.Vertical, Alignment: layout.Middle}.Layout(gtx,
					layout.Rigid(func(gtx C) D {
						gtx.Constraints = layout.Exact(image.Pt(w, h))
						return widget.Image{Src: it.op, Fit: widget.Contain, Position: layout.Center}.Layout(gtx)
					}),
					layout.Rigid(material.Caption(ui.th, label).Layout),
				)
			})
			call := m.Stop()
			if it.sel {
				bg := ui.th.ContrastBg
				bg.A = 90
				paint.FillShape(gtx.Ops, bg, clip.Rect{Max: dims.Size}.Op())
			}
			border := ui.th.Fg
			border.A = 70
			if it.sel {
				border = ui.th.ContrastBg
			}
			call.Add(gtx.Ops)
			return widget.Border{Color: border, CornerRadius: dp(4), Width: dp(2)}.Layout(gtx, func(gtx C) D {
				return D{Size: dims.Size}
			})
		})
	})
}
