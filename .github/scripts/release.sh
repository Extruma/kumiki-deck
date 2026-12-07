#!/usr/bin/env bash
# Legt für jede Version ohne Release eins an (Tag v<version> wird dabei erzeugt):
# kumikideck-<v>.exe, extruma-deck-widget-<v>.zip, SHA256SUMS-<v>.txt, winget-manifest-<v>.zip und die Änderungen
# aus CHANGELOG.md (Abschnitt "## <version> …").
# Versionen: .github/versions.txt (ältere, mit Commit) + aktuelle Version aus main.go (HEAD).
set -euo pipefail
cp CHANGELOG.md /tmp/CHANGELOG.md
# Zurückgezogene Versionen entfernen (Release und Tag)
if [ -f .github/withdrawn.txt ]; then
  grep -v '^#' .github/withdrawn.txt | grep -v '^[[:space:]]*$' | while read -r v; do
    if gh release view "v$v" >/dev/null 2>&1; then
      gh release delete "v$v" --yes --cleanup-tag
      echo "Release v$v gelöscht"
    elif git ls-remote --exit-code --tags origin "refs/tags/v$v" >/dev/null 2>&1; then
      git push origin --delete "refs/tags/v$v"
      echo "Tag v$v gelöscht"
    fi
  done
fi
cur=$(sed -n 's/^var Version = "\(.*\)"/\1/p' app/cmd/kumikideck/main.go)
list=$( { grep -v '^#' .github/versions.txt | grep -v '^[[:space:]]*$' || true; echo "$cur $(git rev-parse HEAD)"; } | sort -t. -k1,1n -k2,2n -k3,3n -u -s -k1,1 )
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
  # winget-Manifeste (für microsoft/winget-pkgs)
  bash .github/scripts/winget.sh "$v" "$out/kumikideck-$v.exe" "/tmp/winget-$v" >/dev/null
  (cd "/tmp/winget-$v" && zip -q "$out/winget-manifest-$v.zip" ./*.yaml)
  notes="/tmp/notes-$v.md"
  awk -v v="$v" 'index($0, "## " v " ") == 1 { f = 1; next } /^## / && f { exit } f' /tmp/CHANGELOG.md > "$notes"
  [ -s "$notes" ] || echo "Änderungen: siehe CHANGELOG.md" > "$notes"
  printf '\n---\n**Installation:** `kumikideck-%s.exe` herunterladen, starten, dann *Einstellungen → Kumiki koppeln*. Anleitung: [INSTALLATION.md](https://github.com/%s/blob/%s/docs/INSTALLATION.md)\n' \
    "$v" "$GITHUB_REPOSITORY" "$sha" >> "$notes"
  gh release create "$t" "$out"/* --target "$sha" --title "Kumiki Deck $v" --notes-file "$notes"
  git worktree remove --force "$dir"
  echo "Release $t angelegt"
  [ -z "${GITHUB_OUTPUT:-}" ] || echo "created=$v" >> "$GITHUB_OUTPUT"
done
