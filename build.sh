#!/usr/bin/env bash
# Builds dist/SmileBoosterSetup.exe (and dist/SmileBooster.exe) for Windows x64.
# Works on Linux, macOS or Windows (Git Bash) with Go 1.24+. All libraries are in
# third_party/. The recording engine (payload/ffmpeg.exe, 134 MB) is too big for the
# Git repository: the first build downloads it from this project's "build-files"
# release and checks it.
set -euo pipefail
cd "$(dirname "$0")"
export GOFLAGS=-mod=mod GOPROXY=off GOTOOLCHAIN=local CGO_ENABLED=0
VERSION=$(sed -n 's/^const Version = "\(.*\)"/\1/p' internal/config/config.go)
mkdir -p build dist cmd/setup/payload

echo "== resources"
go build -o build/mkres ./tools/mkres
./build/mkres -manifest assets/app.manifest -ico assets/icon.ico -name "Smile Booster" \
  -desc "Smile Booster" -file SmileBooster.exe -version "$VERSION" -out cmd/smilebooster/rsrc_windows_amd64.syso
./build/mkres -manifest assets/setup.manifest -ico assets/icon.ico -name "Smile Booster" \
  -desc "Smile Booster Setup" -file SmileBoosterSetup.exe -version "$VERSION" -out cmd/setup/rsrc_windows_amd64.syso

echo "== SmileBooster.exe"
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o dist/SmileBooster.exe ./cmd/smilebooster

FFMPEG_URL="https://github.com/Smile4Gaming/SmileBooster/releases/download/build-files/ffmpeg.exe"
FFMPEG_SHA256="9242a6d370c112c33f28e05ca8355aa956aac3c0458efde33de0c0a15c9d8ce0"
if [ ! -f payload/ffmpeg.exe ]; then
  echo "== downloading the recording engine (ffmpeg.exe, 134 MB)"
  curl -fL --retry 3 -o payload/ffmpeg.exe.part "$FFMPEG_URL"
  if command -v sha256sum >/dev/null 2>&1; then sum=$(sha256sum payload/ffmpeg.exe.part); else sum=$(shasum -a 256 payload/ffmpeg.exe.part); fi
  if [ "${sum%% *}" != "$FFMPEG_SHA256" ]; then
    rm -f payload/ffmpeg.exe.part
    echo "ffmpeg.exe download is damaged (checksum mismatch). Try again." >&2
    exit 1
  fi
  mv payload/ffmpeg.exe.part payload/ffmpeg.exe
fi

echo "== payload"
gzip -9 -n -c dist/SmileBooster.exe > cmd/setup/payload/SmileBooster.exe.gz
gzip -9 -n -c payload/PawnIO_setup.exe > cmd/setup/payload/PawnIO_setup.exe.gz
# the recording engine is big: compress it only when it changed
if [ ! -f cmd/setup/payload/ffmpeg.exe.gz ] || [ payload/ffmpeg.exe -nt cmd/setup/payload/ffmpeg.exe.gz ]; then
  gzip -6 -n -c payload/ffmpeg.exe > cmd/setup/payload/ffmpeg.exe.gz
fi
cp THIRD-PARTY-NOTICES.txt cmd/setup/payload/THIRD-PARTY-NOTICES.txt

echo "== SmileBoosterSetup.exe"
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o dist/SmileBoosterSetup.exe ./cmd/setup
ls -la dist
