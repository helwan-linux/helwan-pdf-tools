package main

import (
	"bytes"
	"context"
	_ "embed"
	"errors"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"gioui.org/app"
	"gioui.org/io/clipboard"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/op/clip"
	"gioui.org/op/paint"
	"gioui.org/text"
	"gioui.org/unit"
	"gioui.org/widget"
	"gioui.org/widget/material"
	"gioui.org/x/explorer"
)

//go:embed assets/icon.png
var iconPNG []byte

const (
	appVersion = "2.0.0"
	projectURL = "https://github.com/helwan-linux/helwan-pdf-tools"
)

type C = layout.Context
type D = layout.Dimensions

type act struct {
	key string
	fn  opFunc
}

type section struct {
	key  string
	acts []act
}

type UI struct {
	win *app.Window
	exp *explorer.Explorer
	th  *material.Theme

	dark   bool
	hasSys bool // a system font with Arabic coverage was found

	// state shared with worker goroutines: always access under mu
	mu     sync.Mutex
	status string
	busy   bool
	cancel context.CancelFunc
	logs   []string

	buttons map[string]*widget.Clickable
	logo    widget.Image

	queue   []string // merge queue (guarded by mu)
	lastOut string   // last output file/folder (guarded by mu)
	openBtn widget.Clickable

	page                               int // 0 = tools, 1 = help, 2 = about
	helpBtn, aboutBtn, backBtn, urlBtn widget.Clickable
	pageList                           widget.List
	nup                                widget.Editor

	pages, split, userPW, ownerPW widget.Editor
	wmText, opacity, rot, size    widget.Editor
	langBtn, themeBtn             widget.Clickable
	cancelBtn, clearBtn, copyBtn  widget.Clickable
	mainList, logList             widget.List

	// tabs and the new tools
	tab                                          int // 0 tools, 1 preview/arrange, 2 convert & OCR, 3 edit & stamp
	tabBtns                                      [4]widget.Clickable
	color, bg, pos, offx, offy, boxw, boxh, font widget.Editor
	numfmt, imgscale, crop, ocrLang, dpi         widget.Editor
	arDigits                                     widget.Bool

	// page arranger (guarded by mu)
	arrPath  string
	arrItems []*arrItem
	arrList  widget.List
}

func main() {
	// app id: lets Wayland/X11 shells match the window to helwan-pdf-tools.desktop
	// (taskbar icon + menu entry) on Linux.
	app.ID = "helwan-pdf-tools"
	w := new(app.Window)
	w.Option(app.Title("Helwan PDF Tools"), app.Size(unit.Dp(1040), unit.Dp(760)), app.MinSize(unit.Dp(560), unit.Dp(520)))

	cfg := loadConfig()
	curLang.Store(int32(cfg.Lang))
	ui := &UI{win: w, buttons: map[string]*widget.Clickable{}, dark: cfg.Dark}
	coll, hasSys := buildCollection()
	ui.hasSys = hasSys
	ui.th = material.NewTheme()
	ui.th.Shaper = text.NewShaper(text.WithCollection(coll))
	ui.applyTheme()
	ui.applyFont()
	if img, err := png.Decode(bytes.NewReader(iconPNG)); err == nil {
		ui.logo = widget.Image{Src: paint.NewImageOp(img), Fit: widget.Contain}
	}

	ui.split.SetText("1")
	ui.nup.SetText("2")
	ui.wmText.SetText("Helwan Linux")
	ui.ocrLang.SetText("ara+eng")
	ui.dpi.SetText("150")
	ui.mainList.List.Axis = layout.Vertical
	ui.arrList.List.Axis = layout.Vertical
	ui.logList.List.Axis = layout.Vertical
	ui.pageList.List.Axis = layout.Vertical
	ui.logList.List.ScrollToEnd = true
	ui.status = tr("ready")
	ui.exp = explorer.NewExplorer(w)

	go func() {
		if err := ui.loop(); err != nil {
			log.Println(err)
		}
		os.Exit(0)
	}()
	app.Main()
}

