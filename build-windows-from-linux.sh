#!/usr/bin/env bash
# Cross-compile the Windows .exe from Linux (Gio on Windows does not need cgo).
set -euo pipefail
cd "$(dirname "$0")"
APP=helwan-pdf-tools
mkdir -p bin
go mod tidy
# embed the .exe icon (taskbar / Start menu / title bar); needs internet once to fetch rsrc
go run github.com/akavel/rsrc@latest -ico assets/icon.ico -arch amd64 -o rsrc_windows_amd64.syso
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags='-s -w -H=windowsgui' -o "bin/$APP.exe" .
echo "Built: bin/$APP.exe"
