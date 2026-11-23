#!/usr/bin/env bash
# PC 버전 빌드: Windows 실행 파일과 macOS 앱을 dist/ 에 만듭니다.
# 필요: Go 1.23 이상, python3, zip
set -euo pipefail
cd "$(dirname "$0")/.."
VER=$(grep -oP 'appVersion = "\K[^"]+' main.go)
APP="디스크 정리 도우미.app"
rm -rf dist && mkdir -p dist

echo "== Windows (amd64)"
GOOS=windows GOARCH=amd64 go build -trimpath -ldflags "-H windowsgui -s -w" -o "dist/디스크정리도우미.exe" .

echo "== macOS (arm64 + amd64 유니버설)"
tmp=$(mktemp -d)
GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags "-s -w" -o "$tmp/arm64" .
GOOS=darwin GOARCH=amd64 go build -trimpath -ldflags "-s -w" -o "$tmp/amd64" .
mkdir -p "$tmp/$APP/Contents/MacOS" "$tmp/$APP/Contents/Resources"
python3 scripts/macfat.py "$tmp/$APP/Contents/MacOS/DiskCleanupHelper" "$tmp/arm64" "$tmp/amd64"
chmod +x "$tmp/$APP/Contents/MacOS/DiskCleanupHelper"
sed "s|<string>2.0.0</string>|<string>$VER</string>|" build/Info.plist > "$tmp/$APP/Contents/Info.plist"
cp build/icon.icns "$tmp/$APP/Contents/Resources/icon.icns"
(cd "$tmp" && zip -qry "$OLDPWD/dist/디스크정리도우미-mac.zip" "$APP")
rm -rf "$tmp"

ls -la dist
