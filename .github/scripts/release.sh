#!/usr/bin/env bash
# Legt für jede Version ohne Release eins an (Tag v<version> wird dabei erzeugt):
# kumikideck-<v>.exe, extruma-deck-widget-<v>.zip, SHA256SUMS-<v>.txt und die Änderungen
# aus CHANGELOG.md (Abschnitt "## <version> …").
# Versionen: .github/versions.txt (ältere, mit Commit) + aktuelle Version aus main.go (HEAD).
set -euo pipefail
cp CHANGELOG.md /tmp/CHANGELOG.md
cur=$(sed -n 's/^var Version = "\(.*\)"/\1/p' app/cmd/kumikideck/main.go)
list=$( { grep -v '^#' .github/versions.txt | grep -v '^[[:space:]]*$'; echo "$cur $(git rev-parse HEAD)"; } | sort -t. -k1,1n -k2,2n -k3,3n -u -s -k1,1 )
echo "$list" | while read -r v sha; do
  [ -n "$v" ] || continue
  t="v$v"
  if gh release view "$t" >/dev/null 2>&1; then
    continue
  fi
  dir="/tmp/build-$v"
  out="/tmp/out-$v"
  mkdir -p "$out"
  git worktree add --force --detach "$dir" "$sha" >/dev/null
  (cd "$dir/app" && GOOS=windows GOARCH=amd64 CGO_ENABLED=0 \
    go build -trimpath -ldflags "-H windowsgui -s -w -X main.Version=$v" -o "$out/kumikideck-$v.exe" ./cmd/kumikideck)
  cp "$dir/app/internal/widgetup/extruma-deck.zip" "$out/extruma-deck-widget-$v.zip"
  (cd "$out" && sha256sum -- * > "SHA256SUMS-$v.txt")
  notes="/tmp/notes-$v.md"
  awk -v v="$v" 'index($0, "## " v " ") == 1 { f = 1; next } /^## / && f { exit } f' /tmp/CHANGELOG.md > "$notes"
  [ -s "$notes" ] || echo "Änderungen: siehe CHANGELOG.md" > "$notes"
  printf '\n---\n**Installation:** `kumikideck-%s.exe` herunterladen, starten, dann *Einstellungen → Kumiki koppeln*. Anleitung: [INSTALLATION.md](https://github.com/%s/blob/%s/docs/INSTALLATION.md)\n' \
    "$v" "$GITHUB_REPOSITORY" "$sha" >> "$notes"
  gh release create "$t" "$out"/* --target "$sha" --title "Kumiki Deck $v" --notes-file "$notes"
  git worktree remove --force "$dir"
  echo "Release $t angelegt"
done
