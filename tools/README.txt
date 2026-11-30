Optional: portable helper programs
==================================
Helwan PDF Tools looks for its helper programs in this order:
  1. next to the program (or in this "tools" folder, one sub-folder level deep)
  2. your PATH
  3. the usual install locations (e.g. C:\Program Files\LibreOffice\program)

Features and the program they need:
  Convert DOCX/TXT/HTML -> PDF, Arabic text/notes/watermarks/numbering ... LibreOffice (soffice)
  Page preview, PDF -> images / text / HTML, OCR ............................ poppler (pdftoppm, pdftocairo, pdftotext, pdftohtml)
  OCR ....................................................................... Tesseract + language data (ara, eng ...)

Windows (any one of these):
  winget install TheDocumentFoundation.LibreOffice
  winget install oschwartz10612.Poppler
  winget install UB-Mannheim.TesseractOCR      (tick "Arabic" in the installer)
or unzip a poppler release into  tools\poppler\  (the folder that contains Library\bin).

Arch / Helwan Linux:
  sudo pacman -S --needed libreoffice-fresh poppler tesseract tesseract-data-ara tesseract-data-eng noto-fonts-arabic
Debian / Ubuntu:
  sudo apt install libreoffice-writer poppler-utils tesseract-ocr tesseract-ocr-ara fonts-noto-core
