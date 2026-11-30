#!/usr/bin/env bash
# Installs the binary, the menu entry (.desktop) and the icons.
#   ./install-linux.sh            -> per-user install in ~/.local
#   sudo ./install-linux.sh --system -> system-wide install in /usr
set -euo pipefail
cd "$(dirname "$0")"
APP=helwan-pdf-tools

if [[ "${1:-}" == "--system" ]]; then PREFIX=/usr; else PREFIX="$HOME/.local"; fi

[[ -x bin/$APP ]] || ./build-linux.sh

install -Dm755 "bin/$APP" "$PREFIX/bin/$APP"
for s in 16 24 32 48 64 128 256 512; do
  install -Dm644 "assets/icon-$s.png" "$PREFIX/share/icons/hicolor/${s}x${s}/apps/$APP.png"
done
# absolute Exec path: the menu entry then works even if $PREFIX/bin is not in PATH
mkdir -p "$PREFIX/share/applications"
sed "s|^Exec=.*|Exec=$PREFIX/bin/$APP|" "$APP.desktop" > "$PREFIX/share/applications/$APP.desktop"
chmod 644 "$PREFIX/share/applications/$APP.desktop"

command -v gtk-update-icon-cache >/dev/null && gtk-update-icon-cache -qtf "$PREFIX/share/icons/hicolor" 2>/dev/null || true
command -v update-desktop-database >/dev/null && update-desktop-database -q "$PREFIX/share/applications" 2>/dev/null || true

echo "Installed to $PREFIX  (make sure $PREFIX/bin is in your PATH)"

# optional helper programs (features degrade gracefully when they are missing)
echo
echo "Optional helper programs:"
chk() { if command -v "$1" >/dev/null 2>&1; then echo "  [ok]      $2"; else echo "  [missing] $2  ->  $3"; fi; }
chk soffice   "LibreOffice (DOCX/TXT/HTML -> PDF, Arabic stamps)" "sudo pacman -S libreoffice-fresh"
chk pdftoppm  "poppler (page preview, PDF -> images/text/HTML)"   "sudo pacman -S poppler"
chk tesseract "Tesseract (OCR)"                                    "sudo pacman -S tesseract tesseract-data-ara tesseract-data-eng"
fc-list :lang=ar family 2>/dev/null | grep -q . && echo "  [ok]      an Arabic font is installed" || echo "  [missing] Arabic font  ->  sudo pacman -S noto-fonts-arabic (or ttf-dejavu)"
