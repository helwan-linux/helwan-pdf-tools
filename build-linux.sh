#!/usr/bin/env bash
# Gio needs cgo on Linux (X11/Wayland/EGL), so CGO_ENABLED must be 1.
# Build dependencies:
#   Arch/Helwan : sudo pacman -S --needed base-devel pkgconf wayland libxkbcommon libx11 libxcursor libxkbcommon-x11 mesa vulkan-headers
#   Debian/Ubuntu: sudo apt install gcc pkg-config libwayland-dev libx11-dev libxkbcommon-x11-dev libgles2-mesa-dev libegl1-mesa-dev libxcursor-dev libvulkan-dev
set -euo pipefail
cd "$(dirname "$0")"
APP=helwan-pdf-tools

command -v go  >/dev/null || { echo "go is not installed";  exit 1; }
command -v gcc >/dev/null || { echo "gcc is not installed (see the header of this script)"; exit 1; }

# warn (do not fail) about missing development libraries
missing=()
if command -v pkg-config >/dev/null; then
  for lib in wayland-client wayland-cursor wayland-egl xkbcommon x11 xkbcommon-x11 egl xcursor; do
    pkg-config --exists "$lib" || missing+=("$lib")
  done
  if ((${#missing[@]})); then echo "warning: missing dev packages for: ${missing[*]} (see the header of this script)"; fi
else
  echo "warning: pkg-config not found - cannot check Gio's native dependencies"
fi

mkdir -p bin
go mod tidy
# if the Vulkan headers are missing, build with:  GIO_TAGS=novulkan ./build-linux.sh
CGO_ENABLED=1 go build -tags "${GIO_TAGS:-}" -trimpath -ldflags='-s -w' -o "bin/$APP" .
echo "Built: bin/$APP"