func (ui *UI) loop() error {
	var ops op.Ops
	for {
		e := ui.win.Event()
		ui.exp.ListenEvents(e)
		switch e := e.(type) {
		case app.DestroyEvent:
			return e.Err
		case app.FrameEvent:
			gtx := app.NewContext(&ops, e)
			ui.layout(gtx)
			e.Frame(gtx.Ops)
		}
	}
}

// ---------- theme / language ----------

func (ui *UI) applyTheme() {
	if ui.dark {
		ui.th.Palette = material.Palette{
			Bg:         color.NRGBA{R: 0x14, G: 0x17, B: 0x1F, A: 0xFF},
			Fg:         color.NRGBA{R: 0xE6, G: 0xE9, B: 0xF0, A: 0xFF},
			ContrastBg: color.NRGBA{R: 0x3B, G: 0x7B, B: 0xF0, A: 0xFF},
			ContrastFg: color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF},
		}
	} else {
		ui.th.Palette = material.Palette{
			Bg:         color.NRGBA{R: 0xF5, G: 0xF6, B: 0xFA, A: 0xFF},
			Fg:         color.NRGBA{R: 0x1B, G: 0x1F, B: 0x2A, A: 0xFF},
			ContrastBg: color.NRGBA{R: 0x2F, G: 0x6F, B: 0xED, A: 0xFF},
			ContrastFg: color.NRGBA{R: 0xFF, G: 0xFF, B: 0xFF, A: 0xFF},
		}
	}
}

func (ui *UI) applyFont() {
	if curLang.Load() == 1 && ui.hasSys {
		ui.th.Face = systemTypeface
	} else {
		ui.th.Face = ""
	}
}

// ---------- shared state helpers ----------

func (ui *UI) isBusy() bool {
	ui.mu.Lock()
	defer ui.mu.Unlock()
	return ui.busy
}

func (ui *UI) appendLog(msg string) {
	ui.mu.Lock()
	ui.logs = append(ui.logs, "["+time.Now().Format("15:04:05")+"] "+msg)
	if len(ui.logs) > 500 {
		ui.logs = ui.logs[len(ui.logs)-500:]
	}
	ui.mu.Unlock()
	ui.win.Invalidate()
}

// progress shows a status message from a worker goroutine.
func (ui *UI) progress(msg string) {
	ui.mu.Lock()
	ui.status = msg
	ui.mu.Unlock()
	ui.win.Invalidate()
}

func (ui *UI) params() params {
	t := func(e *widget.Editor) string { return strings.TrimSpace(e.Text()) }
	return params{
		pages: t(&ui.pages), split: t(&ui.split), user: ui.userPW.Text(), owner: ui.ownerPW.Text(),
		nup: t(&ui.nup), wmText: ui.wmText.Text(), opacity: t(&ui.opacity), rot: t(&ui.rot), size: t(&ui.size),
		color: t(&ui.color), bg: t(&ui.bg), pos: t(&ui.pos), offx: t(&ui.offx), offy: t(&ui.offy),
		boxw: t(&ui.boxw), boxh: t(&ui.boxh), font: t(&ui.font),
		numfmt: t(&ui.numfmt), imgscale: t(&ui.imgscale), margins: t(&ui.crop),
		arDigits: ui.arDigits.Value, ocrlang: t(&ui.ocrLang), dpi: t(&ui.dpi),
	}
}

