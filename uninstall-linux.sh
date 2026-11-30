#!/usr/bin/env bash
set -euo pipefail
APP=helwan-pdf-tools
if [[ "${1:-}" == "--system" ]]; then PREFIX=/usr; else PREFIX="$HOME/.local"; fi
rm -f "$PREFIX/bin/$APP" "$PREFIX/share/applications/$APP.desktop"
for s in 16 24 32 48 64 128 256 512; do rm -f "$PREFIX/share/icons/hicolor/${s}x${s}/apps/$APP.png"; done
echo "Removed from $PREFIX"
