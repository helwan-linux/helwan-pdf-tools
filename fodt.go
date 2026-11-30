package main

import (
	"fmt"
	"math"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"unicode"
)

// Flat-ODF (.fodt) generation. LibreOffice does the Arabic shaping, bidi and
// font embedding for us; we only have to describe the document.

func ptv(v float64) string { return strconv.FormatFloat(v, 'f', 2, 64) + "pt" }

func xmlEsc(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r == '&':
			b.WriteString("&amp;")
		case r == '<':
			b.WriteString("&lt;")
		case r == '>':
			b.WriteString("&gt;")
		case r == '"':
			b.WriteString("&quot;")
		case r == '\'':
			b.WriteString("&apos;")
		case r < 0x20 && r != '\t' && r != '\n':
			// invalid in XML 1.0: drop
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isRTLRune(r rune) bool {
	return unicode.Is(unicode.Arabic, r) || unicode.Is(unicode.Hebrew, r) ||
		unicode.Is(unicode.Syriac, r) || unicode.Is(unicode.Thaana, r)
}

func hasRTL(s string) bool {
	for _, r := range s {
		if isRTLRune(r) {
			return true
		}
	}
	return false
}

// firstStrongRTL reports whether the first letter of s is right-to-left.
func firstStrongRTL(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) {
			return isRTLRune(r)
		}
	}
	return false
}

// isLatinText is true when every rune fits Latin-1, i.e. the standard PDF fonts can draw it.
func isLatinText(s string) bool {
	for _, r := range s {
		if r > 0xFF {
			return false
		}
	}
	return true
}

func defaultFontFamily() string {
	if runtime.GOOS == "windows" {
		return "Arial" // ships with Arabic glyphs
	}
	return "DejaVu Sans"
}

var hexColorRE = regexp.MustCompile(`^#?([0-9a-fA-F]{6})$`)

func normColor(c, def string) (string, error) {
	c = strings.TrimSpace(c)
	if c == "" {
		return def, nil
	}
	m := hexColorRE.FindStringSubmatch(c)
	if m == nil {
		return "", fmt.Errorf("invalid colour %q (use RRGGBB, e.g. 1A73E8)", c)
	}
	return "#" + strings.ToUpper(m[1]), nil
}

var arabicIndic = []rune("٠١٢٣٤٥٦٧٨٩")

