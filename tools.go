package main

// Engine layer: wrappers around external programs (LibreOffice, poppler,
// Tesseract). This file and the other engine files (fodt.go, convert.go,
// ocr.go, overlay.go, thumbs.go) deliberately depend on the standard library
// only, so they can be compiled and tested without Gio or pdfcpu.

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

type toolInfo struct {
	names   []string // executable names to look for
	display string
	hintLin string
	hintWin string
}

var tools = map[string]toolInfo{
	"soffice": {[]string{"soffice", "libreoffice"}, "LibreOffice",
		"Install LibreOffice (e.g. sudo pacman -S libreoffice-fresh, or sudo apt install libreoffice-writer).",
		"Install LibreOffice from libreoffice.org (or: winget install TheDocumentFoundation.LibreOffice)."},
	"pdftoppm": {[]string{"pdftoppm"}, "poppler (pdftoppm)",
		"Install poppler (sudo pacman -S poppler, or sudo apt install poppler-utils).",
		"Install poppler for Windows (winget install oschwartz10612.Poppler, or scoop install poppler) or copy it to a 'tools' folder next to the program."},
	"pdftocairo": {[]string{"pdftocairo"}, "poppler (pdftocairo)",
		"Install poppler (sudo pacman -S poppler, or sudo apt install poppler-utils).",
		"Install poppler for Windows (winget install oschwartz10612.Poppler, or scoop install poppler) or copy it to a 'tools' folder next to the program."},
	"pdftotext": {[]string{"pdftotext"}, "poppler (pdftotext)",
		"Install poppler (sudo pacman -S poppler, or sudo apt install poppler-utils).",
		"Install poppler for Windows (winget install oschwartz10612.Poppler, or scoop install poppler)."},
	"pdftohtml": {[]string{"pdftohtml"}, "poppler (pdftohtml)",
		"Install poppler (sudo pacman -S poppler, or sudo apt install poppler-utils).",
		"Install poppler for Windows (winget install oschwartz10612.Poppler, or scoop install poppler)."},
	"tesseract": {[]string{"tesseract"}, "Tesseract OCR",
		"Install Tesseract and the language data (sudo pacman -S tesseract tesseract-data-ara tesseract-data-eng, or sudo apt install tesseract-ocr tesseract-ocr-ara).",
		"Install Tesseract (winget install UB-Mannheim.TesseractOCR) and tick the Arabic language data in the installer."},
}

func exeName(n string) string {
	if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(n), ".exe") {
		return n + ".exe"
	}
	return n
}

func exeDir() string {
	p, err := os.Executable()
	if err != nil {
		return "."
	}
	return filepath.Dir(p)
}

func candidateDirs() []string {
	ed := exeDir()
	dirs := []string{ed, filepath.Join(ed, "tools")}
	if ents, err := os.ReadDir(filepath.Join(ed, "tools")); err == nil {
		for _, e := range ents {
			if e.IsDir() {
				base := filepath.Join(ed, "tools", e.Name())
				dirs = append(dirs, base, filepath.Join(base, "bin"),
					filepath.Join(base, "Library", "bin"), filepath.Join(base, "program"))
			}
		}
	}
	if runtime.GOOS == "windows" {
		pf, pf86 := os.Getenv("ProgramFiles"), os.Getenv("ProgramFiles(x86)")
		la, home := os.Getenv("LOCALAPPDATA"), os.Getenv("USERPROFILE")
		fixed := []string{}
		for _, root := range []string{pf, pf86} {
			if root == "" {
				continue
			}
			fixed = append(fixed,
				filepath.Join(root, "LibreOffice", "program"),
				filepath.Join(root, "Tesseract-OCR"))
		}
		dirs = append(dirs, fixed...)
		var globs []string
		for _, root := range []string{pf, pf86, la} {
			if root != "" {
				globs = append(globs,
					filepath.Join(root, "poppler*", "Library", "bin"),
					filepath.Join(root, "poppler*", "bin"),
					filepath.Join(root, "poppler*", "*", "Library", "bin"))
			}
		}
		if la != "" {
			globs = append(globs, filepath.Join(la, "Microsoft", "WinGet", "Packages", "*oppler*", "*", "Library", "bin"),
				filepath.Join(la, "Microsoft", "WinGet", "Packages", "*oppler*", "Library", "bin"))
		}
		if home != "" {
			globs = append(globs, filepath.Join(home, "scoop", "apps", "poppler", "current", "Library", "bin"),
				filepath.Join(home, "scoop", "apps", "poppler", "current", "bin"))
		}
		for _, g := range globs {
			if m, err := filepath.Glob(g); err == nil {
				dirs = append(dirs, m...)
			}
		}
	}
	return dirs
}