func (ui *UI) run(label string, p params, fn opFunc) {
	ui.mu.Lock()
	if ui.busy {
		ui.mu.Unlock()
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	ui.busy = true
	ui.cancel = cancel
	ui.status = label + " — " + tr("working")
	ui.mu.Unlock()
	ui.win.Invalidate()

	go func() {
		defer cancel()
		msg, err := fn(ctx, p)
		var line string
		switch {
		case err == nil:
			line = label + ": " + msg
		case errors.Is(err, explorer.ErrUserDecline), errors.Is(err, context.Canceled):
			line = label + ": " + tr("cancelled")
		default:
			line = label + " " + tr("failed") + ": " + err.Error()
		}
		ui.appendLog(line)
		ui.mu.Lock()
		ui.busy = false
		ui.cancel = nil
		ui.status = line
		ui.mu.Unlock()
		ui.win.Invalidate()
	}()
}

// ---------- layout ----------

func dp(v float32) unit.Dp { return unit.Dp(v) }

func (ui *UI) clk(key string) *widget.Clickable {
	b := ui.buttons[key]
	if b == nil {
		b = new(widget.Clickable)
		ui.buttons[key] = b
	}
	return b
}

func (ui *UI) btn(a act) layout.Widget {
	return func(gtx C) D {
		g := gtx
		if ui.isBusy() {
			g = gtx.Disabled()
		}
		b := ui.clk(a.key)
		if b.Clicked(g) {
			ui.run(tr(a.key), ui.params(), a.fn)
		}
		return material.Button(ui.th, b, tr(a.key)).Layout(g)
	}
}

func (ui *UI) field(label string, ed *widget.Editor, mask rune) layout.Widget {
	return func(gtx C) D {
		ed.SingleLine = true
		ed.Mask = mask
		border := ui.th.Fg
		border.A = 110
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(material.Caption(ui.th, label).Layout),
			layout.Rigid(func(gtx C) D {
				return widget.Border{Color: border, CornerRadius: dp(6), Width: dp(1)}.Layout(gtx, func(gtx C) D {
					return layout.UniformInset(dp(8)).Layout(gtx, material.Editor(ui.th, ed, "").Layout)
				})
			}),
		)
	}
}

// grid lays items out in equal-width columns.
func grid(gtx C, cols int, items []layout.Widget) D {
	if cols < 1 {
		cols = 1
	}
	var rows []layout.FlexChild
	for i := 0; i < len(items); i += cols {
		row := items[i:min(i+cols, len(items))]
		rows = append(rows, layout.Rigid(func(gtx C) D {
			cells := make([]layout.FlexChild, 0, cols)
			for c := 0; c < cols; c++ {
				if c < len(row) {
					w := row[c]
					cells = append(cells, layout.Flexed(1, func(gtx C) D {
						return layout.Inset{Right: dp(8), Bottom: dp(8)}.Layout(gtx, func(gtx C) D {
							gtx.Constraints.Min.X = gtx.Constraints.Max.X
							return w(gtx)
						})
					}))
				} else {
					cells = append(cells, layout.Flexed(1, func(gtx C) D { return D{} }))
				}
			}
			return layout.Flex{Axis: layout.Horizontal}.Layout(gtx, cells...)
		}))
	}
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx, rows...)
}

func (ui *UI) sections() []section {
	switch ui.tab {
	case 2:
		return []section{
			{"grp_to_pdf", []act{{"doc2pdf", ui.opDocToPDF}, {"img2pdf", ui.opImagesToPDF}}},
			{"grp_from_pdf", []act{{"pdf2docx", ui.opPDFToDocx}, {"pdf2txt", ui.opPDFToText}, {"pdf2img", ui.opPDFToImages},
				{"pdf2html", ui.opPDFToHTML}, {"extractimg", ui.opExtractImages}}},
			{"grp_ocr", []act{{"ocr_pdf", ui.ocrOp(true, false)}, {"ocr_txt", ui.ocrOp(false, true)}}},
		}
	case 3:
		return []section{
			{"grp_stamp", []act{{"wm_text", ui.opWatermark}, {"pagenum", ui.opPageNumbers}}},
			{"grp_edit", []act{{"add_text", ui.opAddText}, {"add_note", ui.opAddNote}, {"cover", ui.opCover}}},
			{"grp_img", []act{
				{"add_image", ui.addImageOp(imgDefaults{pos: "tr", scale: 0.25, opacity: 1}, "-image")},
				{"wm_image", ui.addImageOp(imgDefaults{pos: "c", scale: 0.5, opacity: 0.3}, "-watermarked")},
				{"sign", ui.addImageOp(imgDefaults{pos: "br", scale: 0.2, opacity: 1}, "-signed")},
			}},
			{"grp_forms", []act{{"form_export", ui.opFormExport}, {"form_fill", ui.opFormFill}}},
		}
	}
	return []section{
		{"grp_pages", []act{
			{"merge", ui.opMerge}, {"split", ui.opSplit}, {"extract", ui.opExtract}, {"remove", ui.opRemove},
			{"rot90", ui.rotateOp(90)}, {"rot180", ui.rotateOp(180)}, {"rot270", ui.rotateOp(270)},
			{"reverse", ui.opReverse}, {"reorder", ui.opReorder}, {"nup", ui.opNUp}, {"crop", ui.opCrop},
		}},
		{"grp_optimize", []act{{"optimize", ui.opOptimize}, {"validate", ui.opValidate}, {"info", ui.opInfo}, {"batch_opt", ui.opBatchOptimize}}},
		{"grp_security", []act{{"encrypt", ui.opEncrypt}, {"decrypt", ui.opDecrypt}}},
	}
}

