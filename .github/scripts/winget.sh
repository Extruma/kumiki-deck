#!/usr/bin/env bash
# Erzeugt die winget-Manifeste (Format 1.6) für eine Version:
#   winget.sh <version> <exe-datei> <zielordner>
# Ergebnis: <ziel>/Extruma.KumikiDeck.yaml, .installer.yaml, .locale.de-DE.yaml, .locale.en-US.yaml
# Diese Dateien gehören nach microsoft/winget-pkgs unter manifests/e/Extruma/KumikiDeck/<version>/.
set -euo pipefail
v="$1"; exe="$2"; out="$3"
repo="${GITHUB_REPOSITORY:-Extruma/kumiki-deck}"
sha=$(sha256sum "$exe" | cut -d' ' -f1 | tr 'a-f' 'A-F')
url="https://github.com/$repo/releases/download/v$v/kumikideck-$v.exe"
id="Extruma.KumikiDeck"
mkdir -p "$out"
hdr='# yaml-language-server: $schema=https://aka.ms/winget-manifest'
cat > "$out/$id.yaml" <<Y
$hdr.version.1.6.0.schema.json
PackageIdentifier: $id
PackageVersion: $v
DefaultLocale: de-DE
ManifestType: version
ManifestVersion: 1.6.0
Y
cat > "$out/$id.installer.yaml" <<Y
$hdr.installer.1.6.0.schema.json
PackageIdentifier: $id
PackageVersion: $v
InstallerType: portable
Commands:
- kumikideck
ReleaseDate: $(date -u +%F)
Installers:
- Architecture: x64
  InstallerUrl: $url
  InstallerSha256: $sha
ManifestType: installer
ManifestVersion: 1.6.0
Y
loc() { # <locale> <kurz> <beschreibung> <typ>
cat > "$out/$id.locale.$1.yaml" <<Y
$hdr.$4.1.6.0.schema.json
PackageIdentifier: $id
PackageVersion: $v
PackageLocale: $1
Publisher: Extruma
PublisherUrl: https://extruma.de
PublisherSupportUrl: https://github.com/$repo/issues
Author: Yannik Blees
PackageName: Kumiki Deck
PackageUrl: https://github.com/$repo
License: MIT with Commons Clause
LicenseUrl: https://github.com/$repo/blob/main/LICENSE
Copyright: Copyright 2026 Yannik Blees / Extruma
ShortDescription: "$2"
Description: "$3"
Tags:
- kumiki
- streamdeck
- obs
- streaming
- macro
ReleaseNotesUrl: https://github.com/$repo/releases/tag/v$v
ManifestType: $4
ManifestVersion: 1.6.0
Y
}
loc de-DE "Macht den Kumiki zum Touch-Stream-Deck für Windows" \
  "PC-App und Widget, die den Kumiki (ESP32-S3) in ein Stream Deck verwandeln: OBS, Home Assistant, Tastenkürzel, Programme, Lautstärke, Spotify, Twitch- und YouTube-Status." defaultLocale
loc en-US "Turns the Kumiki into a touch stream deck for Windows" \
  "Windows app and widget that turn the Kumiki (ESP32-S3) into a stream deck: OBS, Home Assistant, hotkeys, apps, volume, Spotify, Twitch and YouTube status." locale
echo "winget-Manifeste für $v in $out"
