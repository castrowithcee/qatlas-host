---
title: Einrichtung aus einem Profil von Qatlas Host
keywords: [mitgeliefertes Profil, Grundlage, Rolle, Web-Host, Testserver, Traefik, Caddy, Ersteinrichtung, sicherer Grundhost]
---
# Einrichtung aus einem Profil von Qatlas Host

Sobald ein Administrator besteht, bietet {fsprofile} auf der Seite Ersteinrichtung die Profile an, die Qatlas Host mitbringt, du brauchst also keine eigene Datei. Wähle eine Grundlage, eine Rolle oder beides.

- **Grundlage, secure-base:** SSH nur mit Schlüssel (der Port bleibt 22), die Firewall an und nichts weiter offen, automatische Sicherheitsupdates und fail2ban.
- **Rolle, Web-Host mit Traefik oder Caddy:** Docker, der Reverse-Proxy und fail2ban, dazu die Ports 22 (SSH), 80 und 443 offen, jeder mit seinem Grund. Eine Rolle ersetzt Firewall und Rezepte der Grundlage ganz, darum nennt sie SSH und fail2ban erneut.
- **Rolle, Testserver:** git, make, Qatlas Argus und fail2ban für einen Host, der die Tests deiner Projekte ausführt. Die Firewall bleibt die der Grundlage. Argus kommt nach `~/.local` des Administrators, der bestätigt. Für einen anderen Benutzer installiere es vorher unter Software.

Qatlas Host zeigt dieselbe Übersicht wie bei einer Einrichtungsdatei: je Eintrag, was es tut, dann jede Änderung in ihrer Reihenfolge mit den genauen Befehlen. Vor deiner Bestätigung läuft nichts, und eine Bestätigung führt alle Änderungen aus, die in dieser Anmeldung gehen. Das Einschalten der Firewall öffnet zuerst den Port von SSH, damit deine Anmeldung möglich bleibt, und die Ports der Rolle folgen, ohne einen doppelt zu öffnen.

- **Neue Anmeldungen:** Die Firewall und ein neuer SSH-Port brauchen je eine neue Anmeldung. Der Lauf stoppt dort, und die Seite sagt, was zu tun ist. Bestätige wie gewohnt und wähle die Profile danach erneut mit {fsprofile}.
- **Kein Administrator darin:** Ein Profil von Qatlas Host enthält keinen Schlüssel und kein Passwort, der Administrator kommt aus dem ersten Schritt.
- **Eine eigene Datei:** `qhost profile list` nennt die Profile und `qhost profile show <Name>` gibt eines als Datei zum Ändern aus, die {fsfile} dann übernimmt.

Nichts wird gespeichert: Die Auswahl wird nur gelesen, gezeigt und ausgeführt.
