# Helwan PDF Tools — أدوات حلوان للـ PDF

<p align="center"><img src="assets/icon-128.png" alt="Helwan PDF Tools icon" width="96"></p>

An **offline** PDF toolkit for **Linux** and **Windows** (Go + [Gio](https://gioui.org) + [pdfcpu](https://pdfcpu.io)),
with real **Arabic** support, **OCR**, **document conversion**, a **visual page arranger** and basic **content editing**.
English / العربية interface, dark / light theme. Your files never leave your computer.

[English](#english) · [العربية](#العربية)

---

## English

### Four tabs

| Tab | What is in it |
|---|---|
| **Tools** | Merge (+ ordered merge queue), split, extract / remove pages, rotate, reverse, reorder, N-Up, **crop margins**, optimize, batch optimize, validate, info, encrypt / decrypt |
| **Preview & Arrange** | Opens a PDF as **page thumbnails**. Click to select, then rotate, move left/right, remove, reverse, and save all pages (new order) or only the selected ones |
| **Convert & OCR** | DOCX / DOC / ODT / RTF / XLSX / PPTX / TXT / HTML → PDF · images → PDF · PDF → DOCX / text / images / HTML · extract images · **OCR** (scanned PDF or images → searchable PDF or text) |
| **Edit & Stamp** | Text watermark, page numbers, **add text**, **notes**, **cover & retype**, add image / logo, **sign with image**, **form export / fill (JSON)** |

### Arabic support
Text watermarks, page numbers, added text and notes are drawn by **LibreOffice**, so Arabic is **shaped (letters connect), right-to-left,
mixes correctly with Latin text and numbers**, and uses **any installed font** (Font field; fonts are embedded in the result).
Numbers can be shown as Arabic-Indic digits (٠١٢٣). DOCX / TXT / HTML → PDF keeps Arabic text, tables and fonts embedded.
Plain Latin watermarks / numbers stay real vector text.

### What each feature really does (honest limits)
- **Editing existing text:** a PDF cannot be edited in place with these tools. *Add Text*, *Add Note* and *Cover & Retype* draw **on top** of the page;
  to replace text, cover it with a box (give X/Y, width, height in points) and type the new text. Notes are visible boxes, not PDF annotation objects.
- **Signatures:** image signatures (visual). Certificate / cryptographic signing is **not** included.
- **Forms:** export the fields as JSON, edit the values, fill. Arabic values depend on the font stored inside the form.
- **OCR:** Tesseract. Clean Arabic text is read well; lines that mix Arabic with numbers/Latin, handwriting and poor scans give more mistakes. Always proofread.
- **DOCX → PDF:** LibreOffice rendering with embedded fonts. Layout equals Word only when the same fonts are installed (missing fonts are the usual cause of differences).
- **PDF → DOCX:** approximate (no free tool rebuilds Word layout exactly).
- **HTML → PDF:** LibreOffice may left-align right-to-left pages; add `style="text-align:right"` or use DOCX.
- **Preview:** up to 400 pages per file. No drag & drop from the file manager (Gio has no desktop file-drop support).

### Helper programs (free, optional but recommended)
| Needed for | Program |
|---|---|
| Convert to PDF, Arabic stamps / text / numbering | **LibreOffice** |
| Preview, PDF → images / text / HTML, OCR | **poppler** (pdftoppm, pdftocairo, pdftotext, pdftohtml) |
| OCR | **Tesseract** + language data (`ara`, `eng` …) |

A missing program is reported with install instructions. On Windows you can also copy them into a `tools` folder next to the program
(see `tools/README.txt`). Arch / Helwan:
`sudo pacman -S --needed libreoffice-fresh poppler tesseract tesseract-data-ara tesseract-data-eng noto-fonts-arabic`

### Install & build
**Linux**
```bash
./build-linux.sh        # needs Go, gcc and X11/Wayland dev packages (listed in the script)
./install-linux.sh      # binary + menu entry + icons into ~/.local (sudo ... --system for /usr); also checks the helper programs
./uninstall-linux.sh
```
Gio needs cgo on Linux. If Vulkan headers are missing: `GIO_TAGS=novulkan ./build-linux.sh`. File dialogs need `xdg-desktop-portal` + a backend.

**Windows**
```bat
build-windows.bat               :: on Windows with Go installed
./build-windows-from-linux.sh   # or cross-compile from Linux
```

### Safety
Originals are never modified: results are written to a temporary file first, then you choose where to save. Everything runs locally.

### Project layout
| File | Purpose |
|---|---|
| `main.go` | Window, tabs, layout, Help / About, merge queue |
| `arranger.go` | Thumbnail page arranger |
| `ops.go`, `ops_edit.go`, `ops_convert.go` | Operations (dialogs, validation, messages) |
| `pdf.go` | **All pdfcpu calls** (the only file to touch if pdfcpu changes) |
| `tools.go`, `convert.go`, `ocr.go`, `overlay.go`, `fodt.go`, `thumbs.go`, `pagesel.go` | Engine for LibreOffice / poppler / Tesseract (standard library only, unit-tested pieces) |
| `i18n.go`, `fonts.go`, `config.go` | Translations, Arabic UI font, saved settings |
| `assets/`, `tools/`, `helwan-pdf-tools.desktop`, `*.sh`, `*.bat` | Icons, helper-program notes, menu entry, build / install scripts |

### Troubleshooting
- **Build error about a pdfcpu function:** `go doc github.com/pdfcpu/pdfcpu/pkg/api.<Func>` and adjust that single wrapper in `pdf.go`.
- **"… was not found":** install the named helper program (see above).
- **Arabic shows as boxes / wrong glyphs:** install an Arabic font (Noto Naskh Arabic, Amiri, DejaVu Sans).
- **Nothing happens when choosing a file (Linux):** start `xdg-desktop-portal` and a portal backend.

---

## العربية

**أدوات حلوان للـ PDF** برنامج **بدون إنترنت** للينكس وويندوز، بدعم **عربي حقيقي** و**OCR** و**تحويل المستندات** و**معاينة وترتيب مرئي للصفحات** وتحرير أساسي للمحتوى.

### أربع تبويبات
- **الأدوات:** دمج (وقائمة دمج مرتبة)، تقسيم، استخراج وحذف صفحات، تدوير، عكس وإعادة ترتيب، N-Up، **قص الهوامش**، ضغط، فحص، معلومات، تشفير وفك تشفير.
- **معاينة وترتيب:** بيفتح الـ PDF كـ**صور مصغرة** للصفحات؛ حدد بالضغط ثم دوّر أو حرّك يمين/يسار أو احذف أو اعكس، واحفظ كل الصفحات بالترتيب الجديد أو المحددة فقط.
- **تحويل وOCR:** DOCX وDOC وODT وRTF وXLSX وPPTX وTXT وHTML إلى PDF، صور إلى PDF، PDF إلى DOCX ونص وصور وHTML، استخراج الصور، و**OCR** (PDF ممسوح أو صور إلى PDF قابل للبحث أو نص).
- **تحرير وختم:** علامة مائية نصية، ترقيم، **إضافة نص**، **ملاحظات**، **تغطية وإعادة كتابة**، إضافة صورة/شعار، **توقيع بصورة**، **تصدير وتعبئة النماذج (JSON)**.

### الدعم العربي
العلامة المائية والترقيم والنص المضاف والملاحظات بيرسمها **LibreOffice**: الحروف **بتتصل وبتتشكّل**، والاتجاه **من اليمين لليسار**، والمختلط مع اللاتيني والأرقام سليم، وبيستخدم **أي خط مثبّت** (خانة الخط) ويتضمّنه في الملف. ممكن الأرقام تظهر هندية (٠١٢٣). تحويل DOCX وTXT وHTML إلى PDF بيحافظ على العربي والجداول والخطوط.

### حدود لازم تعرفها
- **تعديل النص الموجود:** الأدوات دي مبتعدّلش النص الأصلي جوه الـ PDF. الإضافة بتتحط **فوق** الصفحة؛ ولاستبدال نص غطّيه بصندوق (X وY والعرض والارتفاع بالنقطة) واكتب الجديد. الملاحظات صناديق مرئية مش تعليقات PDF حقيقية.
- **التوقيع:** توقيع بصورة (مرئي) فقط، والتوقيع الرقمي بشهادة مش موجود.
- **النماذج:** تصدير الحقول كـ JSON وتعديل القيم ثم التعبئة؛ والعربي في الحقول بيعتمد على خط النموذج نفسه.
- **OCR:** العربي النظيف بيتقرا كويس، والسطور المختلطة (عربي مع أرقام أو إنجليزي) والخط اليدوي والمسح الضعيف فيها أخطاء، فراجع الناتج.
- **DOCX إلى PDF:** مطابق لـ Word بس لو نفس الخطوط مثبّتة. **PDF إلى DOCX:** تقريبي.
- **المعاينة:** حتى 400 صفحة. مفيش سحب وإفلات من مدير الملفات.

### البرامج المساعدة (مجانية)
**LibreOffice** (التحويل والعربي في الختم)، **poppler** (المعاينة والصور والنص وHTML وOCR)، **Tesseract** مع بيانات اللغات (OCR). لو برنامج ناقص بيظهر لك اسمه وطريقة تثبيته. أمر أرش/حلوان:
`sudo pacman -S --needed libreoffice-fresh poppler tesseract tesseract-data-ara tesseract-data-eng noto-fonts-arabic`

### البناء والتثبيت
- **لينكس:** `./build-linux.sh` ثم `./install-linux.sh` (بيفحص البرامج المساعدة كمان).
- **ويندوز:** `build-windows.bat`، أو `./build-windows-from-linux.sh` من لينكس.
