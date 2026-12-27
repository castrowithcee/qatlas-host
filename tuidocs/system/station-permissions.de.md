---
title: Berechtigungen
keywords: [Permissions, Berechtigung, Profile, Profil, Leitstelle, Eigener Server, erlauben, Freigabe, Gruppen, Access, Fingerabdruck, Stacks, rootless]
---
# Berechtigungen

Berechtigungen zeigt, was eine Leitstelle auf diesem Host ohne Freigabe ausführen darf. Öffne die Ansicht mit {enter} auf einer Station unter Host > Leitstellen. Alles, was nicht an ist, bleibt ein Vorschlag, den ein Admin hier freigibt.

- Die Liste zeigt jede Gruppe mit Stand und letztem Tag. Der Satz darunter sagt, was die markierte Gruppe erlaubt.
- services startet Dienste neu, außer denen, von denen der Zugang zu diesem Host oder sein Schutz abhängt, etwa SSH, ein VPN oder die Firewall.
- updates spielt Updates ein und frischt die Paketliste auf. Der Host wird dabei nie neu gestartet, und automatische Updates ein- oder auszuschalten bleibt ein Vorschlag, außer ein Profil richtet sie ein.
- recipes installiert Software aus einer festen Liste von Qatlas Host und stellt sie ein, etwa tmux, restic oder die Reverse Proxys Traefik und Caddy. Es nimmt nie ein Geheimnis an, öffnet nie einen Port und überschreibt nie eine Datei, die von Hand geändert wurde. Updates und Rezepte installieren Software, die mit root-Rechten läuft.
- profiles erlaubt der Station, einer Ebene ein Profil zuzuweisen und den Host ohne Freigabe daran anzugleichen: automatische Updates, die Rezepte der festen Liste, auch wenn recipes aus ist, und den Bereich Deployment, wo sein Dienst eingerichtet ist. Admins, SSH, die Firewall und jedes andere Rezept warten hier immer auf eine Freigabe.
- stacks startet die Stacks der System-Engine und ihre Container neu, prüft und aktualisiert sie innerhalb ihrer Update-Regel, auch spätere. Stacks von rootless Instanzen gehören nicht dazu: Ein Admin mit sudo erlaubt sie auf dieser Instanz.
- Unter den Gruppen stehen die einzelnen Freigaben der Leitstelle an Stacks, von jedem Deploy-Dienst, der antwortet, und {delete} entzieht sie. Jede rootless Instanz hat eine Zeile „alle Stacks von rootless:<Benutzer>“: {enter} erlaubt nach Fingerabdruck und, wenn du willst, letztem Tag alle Aktionen an allen Stacks dieser Instanz, auch späteren. Ein Dienst, der nicht antwortet, wird genannt, seine Freigaben und Ausführungen fehlen. Eine einzelne Aktion an einem Stack gibst du in den Stack-Details frei.
- {enter} schaltet eine Gruppe ein. Gefragt werden der Fingerabdruck des Station-Schlüssels und, wenn du willst, ein letzter Tag. {delete} schaltet eine Gruppe aus. Beides fragt nach, bevor sudo den genauen Befehl ausführt.
- Zugang steht in der Liste, lässt sich aber nicht einschalten: Admins, Benutzer, SSH-Schlüssel und -Einstellungen, Firewall, VPN, Secrets und Leitstellen brauchen immer eine Freigabe.
- Eine Station mit der Rolle lesen schaut nur zu, deshalb lässt sich nichts einschalten.

Lies den Fingerabdruck auf der Leitstelle selbst ab, als station_key in der Ausgabe von `qhost control allowed`. Nimm ihn nicht von diesem Host: Wer den Host-Dienst übernimmt, könnte den hier hinterlegten Schlüssel getauscht haben. Der Host vergleicht deine Eingabe mit dem Schlüssel, den er hält, und ändert nichts, wenn sie abweichen. Eine Berechtigung gilt für genau diesen Schlüssel und endet, wenn er getauscht oder die Station entfernt wird.

Ohne Freigabe ausgeführt listet die letzten Aktionen, die diese Station direkt ausgeführt hat, auf dem Host und an Stacks, mit Zeit und Ergebnis. Ein Vorschlag, den du selbst freigegeben hast, steht nicht darunter.

Die Einladung bietet Eigener Server für einen Server an, der dir gehört: Er schaltet für die Station, die das Token einlöst, jede Gruppe ein.

Details: `qhost control permission --help`.
