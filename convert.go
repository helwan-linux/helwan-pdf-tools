package main

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"unicode/utf16"
	"unicode/utf8"
)

// decodeText turns the bytes of a .txt file into a string: UTF-8 (with or
// without BOM), UTF-16 with BOM, or - for legacy Arabic files - Windows-1256.
func decodeText(b []byte) string {
	switch {
	case len(b) >= 3 && b[0] == 0xEF && b[1] == 0xBB && b[2] == 0xBF:
		return string(b[3:])
	case len(b) >= 2 && b[0] == 0xFF && b[1] == 0xFE:
		return decodeUTF16(b[2:], false)
	case len(b) >= 2 && b[0] == 0xFE && b[1] == 0xFF:
		return decodeUTF16(b[2:], true)
	case utf8.Valid(b):
		return string(b)
	}
	rs := make([]rune, len(b))
	for i, c := range b {
		if c < 0x80 {
			rs[i] = rune(c)
		} else {
			rs[i] = cp1256[c-0x80]
		}
	}
	return string(rs)
}

func decodeUTF16(b []byte, bigEndian bool) string {
	u := make([]uint16, 0, len(b)/2)
	for i := 0; i+1 < len(b); i += 2 {
		if bigEndian {
			u = append(u, uint16(b[i])<<8|uint16(b[i+1]))
		} else {
			u = append(u, uint16(b[i+1])<<8|uint16(b[i]))
		}
	}
	return string(utf16.Decode(u))
}

var officeExts = map[string]bool{
	".docx": true, ".doc": true, ".odt": true, ".rtf": true, ".txt": true, ".html": true, ".htm": true,
	".xlsx": true, ".xls": true, ".ods": true, ".pptx": true, ".ppt": true, ".odp": true,
}

// officeToPDF converts a document into outDir/<name>.pdf using LibreOffice.
func officeToPDF(ctx context.Context, in, outDir, fontFamily string, fontSize float64) (string, error) {
	ext := strings.ToLower(filepath.Ext(in))
	stem := strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
	switch ext {
	case ".txt":
		data, err := os.ReadFile(in)
		if err != nil {
			return "", err
		}
		if fontSize <= 0 {
			fontSize = 12
		}
		src := filepath.Join(outDir, stem+".fodt")
		if err := os.WriteFile(src, []byte(textToFodt(decodeText(data), fontFamily, fontSize)), 0o644); err != nil {
			return "", err
		}
		return loConvert(ctx, src, outDir, "pdf", "")
	case ".html", ".htm":
		return loConvert(ctx, in, outDir, "pdf:writer_web_pdf_Export", "")
	default:
		return loConvert(ctx, in, outDir, "pdf", "")
	}
}

// pdfToDocx uses LibreOffice's PDF import. The result is an approximation of
// the layout: no free tool can rebuild a Word document exactly from a PDF.
func pdfToDocx(ctx context.Context, in, outDir string) (string, error) {
	return loConvert(ctx, in, outDir, "docx:MS Word 2007 XML", "writer_pdf_import")
}

// pdfToImages renders every page into outDir as page-N.png / .jpg.
func pdfToImages(ctx context.Context, in, outDir string, dpi int, jpeg bool) (int, error) {
	bin, err := needTool("pdftoppm")
	if err != nil {
		return 0, err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return 0, err
	}
	flag, ext := "-png", "png"
	if jpeg {
		flag, ext = "-jpeg", "jpg"
	}
	if _, err := runTool(ctx, bin, "-r", strconv.Itoa(dpi), flag, in, filepath.Join(outDir, "page")); err != nil {
		return 0, err
	}
	m, _ := filepath.Glob(filepath.Join(outDir, "page-*."+ext))
	return len(m), nil
}

// pdfToText extracts text. Layout mode keeps columns and tables aligned.
func pdfToText(ctx context.Context, in, outTxt string) error {
	bin, err := needTool("pdftotext")
	if err != nil {
		return err
	}
	_, err = runTool(ctx, bin, "-layout", "-enc", "UTF-8", in, outTxt)
	return err
}

// pdfToHTML writes outDir/<name>.html (plus page images).
func pdfToHTML(ctx context.Context, in, outDir string) (string, error) {
	bin, err := needTool("pdftohtml")
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return "", err
	}
	stem := strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))
	out := filepath.Join(outDir, stem)
	if _, err := runTool(ctx, bin, "-noframes", "-enc", "UTF-8", in, out); err != nil {
		return "", err
	}
	res := out + ".html"
	if _, err := os.Stat(res); err != nil {
		return "", fmt.Errorf("pdftohtml did not produce %s", filepath.Base(res))
	}
	return res, nil
}
