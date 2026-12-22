---
title: Berechtigungen
keywords: [Permissions, Berechtigung, Leitstelle, Eigener Server, erlauben, Freigabe, Gruppen, Access, Fingerabdruck]
---
# Berechtigungen

Berechtigungen zeigt, was eine Leitstelle auf diesem Host ohne Freigabe ausführen darf. Öffne die Ansicht mit {enter} auf einer Station unter Host > Leitstellen. Alles, was nicht an ist, bleibt ein Vorschlag, den ein Admin hier freigibt.

- Die Liste zeigt jede Gruppe mit Stand und letztem Tag. Der Satz darunter sagt, was die markierte Gruppe erlaubt.
- services startet Dienste neu, außer denen, von denen der Zugang zu diesem Host oder sein Schutz abhängt, etwa SSH, ein VPN oder die Firewall.
- updates spielt Updates ein und frischt die Paketliste auf. Der Host wird dabei nie neu gestartet, und automatische Updates ein- oder auszuschalten bleibt ein Vorschlag.
- recipes installiert Software aus einer festen Liste von qhost und stellt sie ein, etwa tmux, restic oder die Reverse Proxys Traefik und Caddy. Es nimmt nie ein Geheimnis an, öffnet nie einen Port und überschreibt nie eine Datei, die von Hand geändert wurde. Updates und Rezepte installieren Software, die mit root-Rechten läuft.
- {enter} schaltet eine Gruppe ein. Gefragt werden der Fingerabdruck des Station-Schlüssels und, wenn du willst, ein letzter Tag. {delete} schaltet eine Gruppe aus. Beides fragt nach, bevor sudo den genauen Befehl ausführt.
- Zugang steht in der Liste, lässt sich aber nicht einschalten: Admins, Benutzer, SSH-Schlüssel und -Einstellungen, Firewall, VPN, Secrets und Leitstellen brauchen immer eine Freigabe.
- Eine Station mit der Rolle lesen schaut nur zu, deshalb lässt sich nichts einschalten.

Lies den Fingerabdruck auf der Leitstelle selbst ab, als station_key in der Ausgabe von `qhost control allowed`. Nimm ihn nicht von diesem Host: Wer den Host-Dienst übernimmt, könnte den hier hinterlegten Schlüssel getauscht haben. Der Host vergleicht deine Eingabe mit dem Schlüssel, den er hält, und ändert nichts, wenn sie abweichen. Eine Berechtigung gilt für genau diesen Schlüssel und endet, wenn er getauscht oder die Station entfernt wird.

Ohne Freigabe ausgeführt listet die letzten Aktionen, die diese Station direkt ausgeführt hat, mit Zeit und Ergebnis. Ein Vorschlag, den du selbst freigegeben hast, steht nicht darunter.

Die Einladung bietet Eigener Server für einen Server an, der dir gehört: Er schaltet für die Station, die das Token einlöst, jede Gruppe ein.

Details: `qhost control permission --help`.
