package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
)

// params is a snapshot of the input fields, taken on the UI goroutine when a
// button is clicked (widget.Editor is not safe to read from other goroutines).
type params struct {
	pages, split, user, owner  string
	wmText, opacity, rot, size string
	nup                        string

	// stamp / edit
	color, bg, pos, offx, offy, boxw, boxh, font string
	numfmt, imgscale, margins                    string
	arDigits                                     bool

	// convert / OCR
	ocrlang, dpi string
}

type opFunc func(ctx context.Context, p params) (string, error)

// ---------- file dialog helpers ----------

func fileName(f any) (string, bool) {
	if n, ok := f.(interface{ Name() string }); ok {
		return n.Name(), true
	}
	return "", false
}

func (ui *UI) chooseOne(ext ...string) (string, error) {
	f, err := ui.exp.ChooseFile(ext...)
	if err != nil {
		return "", err
	}
	defer f.Close()
	p, ok := fileName(f)
	if !ok {
		return "", errors.New(tr("err_nofile"))
	}
	return p, nil
}

func (ui *UI) chooseMany(ext ...string) ([]string, error) {
	fs, err := ui.exp.ChooseFiles(ext...)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(fs))
	for _, f := range fs {
		if p, ok := fileName(f); ok {
			out = append(out, p)
		}
		f.Close()
	}
	return out, nil
}

// process runs fn against a temporary output file, then asks the user where to
// save it. The result is produced first so that choosing the input file as the
// destination can never destroy the data before it has been written.
func (ui *UI) process(prefix, suggest string, fn func(tmp string) error) (string, error) {
	return ui.processExt(prefix, ".pdf", suggest, fn)
}

// processExt is process for any file type (ext includes the dot).
func (ui *UI) processExt(prefix, ext, suggest string, fn func(tmp string) error) (string, error) {
	f, err := os.CreateTemp("", "helwan-"+prefix+"-*"+ext)
	if err != nil {
		return "", err
	}
	tmp := f.Name()
	f.Close()
	defer os.Remove(tmp)

	if err := fn(tmp); err != nil {
		return "", err
	}
	return ui.export(tmp, suggest)
}

func (ui *UI) export(tmp, suggest string) (string, error) {
	dst, err := ui.exp.CreateFile(suggest)
	if err != nil {
		return "", err
	}
	src, err := os.Open(tmp)
	if err != nil {
		dst.Close()
		return "", err
	}
	defer src.Close()
	if _, err := io.Copy(dst, src); err != nil {
		dst.Close()
		return "", err
	}
	if err := dst.Close(); err != nil {
		return "", err
	}
	if p, ok := fileName(dst); ok {
		ui.setLast(p)
		return p, nil
	}
	return suggest, nil
}

// ---------- small helpers ----------

func stem(path string) string {
	return strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
}

func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGT"[exp])
}

func parseInt(s string, lo, hi int, fieldKey string) (int, error) {
	v, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil {
		return 0, errors.New(tr("err_number") + tr(fieldKey))
	}
	if v < lo || v > hi {
		return 0, errors.New(tr("err_range") + tr(fieldKey))
	}
	return v, nil
}

func parseFloat(s string, lo, hi float64, fieldKey string) (float64, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err != nil {
		return 0, errors.New(tr("err_number") + tr(fieldKey))
	}
	if v < lo || v > hi {
		return 0, errors.New(tr("err_range") + tr(fieldKey))
	}
	return v, nil
}

func isLatin(s string) bool {
	for _, r := range s {
		if r > 0xFF {
			return false
		}
	}
	return true
}

func countFiles(dir string) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() {
			n++
		}
	}
	return n
}

// savedMsg is the common "done" message for operations producing one PDF.
func savedMsg(path string) string { return fmt.Sprintf(tr("msg_saved"), path) }

// singleOp is the shape shared by every "pick one PDF -> produce one PDF" action.
func (ui *UI) singleOp(prefix, suffix string, run func(in, tmp string) error) (string, error) {
	in, err := ui.chooseOne(".pdf")
	if err != nil {
		return "", err
	}
	out, err := ui.process(prefix, stem(in)+suffix+".pdf", func(tmp string) error { return run(in, tmp) })
	if err != nil {
		return "", err
	}
	return savedMsg(out), nil
}

// ---------- operations ----------

func (ui *UI) opMerge(ctx context.Context, p params) (string, error) {
	files, err := ui.chooseMany(".pdf")
	if err != nil {
		return "", err
	}
	if len(files) < 2 {
		return "", errors.New(tr("err_two"))
	}
	out, err := ui.process("merge", "merged.pdf", func(tmp string) error { return mergePDF(ctx, files, tmp) })
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(tr("msg_merged"), len(files), out), nil
}

func (ui *UI) opSplit(ctx context.Context, p params) (string, error) {
	span, err := strconv.Atoi(p.split)
	if err != nil || span < 1 {
		return "", errors.New(tr("err_split"))
	}
	in, err := ui.chooseOne(".pdf")
	if err != nil {
		return "", err
	}
	dir := filepath.Join(filepath.Dir(in), stem(in)+"-split")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := splitPDF(ctx, in, dir, span); err != nil {
		return "", err
	}
	ui.setLast(dir)
	return fmt.Sprintf(tr("msg_split"), countFiles(dir), dir), nil
}

