#!/usr/bin/env bash
# Builds dist/SmileBoosterSetup.exe (and dist/SmileBooster.exe) for Windows x64.
# Works on Linux, macOS or Windows (Git Bash) with Go 1.24+. No internet needed:
# all libraries are in third_party/ and the bundled programs in payload/.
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

# The recording engine is kept compressed (payload/ffmpeg.exe.gz) so it fits in Git.
# To use a newer FFmpeg, put its ffmpeg.exe in payload/ and it gets compressed here.
if [ -f payload/ffmpeg.exe ] && { [ ! -f payload/ffmpeg.exe.gz ] || [ payload/ffmpeg.exe -nt payload/ffmpeg.exe.gz ]; }; then
  echo "== compressing payload/ffmpeg.exe"
  gzip -9 -n -c payload/ffmpeg.exe > payload/ffmpeg.exe.gz
fi

echo "== payload"
gzip -9 -n -c dist/SmileBooster.exe > cmd/setup/payload/SmileBooster.exe.gz
gzip -9 -n -c payload/PawnIO_setup.exe > cmd/setup/payload/PawnIO_setup.exe.gz
cp payload/ffmpeg.exe.gz cmd/setup/payload/ffmpeg.exe.gz
cp THIRD-PARTY-NOTICES.txt cmd/setup/payload/THIRD-PARTY-NOTICES.txt

echo "== SmileBoosterSetup.exe"
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-s -w -H windowsgui" -o dist/SmileBoosterSetup.exe ./cmd/setup
ls -la dist
