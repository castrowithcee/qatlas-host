---
title: Willkommen
keywords: [Bereiche, Hilfe, Suche]
---
# Willkommen

Die Oberfläche hat die Hauptpunkte Übersicht, Host, Sicherheit, Netzwerk, Deployment und Plattform. Netzwerk erscheint nur dort, wo ein Tailscale- oder NetBird-Client gefunden wird, Deployment nur dort, wo es eingeschaltet ist.

- Übersicht zeigt, wie es dem Host geht.
- Host verwaltet die Maschine: Benutzer, Gruppen, Ordner, Vorschläge, Änderungen, Protokoll, Updates, Leitstellen und Dienste.
- Sicherheit zeigt, wie sich Menschen per SSH anmelden dürfen, und lässt nur noch SSH-Schlüssel zu.
- Netzwerk zeigt den Zustand von Tailscale und NetBird auf diesem Host.
- Deployment hält die Stacks: Stacks, Läufe, Container und Vorschläge, dann die Einstellungen der Instanzen des Deploy-Dienstes: Zugangsdaten, Wartungsfenster, Benachrichtigungen, Webhooks und Backups.
- Plattform hält, was für den ganzen Host und dieses Gerät gilt: Allgemein, Zeitplan, Kanäle des Hosts, Speicher und Bereiche.

- {left} und {right} auf der Reiterzeile wechseln zwischen den Hauptpunkten. {command} und der Name eines Hauptpunkts öffnet ihn. Jeder Befehl ist entweder `go`, er öffnet nur etwas wie einen Hauptpunkt, einen Unterreiter oder eine Ansicht, oder `do`, er löst etwas aus oder schaltet es um. Das Präfix ist beim Tippen freiwillig: `go ` oder `do ` vor dem Text begrenzt die Liste auf diese Art, und der bloße Name findet wie bisher. In einem Hauptpunkt öffnet `go` auch einen Unterreiter, etwa `go deployment zugangsdaten`, `go host benutzer` oder `go plattform allgemein`.
- Die Details eines Stacks stehen unter Deployment > Stacks, ihre Seiten als Abschnitte: {enter} öffnet sie in Stacks, {stackdetail} in Container und Läufe.
- {help} oder {help.f9} öffnet die Hilfe des Bildschirms. Zurück schließt sie und führt zum Bildschirm, den du verlassen hast.
- {help.outline} öffnet die Übersicht und {search} die Suche.
- {menu} öffnet in jeder Navigationsform das Menü mit allen Hauptpunkten und ihren Seiten.

Der Kopf zeigt oben rechts die laufende Version von qhost. Gibt es ein neueres stabiles Release, steht „<Version> verfügbar“ daneben, und ein Klick darauf startet das Selbst-Update wie {update}. Die Oberfläche sucht beim Start und danach höchstens einmal am Tag nach einem neueren Release, im Hintergrund und ohne Meldung bei Fehler, ohne Netz oder in einem Entwicklungs-Build. Schalte die Prüfung in Plattform > Allgemein oder mit der Umgebungsvariable `QHOST_NO_UPDATE_CHECK=1` ab, die Vorrang hat.

{keys} oder {keys.f4} öffnet die Aktionsübersicht. Unter Dieser Bildschirm erklärt sie die Tasten des Bildschirms mit je einem Satz, unter Überall die Tasten, die auf jedem Bildschirm wirken. {help.f9} und {keys.f4} wirken auch in einem Textfeld, wo das Fragezeichen und der Buchstabe als Zeichen getippt werden.
