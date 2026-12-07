# Installation und Einrichtung

## Voraussetzungen

- Kumiki mit Firmware **0.24.1 oder neuer** (Update über die Geräteseite des Kumiki → „Software-Update“).
- Windows 10 oder 11, PC und Kumiki im selben WLAN bzw. Subnetz.
- Optional: OBS Studio mit aktiviertem WebSocket-Server, Home Assistant mit Langzeit-Token.

## 1. App starten

`kumikideck.exe` an einen festen Ort legen (z. B. `C:\Programme\KumikiDeck\`) und starten. Es gibt
keine Installation.

- **SmartScreen**: Die EXE ist (noch) nicht signiert. „Weitere Informationen → Trotzdem ausführen“.
- **Firewall**: Beim ersten Start fragt Windows nach Port 8765. Nur **private Netzwerke** erlauben.
- Unten rechts erscheint das Tray-Symbol. Rechtsklick → „Einstellungen öffnen“, „Mit Windows
  starten“, „Beenden“.

## 2. Kumiki einrichten (automatisch)

**Einstellungen → Kumiki koppeln → Automatisch**:

| Feld | Inhalt |
| --- | --- |
| IP-Adresse | Adresse des Kumiki, z. B. `172.16.1.158` (steht in den Geräteeinstellungen am Kumiki) |
| Passwort | nur wenn die Geräteseite des Kumiki gesperrt ist |
| Name dieses Geräts | so erscheint der PC am Kumiki unter „Lokale Sender“ (Standard: Rechnername) |

![Einrichtungsassistent](bilder/ui-einrichtung.png)

Auf **Einrichten** klicken. Die App zeigt jeden Schritt an:

1. Kumiki erreichen
2. Geräteseite entsperren (nur mit Passwort)
3. Widget installieren (nur wenn eine andere Version installiert ist)
4. Sender koppeln und importieren (für Live-Zustände vom PC zum Kumiki)
5. Freigaben „Tastenseiten vom PC“, „Tastendrücke an den PC“ und Ton eintragen, Widget einschalten
6. Verbindung testen

Schlägt ein Schritt fehl, steht der Grund daneben. Details stehen unter **Einstellungen → Protokoll**.

## 3. Manuell einrichten (falls gewünscht)

Umschalter **Manuell** im selben Bereich. Die App zeigt alle Werte zum Kopieren:

1. `extruma-deck.zip` auf der Geräteseite des Kumiki unter „Meine Widgets“ hochladen und aktivieren.
2. Am Kumiki in den Einstellungen von „Kumiki Deck“ unter „Lokale Sender“ einen Sender koppeln und
   die heruntergeladene Datei in der App importieren.
3. Beide Freigaben mit Adresse (`https://<PC-IP>:8765`), SHA-256-Fingerabdruck und Bearer-Token
   eintragen und die Haken setzen, „Ton ausgeben“ erlauben, speichern.

## 4. Updates

Oben in der Übersicht zeigt **„Updates“**, ob alles aktuell ist (grün) oder ob es etwas Neues gibt (rot).
Ein Klick öffnet **Einstellungen → Updates**:

- **App:** Die App fragt einmal täglich bei GitHub (Releases von Extruma/kumiki-deck) nach einer neuen
  Version; „Jetzt prüfen“ fragt sofort. **Jetzt installieren** lädt die neue EXE, prüft die
  SHA-256-Prüfsumme aus dem Release, ersetzt die EXE und startet die App neu. Abschaltbar mit
  „Täglich nach neuen Versionen suchen“.
- **Widget:** Jede App-Version bringt ihr passendes Widget mit. Ist das Widget auf dem Kumiki älter,
  installiert **Widget aktualisieren** es und richtet Sender und Freigaben automatisch neu ein (die
  Kumiki-Firmware setzt beides bei jedem Widget-Update zurück). Reihenfolge also: erst App, dann Widget.

## 5. Ausrichtung

Hochkant ist Standard. Für einen quer liegenden Kumiki (z. B. in einer Halterung) oben in der Vorschau auf **Quer** umschalten – alle Seiten
tauschen dabei Zeilen und Spalten. Danach speichern.

## Häufige Probleme

| Meldung | Ursache und Lösung |
| --- | --- |
| „PC offline“ am Kumiki | Firewall blockiert Port 8765, falsche Adresse in der Freigabe oder App nicht gestartet |
| „PC-Token falsch“ | Token in der App neu erzeugt → Einrichtung erneut ausführen |
| Sender-Test HTTP 403 | Widget ausgeschaltet oder Sender nach Widget-Update gelöscht → Einrichtung erneut ausführen |
| „Bitte entsperre die Geräteseite“ | Passwort der Kumiki-Geräteseite im Assistenten eintragen |
| „Ausführungslimit erreicht“ | ältere Widget-Version → Widget-Update ausführen |