func (ui *UI) layout(gtx C) D {
	// paint window background
	area := clip.Rect{Max: gtx.Constraints.Max}.Push(gtx.Ops)
	paint.Fill(gtx.Ops, ui.th.Bg)
	area.Pop()

	if ui.langBtn.Clicked(gtx) {
		curLang.Store(1 - curLang.Load())
		ui.applyFont()
		ui.mu.Lock()
		if !ui.busy {
			ui.status = tr("ready")
		}
		ui.mu.Unlock()
		saveConfig(config{Lang: int(curLang.Load()), Dark: ui.dark})
	}
	if ui.themeBtn.Clicked(gtx) {
		ui.dark = !ui.dark
		ui.applyTheme()
		saveConfig(config{Lang: int(curLang.Load()), Dark: ui.dark})
	}

	for i := range ui.tabBtns {
		if ui.tabBtns[i].Clicked(gtx) {
			ui.tab = i
			ui.page = 0
		}
	}
	if ui.helpBtn.Clicked(gtx) {
		ui.page = 1
	}
	if ui.aboutBtn.Clicked(gtx) {
		ui.page = 2
	}
	if ui.backBtn.Clicked(gtx) {
		ui.page = 0
	}

	return layout.UniformInset(dp(18)).Layout(gtx, func(gtx C) D {
		if ui.page != 0 {
			return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
				layout.Rigid(ui.header),
				layout.Flexed(1, ui.infoPage),
			)
		}
		body := ui.toolsBody
		if ui.tab == 1 {
			body = ui.arrangerView
		}
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(ui.header),
			layout.Rigid(ui.tabBar),
			layout.Flexed(1, body),
			layout.Rigid(ui.logPanel),
			layout.Rigid(ui.statusBar),
		)
	})
}

func (ui *UI) header(gtx C) D {
	themeLabel := tr("theme_light")
	if !ui.dark {
		themeLabel = tr("theme_dark")
	}
	return layout.Inset{Bottom: dp(10)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				s := gtx.Dp(dp(56))
				gtx.Constraints = layout.Exact(image.Pt(s, s))
				return layout.Inset{}.Layout(gtx, ui.logo.Layout)
			}),
			layout.Rigid(layout.Spacer{Width: dp(12)}.Layout),
			layout.Flexed(1, func(gtx C) D {
				return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
					layout.Rigid(material.H4(ui.th, tr("app_title")).Layout),
					layout.Rigid(material.Body2(ui.th, tr("subtitle")).Layout),
				)
			}),
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Right: dp(8)}.Layout(gtx, material.Button(ui.th, &ui.helpBtn, tr("help_btn")).Layout)
			}),
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Right: dp(8)}.Layout(gtx, material.Button(ui.th, &ui.aboutBtn, tr("about_btn")).Layout)
			}),
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Right: dp(8)}.Layout(gtx, material.Button(ui.th, &ui.themeBtn, themeLabel).Layout)
			}),
			layout.Rigid(material.Button(ui.th, &ui.langBtn, tr("lang_btn")).Layout),
		)
	})
}

func (ui *UI) cols(gtx C, minCell float32) int {
	return max(1, gtx.Constraints.Max.X/gtx.Dp(dp(minCell)))
}

func (ui *UI) tabBar(gtx C) D {
	keys := []string{"tab_tools", "tab_arrange", "tab_convert", "tab_edit"}
	items := make([]layout.Widget, len(keys))
	for i, k := range keys {
		i, k := i, k
		items[i] = func(gtx C) D {
			b := material.Button(ui.th, &ui.tabBtns[i], tr(k))
			if ui.tab != i {
				bg := ui.th.Fg
				bg.A = 40
				b.Background = bg
				b.Color = ui.th.Fg
			}
			return b.Layout(gtx)
		}
	}
	return grid(gtx, min(4, ui.cols(gtx, 150)), items)
}

