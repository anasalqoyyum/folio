#!/bin/sh
set -eu
mkdir -p dist
for os in linux darwin windows; do
  for arch in amd64 arm64; do
    name="folio-${os}-${arch}"
    if [ "$os" = windows ]; then name="$name.exe"; fi
    CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -ldflags="-s -w" -o "dist/$name" ./cmd/folio
  done
done
cd dist
sha256sum folio-* > SHA256SUMS
