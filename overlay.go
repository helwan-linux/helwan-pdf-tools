package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
)

// overlayJob is one transparent full-page PNG and the pages it must be stamped on.
type overlayJob struct {
	PNG   string
	Pages []int // 1-based
}

// buildOverlays renders the given per-page texts (texts[i] belongs to page i+1,
// empty = nothing) into transparent page-sized PNGs using LibreOffice (which
// does proper Arabic shaping/bidi) and poppler. Identical (size,text) pages
// share one PNG, so a watermark costs one image however long the document is.
func buildOverlays(ctx context.Context, dims []pageDim, texts []string, sp stampSpec, work string) ([]overlayJob, error) {
	if len(dims) != len(texts) {
		return nil, fmt.Errorf("internal error: %d page sizes for %d texts", len(dims), len(texts))
	}
	cairo, err := needTool("pdftocairo")
	if err != nil {
		return nil, err
	}
	type key struct {
		w, h int
		text string
	}
	idx := map[key]int{}
	var pages []overlayPage
	var jobs []overlayJob
	for i, t := range texts {
		if t == "" {
			continue
		}
		k := key{int(math.Round(dims[i].W * 10)), int(math.Round(dims[i].H * 10)), t}
		j, ok := idx[k]
		if !ok {
			j = len(pages)
			idx[k] = j
			pages = append(pages, overlayPage{Dim: dims[i], Text: t})
			jobs = append(jobs, overlayJob{})
		}
		jobs[j].Pages = append(jobs[j].Pages, i+1)
	}
	if len(pages) == 0 {
		return nil, nil
	}
	if err := os.MkdirAll(work, 0o755); err != nil {
		return nil, err
	}
	src := filepath.Join(work, "overlay.fodt")
	if err := os.WriteFile(src, []byte(overlayFodt(pages, sp)), 0o644); err != nil {
		return nil, err
	}
	pdf, err := loConvert(ctx, src, work, "pdf", "")
	if err != nil {
		return nil, err
	}
	const dpi = 150
	if _, err := runTool(ctx, cairo, "-png", "-transp", "-r", strconv.Itoa(dpi), pdf, filepath.Join(work, "ov")); err != nil {
		return nil, err
	}
	pngs, err := sortedGlob(filepath.Join(work, "ov-*.png"))
	if err != nil {
		return nil, err
	}
	if len(pngs) != len(pages) {
		return nil, fmt.Errorf("stamp rendering produced %d pages, expected %d", len(pngs), len(pages))
	}
	for i := range jobs {
		jobs[i].PNG = pngs[i]
	}
	return jobs, nil
}
