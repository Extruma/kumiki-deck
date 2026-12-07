# Kumiki Deck 0.2.0

Dein Kumiki wird quer zum Touch-Stream-Deck. Das Widget zeichnet die Tastenseiten, die die
PC-App „Kumiki Deck“ vorgibt. Ein Tipp geht über einen ntfy-Kanal an den PC, der die Aktion
ausführt. Voraussetzung: Firmware 0.23.1 oder neuer. Noch nicht auf einem Gerät getestet.

## Einrichtung

1. **ZIP hochladen:** Auf der Geräteseite des Kumiki unter „Widgets“ `extruma-deck.zip`
   installieren und die Seite „Kumiki Deck“ öffnen (Einstellungen).
2. **Ressource „Tastenseiten vom PC“ freigeben:** Adresse `https://<PC-IP>:8765`,
   SHA-256-Fingerabdruck des Zertifikats und Bearer-Token trägst du aus der PC-App
   („Kumiki koppeln“) ein. Dann den Lesezugriff erlauben und speichern.
3. **Einstellungen:** Bei „Relais-Topic“ das Topic aus der PC-App eintragen (beginnt mit
   `kd-`). Das Topic ist dein Passwort: nicht weitergeben. „ntfy-Token“ brauchst du nur für
   geschützte Topics oder einen eigenen Server, sonst leer lassen. „Klickton“ schaltet den
   Ton beim Tippen an oder aus.
4. **Freigaben:** Den Zugriff auf `ntfy.sh` und den Lautsprecher erlauben.
5. **Lokaler Sender (für Live-Zustände):** In den Widget-Einstellungen unter „Lokale Sender“
   einen Sender mit Name `PC` und Topic `deck` anlegen, „Sender koppeln“ wählen und die
   heruntergeladene Datei in der PC-App importieren. Ohne Sender funktioniert alles außer
   Live-Zuständen; das Widget lädt die Seiten dann alle 60 Sekunden neu.
6. **Widget aktivieren** (Schalter „Auf Kumiki aktiv“) und öffnen.

## Bedienung

- **Tippen:** Taste hellt kurz auf, Klickton, Aktion läuft am PC. Grün = ok, rot = Fehler.
- **Wischen links/rechts:** nächste/vorherige Seite (ohne Netz, alle Seiten liegen im Widget).
- **Statuszeile:** Seitenname, Seite x/y, Uhrzeit, LIVE, REC, STUMM (Mikro aus).
- **Fehlertexte:** „Relais fehlt“ (Topic leer oder ungültig), „PC offline“ (Modell nicht
  abrufbar, alte Tasten bleiben sichtbar), „Modell fehlt“ (noch nie geladen: PC-App,
  Freigabe, Fingerabdruck und Token prüfen), „PC-Token falsch“.
- Bis zu 4 schnelle Tipps werden gepuffert, weitere ignoriert („Zu schnell“).

## Grenzen

- Der kostenlose Dienst ntfy.sh erlaubt etwa 250 Nachrichten pro Tag (dazu ein Limit für
  schnelle Folgen). Viel Nutzung: ntfy-Abo oder eigener ntfy-Server mit öffentlichem
  DNS-Namen und gültigem Zertifikat. Dann in `widget.json` unter `permissions.hosts` und in
  `main.lua` (`https://ntfy.sh/`) den Host ändern und neu packen.
- Höchstens 32 Zeichenobjekte pro Seite: Ab 11 Tasten entfallen die Beschriftungen bei Tasten
  mit Symbol. Kein Long-Press, keine eigenen Schriften.

Lizenz: MIT mit Commons Clause (kostenlos nutzbar, Verkauf nicht erlaubt), © 2026 Yannik Blees / Extruma.
