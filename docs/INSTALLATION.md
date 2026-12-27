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

Vor jedem App-Update sichert die App die Konfiguration automatisch (siehe unten). Die neue Fassung
wird als `kumikideck.exe` im Ordner der bisherigen EXE gespeichert; heruntergeladene ältere
`kumikideck-<Version>.exe` in diesem Ordner löscht die App beim nächsten Start. Installation und
Updates über winget: [WINGET.md](WINGET.md).

## Mehrere Kumikis an einem PC

Unter **Einstellungen → Kumiki koppeln → Automatisch** gibt es unten „Weitere Kumikis an diesem PC“:
Name, IP-Adresse, Profil (oder „wie Haupt-Kumiki“) und ggf. das Passwort der Geräteseite eintragen,
**Hinzufügen**, dann **Einrichten**. Die App installiert das Widget, koppelt einen eigenen Sender und
trägt die Freigaben ein. Jeder Kumiki blättert unabhängig; Tastendrücke führen die Tasten seines
Profils aus. Die App erkennt die Geräte an ihrer IP-Adresse – am besten im Router eine feste IP
für jeden Kumiki vergeben.

## Mehrere PCs mit einem Kumiki

Der Kumiki bleibt mit einem PC verbunden (Haupt-PC). Einzelne Aktionen können auf einem zweiten PC
laufen, z. B. dem Laptop daneben:

1. Auf dem zweiten PC Kumiki Deck starten: *Einstellungen → Mehrere PCs → „Dieser PC darf gesteuert
   werden“* einschalten und den Code kopieren (z. B. per Chat an dich selbst).
2. Auf dem Haupt-PC unter *Mehrere PCs* den Code einfügen → **PC hinzufügen** (die Verbindung wird getestet).
3. An einer Taste unter *Aktionen* bei **Ausführen auf** den zweiten PC wählen und speichern.

Beide PCs müssen an sein und Kumiki Deck laufen haben. Auf dem zweiten PC muss die Windows-Firewall den
Zugriff erlauben (siehe unten).

## Windows-Firewall

Beim ersten Start fragt Windows, ob Kumiki Deck im Netzwerk erreichbar sein darf. Wurde das abgelehnt,
blockiert die Firewall den Kumiki – die App zeigt dann oben „Die Windows-Firewall blockiert Kumiki Deck“.
**Jetzt zulassen** (oder *Kumiki koppeln → Windows-Firewall → Freigabe einrichten*) entfernt die Sperre und
erlaubt den Zugriff nur aus dem eigenen Netz; Windows fragt dafür nach Administratorrechten.

## Sicherungen und Fehlerbericht

- Die App sichert die Konfiguration automatisch vor jedem Update, Import, jeder Einrichtung und
  jeder Wiederherstellung (die letzten 10, Ordner `%APPDATA%\KumikiDeck\backups`).
  **Einstellungen → Export, Import & Sicherung** zeigt sie; „Zurückholen“ stellt eine wieder her,
  „Jetzt sichern“ legt eine an. Zugangsdaten (Passwörter, Tokens) bleiben dabei die aktuellen.
- **Einstellungen → Protokoll & Fehlerbericht → Fehlerbericht herunterladen** erzeugt eine Textdatei
  mit Version, Status, Warnungen, Protokoll und der Konfiguration ohne Geheimnisse. Die Datei bitte
  an [kumiki-deck@extruma.de](mailto:kumiki-deck@extruma.de) schicken.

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