func toArabicIndic(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r >= '0' && r <= '9' {
			b.WriteRune(arabicIndic[r-'0'])
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// expandNumFmt replaces %p (page) and %P (page count).
func expandNumFmt(f string, page, total int, arDigits bool) string {
	p, t := strconv.Itoa(page), strconv.Itoa(total)
	if arDigits {
		p, t = toArabicIndic(p), toArabicIndic(t)
	}
	return strings.NewReplacer("%p", p, "%P", t).Replace(f)
}

const fodtHead = `<?xml version="1.0" encoding="UTF-8"?>
<office:document xmlns:office="urn:oasis:names:tc:opendocument:xmlns:office:1.0" xmlns:style="urn:oasis:names:tc:opendocument:xmlns:style:1.0" xmlns:text="urn:oasis:names:tc:opendocument:xmlns:text:1.0" xmlns:draw="urn:oasis:names:tc:opendocument:xmlns:drawing:1.0" xmlns:fo="urn:oasis:names:tc:opendocument:xmlns:xsl-fo-compatible:1.0" xmlns:svg="urn:oasis:names:tc:opendocument:xmlns:svg-compatible:1.0" office:version="1.2" office:mimetype="application/vnd.oasis.opendocument.text">
`

func fontFace(family string) string {
	return `<office:font-face-decls><style:font-face style:name="HFont" svg:font-family="'` + xmlEsc(family) + `'"/></office:font-face-decls>
`
}

// paraProps: font for Latin and complex (Arabic/Hebrew) scripts. LibreOffice
// uses the *-complex attributes for Arabic text, so both must be set.
func textProps(size float64, color string) string {
	return fmt.Sprintf(`<style:text-properties style:font-name="HFont" fo:font-size="%s" style:font-name-complex="HFont" style:font-size-complex="%s" fo:color="%s"/>`,
		ptv(size), ptv(size), color)
}

// textToFodt builds a plain A4 document from text. Paragraphs whose first
// letter is Arabic/Hebrew are set right-to-left.
func textToFodt(text, family string, size float64) string {
	if family == "" {
		family = defaultFontFamily()
	}
	var b strings.Builder
	b.WriteString(fodtHead)
	b.WriteString(fontFace(family))
	b.WriteString(`<office:automatic-styles>
<style:page-layout style:name="pm1"><style:page-layout-properties fo:page-width="595.28pt" fo:page-height="841.89pt" fo:margin-top="56pt" fo:margin-bottom="56pt" fo:margin-left="56pt" fo:margin-right="56pt"/></style:page-layout>
<style:style style:name="PL" style:family="paragraph"><style:paragraph-properties style:writing-mode="lr-tb" fo:text-align="left"/>` + textProps(size, "#000000") + `</style:style>
<style:style style:name="PR" style:family="paragraph"><style:paragraph-properties style:writing-mode="rl-tb" fo:text-align="right"/>` + textProps(size, "#000000") + `</style:style>
</office:automatic-styles>
<office:master-styles><style:master-page style:name="Standard" style:page-layout-name="pm1"/></office:master-styles>
<office:body><office:text>
`)
	text = strings.ReplaceAll(strings.ReplaceAll(text, "\r\n", "\n"), "\r", "\n")
	for _, line := range strings.Split(text, "\n") {
		style := "PL"
		if firstStrongRTL(line) {
			style = "PR"
		}
		b.WriteString(`<text:p text:style-name="` + style + `">` + odfInline(line) + "</text:p>\n")
	}
	b.WriteString("</office:text></office:body></office:document>\n")
	return b.String()
}

// odfInline escapes a line and keeps tabs / runs of spaces.
func odfInline(s string) string {
	var b strings.Builder
	rs := []rune(s)
	for i := 0; i < len(rs); {
		switch {
		case rs[i] == '\t':
			b.WriteString("<text:tab/>")
			i++
		case rs[i] == ' ':
			j := i
			for j < len(rs) && rs[j] == ' ' {
				j++
			}
			n := j - i
			if i == 0 || n > 1 {
				b.WriteString(fmt.Sprintf(`<text:s text:c="%d"/>`, n))
			} else {
				b.WriteString(" ")
			}
			i = j
		default:
			j := i
			for j < len(rs) && rs[j] != '\t' && rs[j] != ' ' {
				j++
			}
			b.WriteString(xmlEsc(string(rs[i:j])))
			i = j
		}
	}
	return b.String()
}

// ---------- overlay pages (stamps) ----------

type pageDim struct{ W, H float64 } // PDF points

type stampSpec struct {
	Pos        string  // tl tc tr cl c cr bl bc br
	Size       float64 // font size, pt
	Color      string  // #RRGGBB
	BG         string  // "" = transparent, else #RRGGBB (notes / cover boxes)
	Border     string  // "" = none, else #RRGGBB
	Font       string
	OffX, OffY float64 // pt; +x right, +y down
	BoxW       float64 // 0 = automatic
	BoxH       float64 // minimum height, 0 = fit the text
	Margin     float64
}

type overlayPage struct {
	Dim  pageDim
	Text string
}

func parsePos(pos string) (row, col string) {
	pos = strings.ToLower(strings.TrimSpace(pos))
	if pos == "" || pos == "c" {
		return "m", "c"
	}
	if len(pos) == 2 {
		switch pos[0] {
		case 't', 'b':
			row = string(pos[0])
		case 'c':
			row = "m"
		}
		switch pos[1] {
		case 'l', 'c', 'r':
			col = string(pos[1])
		}
	}
	if row == "" || col == "" {
		return "b", "c"
	}
	return
}

func estLines(text string, size, width float64) int {
	cpl := math.Max(1, math.Floor(width/(size*0.55)))
	n := 0
	for _, ln := range strings.Split(text, "\n") {
		l := len([]rune(ln))
		n += int(math.Max(1, math.Ceil(float64(l)/cpl)))
	}
	return n
}

func overlayFodt(pages []overlayPage, sp stampSpec) string {
	if sp.Font == "" {
		sp.Font = defaultFontFamily()
	}
	if sp.Size <= 0 {
		sp.Size = 12
	}
	if sp.Margin == 0 {
		sp.Margin = 24
	} else if sp.Margin < 0 {
		sp.Margin = 0 // exact coordinates
	}
	row, col := parsePos(sp.Pos)
	pad := 0.0
	if sp.BG != "" || sp.Border != "" {
		pad = 4
	}

	// one master page + page layout per distinct page size
	type dimKey struct{ w, h int }
	dimIdx := map[dimKey]int{}
	var dims []pageDim
	for _, p := range pages {
		k := dimKey{int(math.Round(p.Dim.W * 10)), int(math.Round(p.Dim.H * 10))}
		if _, ok := dimIdx[k]; !ok {
			dimIdx[k] = len(dims)
			dims = append(dims, p.Dim)
		}
	}

	var b strings.Builder
	b.WriteString(fodtHead)
	b.WriteString(fontFace(sp.Font))
	b.WriteString("<office:automatic-styles>\n")
	for i, d := range dims {
		fmt.Fprintf(&b, `<style:page-layout style:name="pm%d"><style:page-layout-properties fo:page-width="%s" fo:page-height="%s" fo:margin-top="0pt" fo:margin-bottom="0pt" fo:margin-left="0pt" fo:margin-right="0pt" style:writing-mode="lr-tb"/></style:page-layout>`+"\n", i, ptv(d.W), ptv(d.H))
		fmt.Fprintf(&b, `<style:style style:name="PB%d" style:family="paragraph" style:master-page-name="M%d"><style:paragraph-properties fo:margin-top="0pt" fo:margin-bottom="0pt"/>%s</style:style>`+"\n", i, i, textProps(1, "#000000"))
	}
	fill := `draw:fill="none"`
	if sp.BG != "" {
		fill = `draw:fill="solid" draw:fill-color="` + sp.BG + `"`
	}
	border := `fo:border="none" draw:stroke="none"`
	if sp.Border != "" {
		border = `fo:border="0.75pt solid ` + sp.Border + `" draw:stroke="solid" svg:stroke-color="` + sp.Border + `"`
	}
	fmt.Fprintf(&b, `<style:style style:name="FR" style:family="graphic"><style:graphic-properties style:wrap="none" style:vertical-pos="from-top" style:vertical-rel="page" style:horizontal-pos="from-left" style:horizontal-rel="page" fo:padding="%s" %s %s fo:margin-left="0pt" fo:margin-right="0pt" fo:margin-top="0pt" fo:margin-bottom="0pt"/></style:style>`+"\n", ptv(pad), border, fill)
	align := map[string]string{"l": "left", "c": "center", "r": "right"}[col]
	for _, k := range []string{"L", "R"} {
		wm := "lr-tb"
		if k == "R" {
			wm = "rl-tb"
		}
		fmt.Fprintf(&b, `<style:style style:name="PT%s" style:family="paragraph"><style:paragraph-properties style:writing-mode="%s" fo:text-align="%s" fo:margin-top="0pt" fo:margin-bottom="0pt"/>%s</style:style>`+"\n", k, wm, align, textProps(sp.Size, sp.Color))
	}
	b.WriteString("</office:automatic-styles>\n<office:master-styles>\n")
	for i := range dims {
		fmt.Fprintf(&b, `<style:master-page style:name="M%d" style:page-layout-name="pm%d"/>`+"\n", i, i)
	}
	b.WriteString("</office:master-styles>\n<office:body><office:text>\n")

	for _, p := range pages {
		k := dimKey{int(math.Round(p.Dim.W * 10)), int(math.Round(p.Dim.H * 10))}
		di := dimIdx[k]
		fmt.Fprintf(&b, `<text:p text:style-name="PB%d">`, di)
		if strings.TrimSpace(p.Text) != "" {
			W, H := p.Dim.W, p.Dim.H
			bw := sp.BoxW
			if bw <= 0 {
				if sp.BG != "" || sp.Border != "" {
					bw = math.Min(W-2*sp.Margin, 180)
				} else {
					bw = W - 2*sp.Margin
				}
			}
			bw = math.Max(20, math.Min(bw, W))
			lines := estLines(p.Text, sp.Size, bw-2*pad)
			fh := float64(lines)*sp.Size*1.35 + 2*pad
			if sp.BoxH > fh {
				fh = sp.BoxH
			}
			var x, y float64
			switch col {
			case "l":
				x = sp.Margin
			case "c":
				x = (W - bw) / 2
			default:
				x = W - sp.Margin - bw
			}
			switch row {
			case "t":
				y = sp.Margin
			case "m":
				y = (H - fh) / 2
			default:
				y = H - sp.Margin - fh
			}
			x += sp.OffX
			y += sp.OffY
			ps := "PTL"
			if firstStrongRTL(p.Text) {
				ps = "PTR"
			}
			fmt.Fprintf(&b, `<draw:frame draw:style-name="FR" text:anchor-type="paragraph" svg:x="%s" svg:y="%s" svg:width="%s" fo:min-height="%s"><draw:text-box>`, ptv(x), ptv(y), ptv(bw), ptv(fh))
			for _, ln := range strings.Split(strings.ReplaceAll(p.Text, "\r", ""), "\n") {
				fmt.Fprintf(&b, `<text:p text:style-name="%s">%s</text:p>`, ps, odfInline(ln))
			}
			b.WriteString(`</draw:text-box></draw:frame>`)
		}
		b.WriteString("</text:p>\n")
	}
	b.WriteString("</office:text></office:body></office:document>\n")
	return b.String()
}