// fieldWidgets are the input fields that belong to the current tab.
func (ui *UI) fieldWidgets() []layout.Widget {
	switch ui.tab {
	case 2:
		return []layout.Widget{
			ui.field(tr("f_font"), &ui.font, 0), ui.field(tr("f_size"), &ui.size, 0),
			ui.field(tr("f_dpi"), &ui.dpi, 0), ui.field(tr("f_ocrlang"), &ui.ocrLang, 0),
		}
	case 3:
		return []layout.Widget{
			ui.field(tr("f_pages"), &ui.pages, 0), ui.field(tr("f_wm"), &ui.wmText, 0),
			ui.field(tr("f_size"), &ui.size, 0), ui.field(tr("f_color"), &ui.color, 0),
			ui.field(tr("f_bg"), &ui.bg, 0), ui.field(tr("f_pos"), &ui.pos, 0),
			ui.field(tr("f_offx"), &ui.offx, 0), ui.field(tr("f_offy"), &ui.offy, 0),
			ui.field(tr("f_boxw"), &ui.boxw, 0), ui.field(tr("f_boxh"), &ui.boxh, 0),
			ui.field(tr("f_font"), &ui.font, 0), ui.field(tr("f_opacity"), &ui.opacity, 0),
			ui.field(tr("f_rot"), &ui.rot, 0), ui.field(tr("f_imgscale"), &ui.imgscale, 0),
			ui.field(tr("f_numfmt"), &ui.numfmt, 0),
			func(gtx C) D { return material.CheckBox(ui.th, &ui.arDigits, tr("f_ardigits")).Layout(gtx) },
		}
	}
	return []layout.Widget{
		ui.field(tr("f_pages"), &ui.pages, 0), ui.field(tr("f_split"), &ui.split, 0),
		ui.field(tr("f_nup"), &ui.nup, 0), ui.field(tr("f_crop"), &ui.crop, 0),
		ui.field(tr("f_user"), &ui.userPW, '•'), ui.field(tr("f_owner"), &ui.ownerPW, '•'),
	}
}

func (ui *UI) sectionView(gtx C, s section) D {
	items := make([]layout.Widget, 0, len(s.acts))
	for _, a := range s.acts {
		items = append(items, ui.btn(a))
	}
	return layout.Inset{Top: dp(6), Bottom: dp(6)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
			layout.Rigid(func(gtx C) D {
				return layout.Inset{Bottom: dp(8)}.Layout(gtx, material.H6(ui.th, tr(s.key)).Layout)
			}),
			layout.Rigid(func(gtx C) D { return grid(gtx, ui.cols(gtx, 190), items) }),
		)
	})
}

