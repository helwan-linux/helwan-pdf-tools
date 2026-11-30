package main

// All pdfcpu calls live in this file on purpose: if a pdfcpu release changes a
// signature, this is the only file that needs to be touched.
// Check a signature with:  go doc github.com/pdfcpu/pdfcpu/pkg/api.<FuncName>

import (
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
)

func pageSel(pages string) []string {
	pages = strings.TrimSpace(pages)
	if pages == "" {
		return nil
	}
	return []string{pages}
}

func mergePDF(ctx context.Context, in []string, out string) error {
	return api.MergeCreateFile(ctx, in, out, false, nil)
}

func splitPDF(ctx context.Context, in, outDir string, span int) error {
	return api.SplitFile(ctx, in, outDir, span, nil)
}

func extractPages(ctx context.Context, in, out, pages string) error {
	return api.TrimFile(ctx, in, out, pageSel(pages), nil)
}

func removePages(ctx context.Context, in, out, pages string) error {
	return api.RemovePagesFile(ctx, in, out, pageSel(pages), nil)
}

// rotatePDF rotates the selected pages (all pages when pages is empty).
func rotatePDF(ctx context.Context, in, out string, deg int, pages string) error {
	return api.RotateFile(ctx, in, out, deg, pageSel(pages), nil)
}

func optimizePDF(ctx context.Context, in, out string) error {
	return api.OptimizeFile(ctx, in, out, nil, nil)
}

func validatePDF(ctx context.Context, in string) error {
	return api.ValidateFile(ctx, in, nil, nil)
}

// infoPDF returns basic facts about a file. api.InfoFile does not exist in this
// pdfcpu release, so it is built from PageCountFile + os.Stat.
func infoPDF(ctx context.Context, in string) ([]string, error) {
	n, err := pageCount(ctx, in)
	if err != nil {
		return nil, err
	}
	lines := []string{fmt.Sprintf("Pages: %d", n)}
	if st, err := os.Stat(in); err == nil {
		lines = append(lines,
			fmt.Sprintf("Size: %s", humanSize(st.Size())),
			fmt.Sprintf("Modified: %s", st.ModTime().Format("2006-01-02 15:04")),
		)
	}
	lines = append(lines, "Path: "+in)
	return lines, nil
}

func encryptPDF(ctx context.Context, in, out, user, owner string) error {
	return api.EncryptFile(ctx, in, out, model.NewAESConfiguration(user, owner, 256))
}

func decryptPDF(ctx context.Context, in, out, user string) error {
	return api.DecryptFile(ctx, in, out, model.NewAESConfiguration(user, user, 256))
}

// textStamp covers watermarks (onTop=false) and stamps / page numbers (onTop=true).
// Text may contain %p (page number) and %P (page count).
func textStamp(ctx context.Context, in, out, text, desc string, onTop bool, pages string) error {
	wm, err := api.TextWatermark(ctx, text, desc, onTop, false, types.POINTS, nil)
	if err != nil {
		return err
	}
	return api.AddWatermarksFile(ctx, in, out, pageSel(pages), wm, nil)
}

func imageStamp(ctx context.Context, in, out, image, desc string, onTop bool, pages string) error {
	wm, err := api.ImageWatermark(ctx, image, desc, onTop, false, types.POINTS, nil)
	if err != nil {
		return err
	}
	return api.AddWatermarksFile(ctx, in, out, pageSel(pages), wm, nil)
}

func imagesToPDF(ctx context.Context, images []string, out string) error {
	return api.ImportImagesFile(ctx, images, out, nil, nil)
}

func extractImages(ctx context.Context, in, outDir string) error {
	return api.ExtractImagesFile(ctx, in, outDir, nil, nil)
}

// collectPDF builds a new PDF from the given pages *in the given order*
// (e.g. "3,1,2" or "5,4,3,2,1"), which gives us reorder / reverse / duplicate.
func collectPDF(ctx context.Context, in, out, pages string) error {
	return api.CollectFile(ctx, in, out, pageSel(pages), nil)
}

func pageCount(ctx context.Context, in string) (int, error) {
	return api.PageCountFile(ctx, in)
}

// nupPDF puts n pages on one sheet (2, 3, 4, 8, 9, 12 or 16).
func nupPDF(ctx context.Context, in, out string, n int) error {
	nup, err := api.PDFNUpConfig(n, "", nil)
	if err != nil {
		return err
	}
	return api.NUpFile(ctx, []string{in}, out, nil, nup, nil)
}

// ---------- page geometry, overlays, crop, forms ----------

func pageDims(ctx context.Context, in string) ([]pageDim, error) {
	dims, err := api.PageDimsFile(ctx, in)
	if err != nil {
		return nil, err
	}
	out := make([]pageDim, len(dims))
	for i, d := range dims {
		out[i] = pageDim{W: d.Width, H: d.Height}
	}
	return out, nil
}

// applyOverlays stamps each rendered overlay PNG over (or under) its pages.
// Overlays are full-page transparent images, so "pos:c, scale:1 rel" makes
// them cover the page exactly; rot turns the whole overlay (diagonal watermark).
func applyOverlays(ctx context.Context, in, out string, jobs []overlayJob, rot int, opacity float64, onTop bool) error {
	if len(jobs) == 0 {
		return fmt.Errorf("nothing to stamp")
	}
	desc := fmt.Sprintf("pos:c, scale:1 rel, rot:%d, op:%.2f", rot, opacity)
	cur := in
	var temps []string
	defer func() {
		for _, t := range temps {
			os.Remove(t)
		}
	}()
	for i, j := range jobs {
		if err := ctx.Err(); err != nil {
			return err
		}
		next := out
		if i < len(jobs)-1 {
			next = fmt.Sprintf("%s.step%d.tmp", out, i)
			temps = append(temps, next)
		}
		wm, err := api.ImageWatermark(ctx, j.PNG, desc, onTop, false, types.POINTS, nil)
		if err != nil {
			return err
		}
		if err := api.AddWatermarksFile(ctx, cur, next, strings.Split(joinPages(j.Pages), ","), wm, nil); err != nil {
			return err
		}
		cur = next
	}
	return nil
}

// cropPDF crops margins: "10" (all sides), "10 20" (top/bottom, left/right) or
// "15 10 15" (top, left/right, bottom), in points.
func cropPDF(ctx context.Context, in, out, pages, margins string) error {
	box, err := api.Box(margins, types.POINTS)
	if err != nil {
		return err
	}
	return api.CropFile(ctx, in, out, pageSel(pages), box, nil)
}

func exportFormJSON(ctx context.Context, in, outJSON string) error {
	return api.ExportFormFile(ctx, in, outJSON, nil)
}

func fillFormJSON(ctx context.Context, in, jsonFile, out string) error {
	return api.FillFormFile(ctx, in, jsonFile, out, nil)
}