func (ui *UI) opExtract(ctx context.Context, p params) (string, error) {
	if p.pages == "" {
		return "", errors.New(tr("err_pages"))
	}
	return ui.singleOp("extract", "-extracted", func(in, tmp string) error {
		return extractPages(ctx, in, tmp, p.pages)
	})
}

func (ui *UI) opRemove(ctx context.Context, p params) (string, error) {
	if p.pages == "" {
		return "", errors.New(tr("err_pages"))
	}
	return ui.singleOp("remove", "-trimmed", func(in, tmp string) error {
		return removePages(ctx, in, tmp, p.pages)
	})
}

func (ui *UI) rotateOp(deg int) opFunc {
	return func(ctx context.Context, p params) (string, error) {
		return ui.singleOp("rotate", fmt.Sprintf("-rotated-%d", deg), func(in, tmp string) error {
			return rotatePDF(ctx, in, tmp, deg, p.pages) // empty pages field = whole document
		})
	}
}

func (ui *UI) opOptimize(ctx context.Context, p params) (string, error) {
	in, err := ui.chooseOne(".pdf")
	if err != nil {
		return "", err
	}
	var after int64
	out, err := ui.process("optimize", stem(in)+"-optimized.pdf", func(tmp string) error {
		if err := optimizePDF(ctx, in, tmp); err != nil {
			return err
		}
		if st, err := os.Stat(tmp); err == nil {
			after = st.Size()
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	st, err := os.Stat(in)
	if err != nil || st.Size() == 0 {
		return savedMsg(out), nil
	}
	diff := 100 - float64(after)*100/float64(st.Size())
	return fmt.Sprintf(tr("msg_optimized"), humanSize(st.Size()), humanSize(after), fmt.Sprintf("%+.0f%%", -diff), out), nil
}

func (ui *UI) opValidate(ctx context.Context, p params) (string, error) {
	in, err := ui.chooseOne(".pdf")
	if err != nil {
		return "", err
	}
	if err := validatePDF(ctx, in); err != nil {
		return "", err
	}
	return fmt.Sprintf(tr("msg_valid"), filepath.Base(in)), nil
}

func (ui *UI) opInfo(ctx context.Context, p params) (string, error) {
	in, err := ui.chooseOne(".pdf")
	if err != nil {
		return "", err
	}
	lines, err := infoPDF(ctx, in)
	if err != nil {
		return "", err
	}
	ui.appendLog("── " + filepath.Base(in) + " ──")
	for _, l := range lines {
		ui.appendLog(l)
	}
	return filepath.Base(in), nil
}

func (ui *UI) opEncrypt(ctx context.Context, p params) (string, error) {
	if p.user == "" {
		return "", errors.New(tr("err_password"))
	}
	owner := p.owner
	if owner == "" {
		owner = p.user
	}
	return ui.singleOp("encrypt", "-protected", func(in, tmp string) error {
		return encryptPDF(ctx, in, tmp, p.user, owner)
	})
}

func (ui *UI) opDecrypt(ctx context.Context, p params) (string, error) {
	if p.user == "" {
		return "", errors.New(tr("err_password"))
	}
	return ui.singleOp("decrypt", "-decrypted", func(in, tmp string) error {
		return decryptPDF(ctx, in, tmp, p.user)
	})
}

func (ui *UI) opImagesToPDF(ctx context.Context, p params) (string, error) {
	files, err := ui.chooseMany(".png", ".jpg", ".jpeg", ".tif", ".tiff")
	if err != nil {
		return "", err
	}
	if len(files) == 0 {
		return "", errors.New(tr("err_none"))
	}
	out, err := ui.process("images", "images.pdf", func(tmp string) error { return imagesToPDF(ctx, files, tmp) })
	if err != nil {
		return "", err
	}
	return savedMsg(out), nil
}

func (ui *UI) opExtractImages(ctx context.Context, p params) (string, error) {
	in, err := ui.chooseOne(".pdf")
	if err != nil {
		return "", err
	}
	dir := filepath.Join(filepath.Dir(in), stem(in)+"-images")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	if err := extractImages(ctx, in, dir); err != nil {
		return "", err
	}
	ui.setLast(dir)
	return fmt.Sprintf(tr("msg_images"), countFiles(dir), dir), nil
}

// ---------- last output / open folder ----------

func (ui *UI) setLast(path string) {
	ui.mu.Lock()
	ui.lastOut = path
	ui.mu.Unlock()
}

// openFolder shows the folder of path in the system file manager.
func openFolder(path string) {
	dir := path
	if st, err := os.Stat(path); err != nil || !st.IsDir() {
		dir = filepath.Dir(path)
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("explorer", dir)
	case "darwin":
		cmd = exec.Command("open", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	_ = cmd.Start()
}

// ---------- merge queue ----------

func (ui *UI) queueSnapshot() []string {
	ui.mu.Lock()
	defer ui.mu.Unlock()
	return append([]string(nil), ui.queue...)
}

func (ui *UI) moveQueue(i, d int) {
	ui.mu.Lock()
	defer ui.mu.Unlock()
	j := i + d
	if i < 0 || i >= len(ui.queue) || j < 0 || j >= len(ui.queue) {
		return
	}
	ui.queue[i], ui.queue[j] = ui.queue[j], ui.queue[i]
}

func (ui *UI) removeQueue(i int) {
	ui.mu.Lock()
	defer ui.mu.Unlock()
	if i >= 0 && i < len(ui.queue) {
		ui.queue = append(ui.queue[:i], ui.queue[i+1:]...)
	}
}

func (ui *UI) opQueueAdd(ctx context.Context, p params) (string, error) {
	files, err := ui.chooseMany(".pdf")
	if err != nil {
		return "", err
	}
	ui.mu.Lock()
	ui.queue = append(ui.queue, files...)
	n := len(ui.queue)
	ui.mu.Unlock()
	return fmt.Sprintf(tr("msg_queue_add"), len(files), n), nil
}

func (ui *UI) opQueueSort(ctx context.Context, p params) (string, error) {
	ui.mu.Lock()
	defer ui.mu.Unlock()
	sort.SliceStable(ui.queue, func(a, b int) bool {
		return strings.ToLower(filepath.Base(ui.queue[a])) < strings.ToLower(filepath.Base(ui.queue[b]))
	})
	return fmt.Sprintf(tr("msg_queue_n"), len(ui.queue)), nil
}

func (ui *UI) opQueueClear(ctx context.Context, p params) (string, error) {
	ui.mu.Lock()
	defer ui.mu.Unlock()
	ui.queue = nil
	return fmt.Sprintf(tr("msg_queue_n"), 0), nil
}

func (ui *UI) opQueueMerge(ctx context.Context, p params) (string, error) {
	files := ui.queueSnapshot()
	if len(files) < 2 {
		return "", errors.New(tr("err_queue"))
	}
	out, err := ui.process("merge", "merged.pdf", func(tmp string) error { return mergePDF(ctx, files, tmp) })
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(tr("msg_merged"), len(files), out), nil
}

// ---------- page order, n-up, batch ----------

func (ui *UI) opReverse(ctx context.Context, p params) (string, error) {
	in, err := ui.chooseOne(".pdf")
	if err != nil {
		return "", err
	}
	n, err := pageCount(ctx, in)
	if err != nil {
		return "", err
	}
	parts := make([]string, 0, n)
	for i := n; i >= 1; i-- {
		parts = append(parts, strconv.Itoa(i))
	}
	out, err := ui.process("reverse", stem(in)+"-reversed.pdf", func(tmp string) error {
		return collectPDF(ctx, in, tmp, strings.Join(parts, ","))
	})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf(tr("msg_reordered"), n, out), nil
}

// opReorder builds the output from the pages field in the order typed, e.g. "3,1,2".
func (ui *UI) opReorder(ctx context.Context, p params) (string, error) {
	if p.pages == "" {
		return "", errors.New(tr("err_pages"))
	}
	return ui.singleOp("reorder", "-reordered", func(in, tmp string) error {
		return collectPDF(ctx, in, tmp, p.pages)
	})
}

func (ui *UI) opNUp(ctx context.Context, p params) (string, error) {
	n, err := strconv.Atoi(p.nup)
	if err != nil {
		return "", errors.New(tr("err_nup"))
	}
	switch n {
	case 2, 3, 4, 8, 9, 12, 16:
	default:
		return "", errors.New(tr("err_nup"))
	}
	return ui.singleOp("nup", fmt.Sprintf("-%dup", n), func(in, tmp string) error {
		return nupPDF(ctx, in, tmp, n)
	})
}

// opBatchOptimize compresses many files in one go; results are written next to
// each original as <name>-optimized.pdf (the file dialog cannot pick a folder).
func (ui *UI) opBatchOptimize(ctx context.Context, p params) (string, error) {
	files, err := ui.chooseMany(".pdf")
	if err != nil {
		return "", err
	}
	if len(files) == 0 {
		return "", errors.New(tr("err_two"))
	}
	var saved int64
	ok := 0
	for _, in := range files {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		out := filepath.Join(filepath.Dir(in), stem(in)+"-optimized.pdf")
		if err := optimizePDF(ctx, in, out); err != nil {
			ui.appendLog(filepath.Base(in) + ": " + err.Error())
			os.Remove(out)
			continue
		}
		ok++
		a, errA := os.Stat(in)
		b, errB := os.Stat(out)
		if errA == nil && errB == nil && a.Size() > b.Size() {
			saved += a.Size() - b.Size()
		}
		ui.setLast(out)
	}
	return fmt.Sprintf(tr("msg_batch"), ok, len(files), humanSize(saved)), nil
}

func openURL(url string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "windows":
		cmd = exec.Command("rundll32", "url.dll,FileProtocolHandler", url)
	case "darwin":
		cmd = exec.Command("open", url)
	default:
		cmd = exec.Command("xdg-open", url)
	}
	_ = cmd.Start()
}