// queuePanel is the ordered merge list: add files, reorder with the arrows,
// remove entries, then merge them in exactly that order.
func (ui *UI) queuePanel(gtx C) D {
	busy := ui.isBusy()
	g := gtx
	if busy {
		g = gtx.Disabled()
	}
	q := ui.queueSnapshot()
	for i := range q {
		if ui.clk(fmt.Sprintf("q%d-up", i)).Clicked(g) {
			ui.moveQueue(i, -1)
			ui.win.Invalidate()
		}
		if ui.clk(fmt.Sprintf("q%d-dn", i)).Clicked(g) {
			ui.moveQueue(i, 1)
			ui.win.Invalidate()
		}
		if ui.clk(fmt.Sprintf("q%d-rm", i)).Clicked(g) {
			ui.removeQueue(i)
			ui.win.Invalidate()
		}
	}

	acts := []layout.Widget{
		ui.btn(act{"q_add", ui.opQueueAdd}), ui.btn(act{"q_sort", ui.opQueueSort}),
		ui.btn(act{"q_clear", ui.opQueueClear}), ui.btn(act{"q_merge", ui.opQueueMerge}),
	}
	children := []layout.FlexChild{
		layout.Rigid(func(gtx C) D {
			return layout.Inset{Bottom: dp(8)}.Layout(gtx, material.H6(ui.th, tr("grp_queue")).Layout)
		}),
		layout.Rigid(func(gtx C) D { return grid(gtx, ui.cols(gtx, 190), acts) }),
	}
	if len(q) == 0 {
		children = append(children, layout.Rigid(material.Body2(ui.th, tr("q_empty")).Layout))
	}
	small := func(key, label string) layout.Widget {
		return func(gtx C) D {
			gg := gtx
			if busy {
				gg = gtx.Disabled()
			}
			return layout.Inset{Left: dp(6)}.Layout(gg, material.Button(ui.th, ui.clk(key), label).Layout)
		}
	}
	for i, p := range q {
		i, p := i, p
		children = append(children, layout.Rigid(func(gtx C) D {
			return layout.Inset{Top: dp(4)}.Layout(gtx, func(gtx C) D {
				return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
					layout.Flexed(1, material.Body2(ui.th, fmt.Sprintf("%d. %s", i+1, filepath.Base(p))).Layout),
					layout.Rigid(small(fmt.Sprintf("q%d-up", i), "↑")),
					layout.Rigid(small(fmt.Sprintf("q%d-dn", i), "↓")),
					layout.Rigid(small(fmt.Sprintf("q%d-rm", i), "×")),
				)
			})
		}))
	}
	return layout.Inset{Top: dp(6), Bottom: dp(6)}.Layout(gtx, func(gtx C) D {
		return layout.Flex{Axis: layout.Vertical}.Layout(gtx, children...)
	})
}

func (ui *UI) toolsBody(gtx C) D {
	var rows []layout.Widget
	fields := ui.fieldWidgets()
	rows = append(rows, func(gtx C) D {
		return layout.Inset{Bottom: dp(8)}.Layout(gtx, func(gtx C) D {
			return grid(gtx, min(4, ui.cols(gtx, 200)), fields)
		})
	})
	for _, s := range ui.sections() {
		s := s
		rows = append(rows, func(gtx C) D { return ui.sectionView(gtx, s) })
		if ui.tab == 0 && s.key == "grp_pages" {
			rows = append(rows, ui.queuePanel) // the merge queue goes right after "Pages"
		}
	}
	return material.List(ui.th, &ui.mainList).Layout(gtx, len(rows), func(gtx C, i int) D {
		return rows[i](gtx)
	})
}

func (ui *UI) logPanel(gtx C) D {
	ui.mu.Lock()
	lines := append([]string(nil), ui.logs...)
	ui.mu.Unlock()

	if ui.clearBtn.Clicked(gtx) {
		ui.mu.Lock()
		ui.logs = nil
		ui.mu.Unlock()
	}
	if ui.copyBtn.Clicked(gtx) {
		gtx.Execute(clipboard.WriteCmd{
			Type: "application/text",
			Data: io.NopCloser(strings.NewReader(strings.Join(lines, "\n"))),
		})
	}

	h := min(gtx.Dp(dp(120)), gtx.Constraints.Max.Y)
	return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
		layout.Rigid(func(gtx C) D {
			return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx,
				layout.Flexed(1, material.Subtitle2(ui.th, tr("log_title")).Layout),
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Right: dp(8)}.Layout(gtx, material.Button(ui.th, &ui.copyBtn, tr("copy")).Layout)
				}),
				layout.Rigid(material.Button(ui.th, &ui.clearBtn, tr("clear")).Layout),
			)
		}),
		layout.Rigid(func(gtx C) D {
			gtx.Constraints.Min.Y = h
			gtx.Constraints.Max.Y = h
			border := ui.th.Fg
			border.A = 90
			return widget.Border{Color: border, CornerRadius: dp(6), Width: dp(1)}.Layout(gtx, func(gtx C) D {
				return layout.UniformInset(dp(8)).Layout(gtx, func(gtx C) D {
					gtx.Constraints.Min = gtx.Constraints.Max
					return material.List(ui.th, &ui.logList).Layout(gtx, len(lines), func(gtx C, i int) D {
						return material.Body2(ui.th, lines[i]).Layout(gtx)
					})
				})
			})
		}),
	)
}

