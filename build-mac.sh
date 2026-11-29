#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"
GO=${GO:-$(command -v go || true)}
if [[ -z "$GO" ]]; then echo 'Go 1.26+ not found; set GO=/path/to/go' >&2; exit 1; fi
OUT=dist/macos; mkdir -p "$OUT"
TMP=$(mktemp -d); trap 'rm -rf "$TMP"' EXIT

APP="$TMP/Homecraft Launcher.app"
mkdir -p "$APP/Contents/MacOS" "$APP/Contents/Resources"

# Универсальный движок: отдельные сборки под обе архитектуры, затем lipo.
for arch in arm64 amd64; do
  GOOS=darwin GOARCH="$arch" CGO_ENABLED=0 "$GO" build -trimpath -ldflags='-s -w' -o "$TMP/engine-$arch" .
done
lipo -create "$TMP/engine-arm64" "$TMP/engine-amd64" -output "$APP/Contents/MacOS/HomecraftLauncher"
cp launcher_mac.applescript "$APP/Contents/Resources/Homecraft Launcher.applescript"
cat > "$APP/Contents/Info.plist" <<'PLIST'
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict>
<key>CFBundleExecutable</key><string>HomecraftLauncher</string>
<key>CFBundleIdentifier</key><string>ru.p7z.homecraft.launcher</string>
<key>CFBundleName</key><string>Homecraft Launcher</string>
<key>CFBundlePackageType</key><string>APPL</string>
<key>CFBundleShortVersionString</key><string>1.0.0</string>
<key>LSMinimumSystemVersion</key><string>12.0</string>
</dict></plist>
PLIST

# Установщик — отдельная сборка (тег macsetup) с вложенным .app.
ditto -c -k --sequesterRsrc --keepParent "$APP" "$TMP/HomecraftLauncherApp.zip"
mkdir -p "$TMP/setupsrc"
cp go.mod setup_mac.go "$TMP/HomecraftLauncherApp.zip" "$TMP/setupsrc/"
(
  cd "$TMP/setupsrc"
  GOOS=darwin GOARCH=arm64 CGO_ENABLED=0 "$GO" build -tags macsetup -trimpath -ldflags='-s -w' -o "$TMP/HomecraftSetup-arm64" .
  GOOS=darwin GOARCH=amd64 CGO_ENABLED=0 "$GO" build -tags macsetup -trimpath -ldflags='-s -w' -o "$TMP/HomecraftSetup-amd64" .
)
lipo -create "$TMP/HomecraftSetup-arm64" "$TMP/HomecraftSetup-amd64" -output "$TMP/HomecraftSetup"

DMG="$OUT/HomecraftSetup.dmg"; rm -f "$DMG"
hdiutil create -quiet -volname "Homecraft Setup" -srcfolder "$TMP/HomecraftSetup" -format UDZO "$DMG"
shasum -a 256 "$DMG" > "$DMG.sha256"
echo "Created $DMG"
