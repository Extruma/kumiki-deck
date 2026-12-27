#!/bin/sh
# Copyright 2026 Yannik Blees / Extruma. MIT License mit Commons Clause (kein Verkauf), siehe LICENSE.
set -eu

cd "$(dirname "$0")/.."
if [ "$(uname -s)" != Darwin ]; then
    echo "Dieser Build benötigt macOS und die Xcode Command Line Tools." >&2
    exit 1
fi

app="$PWD/dist/Kumiki Deck.app"
mkdir -p "$app/Contents/MacOS" "$app/Contents/Resources"
CGO_ENABLED=1 GOOS=darwin GOARCH="$(go env GOHOSTARCH)" MACOSX_DEPLOYMENT_TARGET=13.0 \
    go build -trimpath -o "$app/Contents/MacOS/kumikideck" ./cmd/kumikideck
version=$("$app/Contents/MacOS/kumikideck" -version)
version=${version##* }

icons=$(mktemp -d)
trap 'rm -rf "$icons"' EXIT
mkdir "$icons/AppIcon.iconset"
for size in 16 32 128; do
    sips -z "$size" "$size" assets/icon/kumikideck-256.png --out "$icons/AppIcon.iconset/icon_${size}x${size}.png" >/dev/null
    double=$((size * 2))
    sips -z "$double" "$double" assets/icon/kumikideck-256.png --out "$icons/AppIcon.iconset/icon_${size}x${size}@2x.png" >/dev/null
done
cp assets/icon/kumikideck-256.png "$icons/AppIcon.iconset/icon_256x256.png"
iconutil -c icns "$icons/AppIcon.iconset" -o "$app/Contents/Resources/AppIcon.icns"

cat > "$app/Contents/Info.plist" <<PLIST
<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
    <key>CFBundleExecutable</key><string>kumikideck</string>
    <key>CFBundleIdentifier</key><string>de.extruma.kumikideck</string>
    <key>CFBundleName</key><string>Kumiki Deck</string>
    <key>CFBundleIconFile</key><string>AppIcon</string>
    <key>CFBundlePackageType</key><string>APPL</string>
    <key>CFBundleShortVersionString</key><string>$version</string>
    <key>CFBundleVersion</key><string>$version</string>
    <key>LSMinimumSystemVersion</key><string>13.0</string>
    <key>LSUIElement</key><true/>
</dict>
</plist>
PLIST

codesign --force --sign - "$app"
printf '%s\n' "$app"