func (ui *UI) statusBar(gtx C) D {
	ui.mu.Lock()
	status, busy, last := ui.status, ui.busy, ui.lastOut
	ui.mu.Unlock()

	if ui.openBtn.Clicked(gtx) && last != "" {
		openFolder(last)
	}

	if ui.cancelBtn.Clicked(gtx) {
		ui.mu.Lock()
		if ui.cancel != nil {
			ui.cancel()
		}
		ui.mu.Unlock()
	}

	return layout.Inset{Top: dp(10)}.Layout(gtx, func(gtx C) D {
		children := []layout.FlexChild{
			layout.Flexed(1, material.Body2(ui.th, status).Layout),
		}
		if busy {
			children = append(children,
				layout.Rigid(func(gtx C) D {
					s := gtx.Dp(dp(24))
					gtx.Constraints = layout.Exact(image.Pt(s, s))
					return material.Loader(ui.th).Layout(gtx)
				}),
				layout.Rigid(layout.Spacer{Width: dp(8)}.Layout),
				layout.Rigid(material.Button(ui.th, &ui.cancelBtn, tr("cancel")).Layout),
			)
		}
		if !busy && last != "" {
			children = append(children,
				layout.Rigid(func(gtx C) D {
					return layout.Inset{Left: dp(8)}.Layout(gtx, material.Button(ui.th, &ui.openBtn, tr("open_folder")).Layout)
				}),
			)
		}
		return layout.Flex{Axis: layout.Horizontal, Alignment: layout.Middle}.Layout(gtx, children...)
	})
}

// infoPage shows the Help or About screen.
func (ui *UI) infoPage(gtx C) D {
	if ui.urlBtn.Clicked(gtx) {
		openURL(projectURL)
	}
	var rows []layout.Widget
	rows = append(rows, func(gtx C) D {
		return layout.Inset{Bottom: dp(12)}.Layout(gtx, material.Button(ui.th, &ui.backBtn, tr("back")).Layout)
	})

	if ui.page == 1 {
		rows = append(rows, func(gtx C) D {
			return layout.Inset{Bottom: dp(12)}.Layout(gtx, material.H5(ui.th, tr("help_title")).Layout)
		})
		for _, k := range []string{"h1", "h2", "h3", "h4", "h5", "h6", "h7", "h8", "h9", "h10", "h11", "h12", "h13", "h14", "h15"} {
			k := k
			rows = append(rows, func(gtx C) D {
				return layout.Inset{Bottom: dp(14)}.Layout(gtx, func(gtx C) D {
					return layout.Flex{Axis: layout.Vertical}.Layout(gtx,
						layout.Rigid(material.H6(ui.th, tr(k+"_t")).Layout),
						layout.Rigid(layout.Spacer{Height: dp(4)}.Layout),
						layout.Rigid(material.Body1(ui.th, tr(k+"_b")).Layout),
					)
				})
			})
		}
	} else {
		line := func(w layout.Widget) layout.Widget {
			return func(gtx C) D { return layout.Inset{Bottom: dp(10)}.Layout(gtx, w) }
		}
		rows = append(rows,
			func(gtx C) D {
				return layout.Center.Layout(gtx, func(gtx C) D {
					s := gtx.Dp(dp(128))
					gtx.Constraints = layout.Exact(image.Pt(s, s))
					return ui.logo.Layout(gtx)
				})
			},
			line(func(gtx C) D { return layout.Center.Layout(gtx, material.H4(ui.th, tr("app_title")).Layout) }),
			line(func(gtx C) D {
				return layout.Center.Layout(gtx, material.Body1(ui.th, "v"+appVersion+"  ·  "+runtime.GOOS+"/"+runtime.GOARCH+"  ·  "+runtime.Version()).Layout)
			}),
			line(func(gtx C) D { return layout.Center.Layout(gtx, material.Body1(ui.th, tr("about_line1")).Layout) }),
			line(material.Body2(ui.th, tr("about_line2")).Layout),
			line(material.Body2(ui.th, tr("about_line3")).Layout),
			line(func(gtx C) D {
				return layout.Center.Layout(gtx, material.Button(ui.th, &ui.urlBtn, tr("open_site")).Layout)
			}),
		)
	}
	return material.List(ui.th, &ui.pageList).Layout(gtx, len(rows), func(gtx C, i int) D { return rows[i](gtx) })
}