// findTool returns the full path of an external tool, or false.
func findTool(key string) (string, bool) {
	ti, ok := tools[key]
	if !ok {
		return "", false
	}
	for _, n := range ti.names {
		for _, d := range candidateDirs() {
			p := filepath.Join(d, exeName(n))
			if st, err := os.Stat(p); err == nil && !st.IsDir() {
				return p, true
			}
		}
		if p, err := exec.LookPath(n); err == nil {
			return p, true
		}
	}
	return "", false
}

// errMissingTool is returned when a required program cannot be found.
type errMissingTool struct{ key string }

func (e errMissingTool) Error() string {
	ti := tools[e.key]
	hint := ti.hintLin
	if runtime.GOOS == "windows" {
		hint = ti.hintWin
	}
	return fmt.Sprintf("%s was not found. %s", ti.display, hint)
}

func needTool(key string) (string, error) {
	if p, ok := findTool(key); ok {
		return p, nil
	}
	return "", errMissingTool{key}
}

func tail(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) > n {
		return "…" + s[len(s)-n:]
	}
	return s
}

// runTool runs a program, capturing stdout+stderr. A cancelled context kills it.
func runTool(ctx context.Context, bin string, args ...string) (string, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	hideWindow(cmd)
	var buf bytes.Buffer
	cmd.Stdout, cmd.Stderr = &buf, &buf
	err := cmd.Run()
	if ctx.Err() != nil {
		return buf.String(), ctx.Err()
	}
	if err != nil {
		return buf.String(), fmt.Errorf("%s: %v\n%s", filepath.Base(bin), err, tail(buf.String(), 600))
	}
	return buf.String(), nil
}

// ---------- LibreOffice ----------

func loProfileURL() (string, error) {
	base, err := os.UserCacheDir()
	if err != nil || base == "" {
		base = os.TempDir()
	}
	dir := filepath.Join(base, "helwan-pdf-tools", "lo-profile")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	p := filepath.ToSlash(dir)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return (&url.URL{Scheme: "file", Path: p}).String(), nil
}

// loConvert converts in -> outDir using soffice. target is e.g. "pdf" or
// "docx:MS Word 2007 XML". infilter (optional) forces an import filter.
// It returns the path of the produced file.
func loConvert(ctx context.Context, in, outDir, target, infilter string) (string, error) {
	bin, err := needTool("soffice")
	if err != nil {
		return "", err
	}
	prof, err := loProfileURL()
	if err != nil {
		return "", err
	}
	args := []string{"--headless", "--norestore", "--nolockcheck", "--nodefault", "--nologo",
		"-env:UserInstallation=" + prof}
	if infilter != "" {
		args = append(args, "--infilter="+infilter)
	}
	args = append(args, "--convert-to", target, "--outdir", outDir, in)
	if _, err := runTool(ctx, bin, args...); err != nil {
		return "", err
	}
	ext := strings.ToLower(strings.SplitN(target, ":", 2)[0])
	out := filepath.Join(outDir, strings.TrimSuffix(filepath.Base(in), filepath.Ext(in))+"."+ext)
	if _, err := os.Stat(out); err != nil {
		return "", fmt.Errorf("LibreOffice did not produce %s", filepath.Base(out))
	}
	return out, nil
}

// sortedGlob returns files matching pattern in natural (numeric-aware) order.
func sortedGlob(pattern string) ([]string, error) {
	m, err := filepath.Glob(pattern)
	if err != nil {
		return nil, err
	}
	sort.Slice(m, func(i, j int) bool {
		if len(m[i]) != len(m[j]) {
			return len(m[i]) < len(m[j])
		}
		return m[i] < m[j]
	})
	return m, nil
}

var errNoOutput = errors.New("the tool produced no output")
