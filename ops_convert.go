package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// uniquePath returns path, or path with -1, -2 ... added if it already exists.
func uniquePath(path string) string {
	if _, err := os.Stat(path); err != nil {
		return path
	}
	ext := filepath.Ext(path)
	base := strings.TrimSuffix(path, ext)
	for i := 1; ; i++ {
		cand := fmt.Sprintf("%s-%d%s", base, i, ext)
		if _, err := os.Stat(cand); err != nil {
			return cand
		}
	}
}

func officeFilter() []string {
	var l []string
	for e := range officeExts {
		l = append(l, e)
	}
	return l
}

// ---------- documents -> PDF ----------

func (ui *UI) opDocToPDF(ctx context.Context, p params) (string, error) {
	size, err := numOr(p.size, 12, 6, 72, "f_size")
	if err != nil {
		return "", err
	}
	files, err := ui.chooseMany(officeFilter()...)
	if err != nil {
		return "", err
	}
	if len(files) == 0 {
		return "", errors.New(tr("err_nofile"))
	}
	work, err := os.MkdirTemp("", "helwan-conv-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(work)

	if len(files) == 1 {
		ui.progress(tr("msg_converting"))
		pdf, err := officeToPDF(ctx, files[0], work, strings.TrimSpace(p.font), size)
		if err != nil {
			return "", err
		}
		out, err := ui.export(pdf, stem(files[0])+".pdf")
		if err != nil {
			return "", err
		}
		return savedMsg(out), nil
	}
	ok := 0
	for i, f := range files {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		ui.progress(fmt.Sprintf("%d/%d  %s", i+1, len(files), filepath.Base(f)))
		pdf, err := officeToPDF(ctx, f, work, strings.TrimSpace(p.font), size)
		if err != nil {
			ui.appendLog(filepath.Base(f) + ": " + err.Error())
			continue
		}
		dst := uniquePath(filepath.Join(filepath.Dir(f), stem(f)+".pdf"))
		if err := copyFile(pdf, dst); err != nil {
			ui.appendLog(filepath.Base(f) + ": " + err.Error())
			continue
		}
		ui.setLast(dst)
		ok++
	}
	return fmt.Sprintf(tr("msg_batch_conv"), ok, len(files)), nil
}

// ---------- PDF -> other formats ----------

func (ui *UI) opPDFToDocx(ctx context.Context, p params) (string, error) {
	in, err := ui.chooseOne(".pdf")
	if err != nil {
		return "", err
	}
	work, err := os.MkdirTemp("", "helwan-conv-*")
	if err != nil {
		return "", err
	}
	defer os.RemoveAll(work)
	ui.progress(tr("msg_converting"))
	docx, err := pdfToDocx(ctx, in, work)
	if err != nil {
		return "", err
	}
	out, err := ui.export(docx, stem(in)+".docx")
	if err != nil {
		return "", err
	}
	return savedMsg(out) + "  (" + tr("msg_approx") + ")", nil
}

func (ui *UI) opPDFToText(ctx context.Context, p params) (string, error) {
	in, err := ui.chooseOne(".pdf")
	if err != nil {
		return "", err
	}
	out, err := ui.processExt("totext", ".txt", stem(in)+".txt", func(tmp string) error {
		return pdfToText(ctx, in, tmp)
	})
	if err != nil {
		return "", err
	}
	return savedMsg(out), nil
}

func (ui *UI) opPDFToImages(ctx context.Context, p params) (string, error) {
	dpi, err := numOr(p.dpi, 150, 50, 600, "f_dpi")
	if err != nil {
		return "", err
	}
	in, err := ui.chooseOne(".pdf")
	if err != nil {
		return "", err
	}
	dir := filepath.Join(filepath.Dir(in), stem(in)+"-pages")
	ui.progress(tr("msg_converting"))
	n, err := pdfToImages(ctx, in, dir, int(dpi), false)
	if err != nil {
		return "", err
	}
	ui.setLast(dir)
	return fmt.Sprintf(tr("msg_pages_img"), n, dir), nil
}

func (ui *UI) opPDFToHTML(ctx context.Context, p params) (string, error) {
	in, err := ui.chooseOne(".pdf")
	if err != nil {
		return "", err
	}
	dir := filepath.Join(filepath.Dir(in), stem(in)+"-html")
	ui.progress(tr("msg_converting"))
	html, err := pdfToHTML(ctx, in, dir)
	if err != nil {
		return "", err
	}
	ui.setLast(html)
	return savedMsg(html), nil
}

// ---------- OCR ----------

func (ui *UI) ocrOp(wantPDF, wantText bool) opFunc {
	return func(ctx context.Context, p params) (string, error) {
		files, err := ui.chooseMany(".pdf", ".png", ".jpg", ".jpeg", ".tif", ".tiff", ".bmp")
		if err != nil {
			return "", err
		}
		if len(files) == 0 {
			return "", errors.New(tr("err_nofile"))
		}
		pdfs := 0
		for _, f := range files {
			if strings.EqualFold(filepath.Ext(f), ".pdf") {
				pdfs++
			}
		}
		if pdfs > 0 && len(files) != 1 {
			return "", errors.New(tr("err_ocr_input"))
		}
		lang := strings.TrimSpace(p.ocrlang)
		if lang == "" {
			lang = "ara+eng"
		}
		work, err := os.MkdirTemp("", "helwan-ocr-*")
		if err != nil {
			return "", err
		}
		defer os.RemoveAll(work)

		res, err := runOCR(ctx, files, lang, work, wantPDF, wantText, ui.progress)
		if err != nil {
			return "", err
		}
		var parts []string
		if res.PDF != "" {
			out, err := ui.export(res.PDF, stem(files[0])+"-ocr.pdf")
			if err != nil {
				return "", err
			}
			parts = append(parts, out)
		}
		if res.Text != "" {
			out, err := ui.export(res.Text, stem(files[0])+"-ocr.txt")
			if err != nil {
				return "", err
			}
			parts = append(parts, out)
		}
		return fmt.Sprintf(tr("msg_ocr"), res.Pages, strings.Join(parts, "  +  ")), nil
	}
}
