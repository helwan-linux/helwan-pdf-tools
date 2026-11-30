pkgname=helwan-pdf-tools
pkgver=0.1.0
pkgrel=2
pkgdesc="Offline PDF toolkit with Arabic support, OCR, document conversion and page arranging"
arch=('x86_64')
url="https://github.com/helwan-linux/helwan-pdf-tools"
license=('GPL-3.0-or-later')

depends=(
  'libx11'
  'libxcursor'
  'libxkbcommon'
  'libxkbcommon-x11'
  'mesa'
  'wayland'
  'xdg-desktop-portal'
  'xdg-desktop-portal-gtk'
  'poppler'
  'tesseract'
  'tesseract-data-ara'
  'tesseract-data-eng'
  'noto-fonts'
)

makedepends=(
  'go'
  'gcc'
  'pkgconf'
)

source=(
  "git+https://github.com/helwan-linux/helwan-pdf-tools.git"
)

sha256sums=('SKIP')

build() {
  cd "$srcdir/helwan-pdf-tools"

  export CGO_ENABLED=1

  go mod download

  go build \
    -tags novulkan \
    -trimpath \
    -ldflags='-s -w' \
    -o helwan-pdf-tools .
}

package() {
  cd "$srcdir/helwan-pdf-tools"

  install -Dm755 helwan-pdf-tools \
    "$pkgdir/usr/bin/helwan-pdf-tools"

  install -Dm644 helwan-pdf-tools.desktop \
    "$pkgdir/usr/share/applications/helwan-pdf-tools.desktop"

  for size in 16 24 32 48 64 128 256 512 1024; do
    install -Dm644 "assets/icon-${size}.png" \
      "$pkgdir/usr/share/icons/hicolor/${size}x${size}/apps/helwan-pdf-tools.png"
  done
}
