# Kumiki Deck über winget

Ziel: `winget install Extruma.KumikiDeck` – und Updates mit `winget upgrade Extruma.KumikiDeck`
(oder wie bisher direkt in der App).

## Was schon automatisch passiert

- Jedes Release enthält `winget-manifest-<version>.zip` mit den vier Manifest-Dateien
  (Paket `Extruma.KumikiDeck`, Typ *portable*, Befehl `kumikideck`).
- Ist im Repository das Secret `WINGET_TOKEN` gesetzt, reicht der Workflow jede neue Version
  automatisch als Pull Request bei [microsoft/winget-pkgs](https://github.com/microsoft/winget-pkgs) ein.
  Microsoft prüft und übernimmt sie meist innerhalb von 1–3 Tagen.

## Einmalig: die erste Version einreichen

Die erste Version muss einmal von Hand eingereicht werden (danach geht es automatisch):

1. Unter Windows `wingetcreate` installieren: `winget install wingetcreate`
2. Manifest-ZIP der aktuellen Version vom Release laden und entpacken, z. B. nach `C:\winget\`.
3. Prüfen: `winget validate C:\winget` und testweise `winget install --manifest C:\winget`
   (dafür einmalig `winget settings --enable LocalManifestFiles` als Administrator).
4. Einreichen: `wingetcreate submit --token <GitHub-Token> C:\winget`
   – oder per Hand einen Pull Request an microsoft/winget-pkgs mit den Dateien unter
   `manifests/e/Extruma/KumikiDeck/<version>/`.

## Token für die automatischen Updates

1. GitHub → Settings → Developer settings → *Personal access tokens (classic)* → neues Token
   mit dem Recht `public_repo`.
2. Einmal einen Fork von microsoft/winget-pkgs im eigenen Konto anlegen (der Workflow nutzt ihn).
3. Im Repository *Settings → Secrets and variables → Actions* das Secret `WINGET_TOKEN` anlegen.

## Hinweise

- winget legt die EXE unter `%LOCALAPPDATA%\Microsoft\WinGet\Packages\…` ab. Die Einstellungen liegen
  wie immer unter `%APPDATA%\KumikiDeck` und bleiben bei Updates und Neuinstallation erhalten.
- Das Update in der App funktioniert auch bei einer winget-Installation; vor jedem Update wird die
  Konfiguration gesichert. `winget list` zeigt danach eventuell noch die alte Version, bis winget
  selbst aktualisiert – das ist harmlos.
- Ohne Code-Signatur zeigt Windows beim ersten Start ggf. die SmartScreen-Warnung (siehe
  [SIGNIERUNG.md](SIGNIERUNG.md)).
