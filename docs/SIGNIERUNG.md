# Code-Signatur der EXE

Eine signierte EXE vermeidet die SmartScreen-Meldung „Der Computer wurde durch Windows geschützt“
und senkt Fehlalarme von Virenscannern. Stand Dezember 2026:

## Azure Artifact Signing (früher „Trusted Signing“)

- Günstigste Option (Basic-Tarif rund 10 US-$ pro Monat, bezahltes Azure-Abo nötig).
- **Öffentlich vertrauenswürdige Zertifikate gibt es nur für Organisationen in den USA, Kanada,
  der EU und Großbritannien und für Einzelpersonen in den USA und Kanada.**
- Für Extruma heißt das: Als Einzelperson aus Deutschland geht es derzeit nicht. Als Unternehmen
  prüft Microsoft die Organisation (Handelsregister bzw. offizielle Unterlagen, Adresse, Bankbeleg).
  Einzelunternehmen ohne Registereintrag werden dabei häufig abgelehnt – vorher klären, welche
  Nachweise akzeptiert werden.
- Wenn es klappt: Konto, Identitätsprüfung und Zertifikatsprofil in Azure anlegen, dann im Workflow
  mit `azure/trusted-signing-action` (Windows-Runner) signieren. Zugangsdaten nur als GitHub-Secrets.

## Alternative: OV-Zertifikat einer Zertifizierungsstelle

- z. B. Certum (Open-Source-Zertifikat für Einzelpersonen, günstig), Sectigo, SSL.com.
- Seit 2023 liegt der Schlüssel immer auf Hardware (USB-Token) oder in einem Cloud-HSM; für den
  GitHub-Workflow eignet sich ein Cloud-Dienst (z. B. SSL.com eSigner, Certum SimplySign).
- SmartScreen vertraut OV-Zertifikaten erst nach einiger Zeit („Reputation“, wächst mit den Downloads).

## Was ohne Signatur hilft

- Releases nur über GitHub verteilen, SHA-256-Prüfsummen liegen bei (`SHA256SUMS-<version>.txt`).
- Neue Versionen bei Microsoft zur Prüfung einreichen (Security Intelligence → „Submit a file“),
  falls Defender anschlägt.
