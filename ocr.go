package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

var ocrImageExts = map[string]bool{".png": true, ".jpg": true, ".jpeg": true, ".tif": true, ".tiff": true, ".bmp": true}

// ocrLangs returns the language codes Tesseract has data for.
func ocrLangs(ctx context.Context) ([]string, error) {
	bin, err := needTool("tesseract")
	if err != nil {
		return nil, err
	}
	out, err := runTool(ctx, bin, "--list-langs")
	if err != nil {
		return nil, err
	}
	var langs []string
	for i, ln := range strings.Split(strings.ReplaceAll(out, "\r", ""), "\n") {
		ln = strings.TrimSpace(ln)
		if i == 0 || ln == "" || strings.HasPrefix(ln, "List of") {
			continue
		}
		langs = append(langs, ln)
	}
	return langs, nil
}

// checkOCRLang verifies that every language in "ara+eng" is installed.
func checkOCRLang(ctx context.Context, lang string) error {
	have, err := ocrLangs(ctx)
	if err != nil {
		return err
	}
	set := map[string]bool{}
	for _, l := range have {
		set[l] = true
	}
	var missing []string
	for _, l := range strings.Split(lang, "+") {
		if l = strings.TrimSpace(l); l != "" && !set[l] {
			missing = append(missing, l)
		}
	}
	if len(missing) > 0 {
		return fmt.Errorf("Tesseract has no language data for: %s (installed: %s). Install the matching package, e.g. tesseract-data-%s / tesseract-ocr-%s",
			strings.Join(missing, ", "), strings.Join(have, ", "), missing[0], missing[0])
	}
	return nil
}

// ocrResult holds the produced files (empty string = not requested).
type ocrResult struct {
	PDF, Text string
	Pages     int
}

// runOCR recognises text in a scanned PDF or in images. Pages become a
// searchable PDF (invisible text layer under the original picture) and/or a
// plain text file. work must be an empty scratch directory.
func runOCR(ctx context.Context, inputs []string, lang, work string, wantPDF, wantText bool, progress func(string)) (ocrResult, error) {
	var res ocrResult
	if lang == "" {
		lang = "ara+eng"
	}
	tess, err := needTool("tesseract")
	if err != nil {
		return res, err
	}
	if err := checkOCRLang(ctx, lang); err != nil {
		return res, err
	}
	if err := os.MkdirAll(work, 0o755); err != nil {
		return res, err
	}

	var images []string
	extra := []string{}
	if len(inputs) == 1 && strings.EqualFold(filepath.Ext(inputs[0]), ".pdf") {
		ppm, err := needTool("pdftoppm")
		if err != nil {
			return res, err
		}
		progress("rendering pages…")
		if _, err := runTool(ctx, ppm, "-r", "300", "-png", inputs[0], filepath.Join(work, "pg")); err != nil {
			return res, err
		}
		images, err = sortedGlob(filepath.Join(work, "pg-*.png"))
		if err != nil {
			return res, err
		}
		extra = []string{"--dpi", "300"}
	} else {
		images = inputs
	}
	if len(images) == 0 {
		return res, errNoOutput
	}

	var pdfs, txts []string
	for i, img := range images {
		if err := ctx.Err(); err != nil {
			return res, err
		}
		progress(fmt.Sprintf("OCR %d/%d…", i+1, len(images)))
		base := filepath.Join(work, fmt.Sprintf("o-%05d", i+1))
		args := []string{img, base, "-l", lang}
		args = append(args, extra...)
		args = append(args, "pdf", "txt")
		if _, err := runTool(ctx, tess, args...); err != nil {
			return res, err
		}
		pdfs = append(pdfs, base+".pdf")
		txts = append(txts, base+".txt")
	}
	res.Pages = len(images)

	if wantPDF {
		res.PDF = filepath.Join(work, "result.pdf")
		if len(pdfs) == 1 {
			data, err := os.ReadFile(pdfs[0])
			if err != nil {
				return res, err
			}
			if err := os.WriteFile(res.PDF, data, 0o644); err != nil {
				return res, err
			}
		} else {
			progress("merging pages…")
			if err := mergePDF(ctx, pdfs, res.PDF); err != nil {
				return res, err
			}
		}
	}
	if wantText {
		var sb strings.Builder
		for i, t := range txts {
			data, err := os.ReadFile(t)
			if err != nil {
				return res, err
			}
			if len(txts) > 1 {
				fmt.Fprintf(&sb, "──── %d ────\n", i+1)
			}
			sb.WriteString(strings.TrimRight(string(data), "\f\n "))
			sb.WriteString("\n\n")
		}
		res.Text = filepath.Join(work, "result.txt")
		if err := os.WriteFile(res.Text, []byte(sb.String()), 0o644); err != nil {
			return res, err
		}
	}
	return res, nil
}
