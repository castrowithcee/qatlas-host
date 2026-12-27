---
title: Firewall
keywords: [Firewall, Übernahme, Ports, ufw, firewalld, nftables, iptables, Plesk, Docker, Container, sudo, root]
---
# Firewall

Zeigt, welche Firewall den Host führt und welche Ports von außen erreichbar sind. Wo Qatlas Host die Firewall führt, kannst du hier auch Ports öffnen und schließen. Das ist der erste Abschnitt, Regeln und Ports. Der zweite Abschnitt, Gesperrte Adressen, hat eine eigene Seite.

Das erste Feld nennt die Firewall (ufw, firewalld, nftables, iptables, die Firewall von Plesk oder keine gefunden), wer sie führt, ob die Regeln gelesen wurden und ob Docker über iptables oder nftables arbeitet. Wer sie führt, ist eines von dreien: Qatlas Host kann sie führen, Qatlas Host bewertet sie nur, oder ein anderes Werkzeug wie Plesk führt sie. In den letzten beiden Fällen ändert Qatlas Host nie eine Regel. Eine Firewall außerhalb des Hosts, etwa im Panel deines Anbieters, ist von hier aus nicht zu sehen.

Das zweite Feld listet jeden Port, der lauscht oder den Docker veröffentlicht: Port und Protokoll, Adresse, Herkunft und was die Firewall damit tut. Die Herkunft ist ein Programm des Hosts mit dem Konto, unter dem es läuft, oder ein Container mit seiner Engine. Ein Port, den Docker veröffentlicht, kann auch dort erreichbar sein, wo die Regeln der Firewall ihn sperren würden, darum führt die Seite auch diese Ports auf.

Die Seite liest beim Öffnen ohne root: die Firewall, wer sie führt, Docker und die Ports mit ihrer Herkunft. Nur die Regeln der Firewall brauchen root. Sind die Regeln gelesen, zeigt die Liste auch einen Port, den ufw für alle öffnet, obwohl noch nichts auf ihm lauscht, als „in der Firewall offen, nichts lauscht“ mit seinem Grund. Ohne sie kann die Seite nicht sagen, ob ein Port durchgelassen wird, zeigt ihn als unbekannt und sagt das. {reload} fragt dann vorher: Die Frage zeigt den genauen Befehl, `sudo qhost host firewall --output json`, und {yes} führt ihn mit sudo aus. sudo fragt auf dem Terminal selbst nach deinem Passwort, die Oberfläche sieht es nie. Der Befehl liest nur. Du kannst auch `sudo qhost host firewall` selbst in einem anderen Terminal ausführen. Läuft die Oberfläche als root, liest sie die Regeln sofort.

- {reload} liest die Firewall und die Ports neu.
- {new} öffnet einen Port: Du gibst Port, Protokoll und einen Grund ein. Der Grund ist Pflicht und wird zum Kommentar der ufw-Regel, so sieht jeder, der die Firewall später liest, warum der Port offen ist. Die Liste zeigt ihn neben dem Port.
- {delete} schließt einen Port, den die Firewall durchlässt. Der Port des SSH-Servers wird nie geschlossen.
- {edit} schaltet die Firewall für Container ein, solange sie aus ist (siehe unten).

- {edit} speichert den Grund für einen Port, den die Seite auflistet, wo Qatlas Host die Firewall nicht führt (firewalld, nftables, iptables, Plesk). Eine solche Firewall hat keine Notiz an einer Regel, darum bewahrt Qatlas Host den Grund in seiner eigenen Datei `/etc/qhost/port-reasons.json` auf und ändert nichts an der Firewall. Die Liste zeigt ihn neben dem Port, wie bei ufw.

Die Knöpfe zum Öffnen und Schließen erscheinen nur, wo ufw die Firewall ist und Qatlas Host sie führt. Sonst liest die Seite nur, außer beim Grund, und sagt das. Jede Änderung fragt vorher, zeigt den genauen Befehl `sudo qhost host apply` und lässt sich unter Host > Änderungen rückgängig machen. Nach jeder Änderung schreibt Qatlas Host die Liste offener Ports nach `/etc/qhost-deploy/firewall-ports.json` für die Deploy-Instanzen. Die Seite liest die Firewall danach mit sudo neu.

## Firewall für Container

Docker veröffentlicht die Ports seiner Container an den Regeln von ufw und von firewalld vorbei, darum ist ein Port, den ein Container veröffentlicht, aus dem Internet erreichbar, auch wenn die Firewall ihn nicht erlaubt. Die Zeile „Firewall für Container“ sagt, ob sich das geändert hat: an, aus oder nicht bekannt (die Dateien von ufw darf nur root lesen). Unter firewalld kann die Zeile auch „eingerichtet, aber seit dem Start nicht geladen“ sagen: Die Tabelle unten sollte da sein, ist es aber nicht, etwa weil SELinux die Unit gestoppt hat, die sie lädt. Eine Karte sagt es dann, und Docker lässt die Ports wieder an firewalld vorbei durch, bis die Unit läuft. Host > Dienste zeigt ihr Log, Qatlas Host kann sie noch nicht starten. Gibt es eine Unit dieses Namens, die nicht von Qatlas Host stammt, lässt Qatlas Host sie unverändert und bietet die Taste nicht an.

{edit} schaltet sie ein. Qatlas Host öffnet dann jeden Port, den Container in diesem Moment veröffentlichen, in ufw mit dem Grund „published by Docker“, damit alles, was läuft, erreichbar bleibt. Es schreibt Regeln für die Kette `DOCKER-USER` nach `/etc/ufw/after.rules` und `/etc/ufw/after6.rules` (auch für IPv6) und lädt ufw neu. Die Regeln lassen bestehende Verbindungen weiterlaufen und lassen eine neue Verbindung nur zu einem Port eines Containers durch, den ufw erlaubt. Ein Port, den ein Container später veröffentlicht, bleibt danach zu, bis du ihn mit {new} öffnest, wie jeden anderen Port. Nach jedem Öffnen oder Schließen eines Ports schreibt Qatlas Host die Regeln neu und lädt ufw neu. Die Frage zeigt die genauen Befehle, und die Änderung lässt sich unter Host > Änderungen rückgängig machen: Rückgängig entfernt die Regeln und schließt die Ports, die sie geöffnet hat. Auch die Deinstallation von Qatlas Host entfernt die Regeln.

Unter firewalld arbeitet {edit} im Hintergrund anders, weil firewalld die Verbindungen von Docker annimmt, bevor seine Zonen gelten. Qatlas Host öffnet zuerst in firewalld jeden Port, den Container in diesem Moment veröffentlichen und den firewalld noch nicht öffnet, mit dem Grund „published by Docker“. Dann schreibt es eine eigene nftables-Tabelle `inet qhost` nach `/etc/qhost/firewall-containers.nft` und eine Unit `qhost-firewall-containers.service` nach `/etc/systemd/system`, die die Tabelle bei jedem Start lädt, nach firewalld und vor Docker, und startet sie. Die Tabelle lässt eine neue Verbindung nur zu einem Port eines Containers durch, den firewalld öffnet. Ein Neuladen von firewalld berührt die Tabelle nicht, und Qatlas Host lädt firewalld nie neu. Die Unit ist kein Dienst von Qatlas Host: Das System führt sie aus, und sie läuft auch ohne Qatlas Host weiter. Nach jedem Öffnen oder Schließen eines Ports schreibt Qatlas Host die Datei neu und lädt sie. Rückgängig und die Deinstallation von Qatlas Host entfernen Tabelle, Unit und Datei, die für Docker geöffneten Ports bleiben nach der Deinstallation offen.

Grenzen: Es gilt für die Docker-Engine, die als Dienst des Systems läuft und ihre Regeln mit iptables schreibt. Wo Docker nftables nutzt oder keine Firewall-Regeln schreiben soll, bewertet Qatlas Host die Ports nur und sagt das, und die Taste erscheint nicht. Rootless Docker braucht nichts, seine Ports laufen schon über ufw. Qatlas Host schaltet sie nicht ein, wo `DOCKER-USER` Regeln eines anderen Werkzeugs enthält.

## Eine Firewall übernehmen

Wo nftables, iptables oder Plesk die Firewall führt, bewertet Qatlas Host sie nur. Als root zeigt die Seite zusätzlich ein Feld „Firewall nach ufw übernehmen“: jede Regel dieser Firewall, die eingehende Verbindungen prüft, mit der ufw-Regel, die daraus wird, oder dem Hinweis, warum keine nötig ist. Qatlas Host liest die Regeln von nftables, iptables und ip6tables und speichert sie im Journal, bevor sich etwas ändert.

Eine Regel, die Qatlas Host nicht genau abbilden kann, etwa ein Sprung in eine andere Kette, eine Regel nur für bestimmte Absender oder Netzwerkschnittstellen oder eine Begrenzung der Rate, ist mit „nicht übernehmbar“ und ihrem Grund markiert, und eine Karte sagt, dass Qatlas Host die Firewall nicht übernimmt, weil es raten müsste. Dann wird nichts geändert, und {new} erscheint nicht. Die Ports, die ufw durchlässt, sind genau die der anderen Firewall, je für alle über IPv4 und IPv6, mit dem Kommentar „taken over from ...“. Qatlas Host lehnt auch ab, wenn ufw den Port des SSH-Servers nicht durchlässt, weil dann jede Anmeldung von außen abgeschnitten wäre.

Lassen sich alle Regeln abbilden, bietet eine Karte es an, und {new} übernimmt die Firewall in zwei Schritten, jeder mit eigener Frage, die den genauen Befehl `sudo qhost host apply` und eine Frist von zehn Minuten zeigt:

- Schritt 1 schaltet ufw mit den gezeigten Regeln ein. Die andere Firewall bleibt an, darum muss eine Verbindung vorerst beide passieren.
- Schritt 2 folgt sofort und wird für sich gefragt. Öffne vor deiner Antwort ein weiteres Terminal und prüfe, dass du dich noch anmelden kannst. Ja schaltet die andere Firewall ab: Qatlas Host löscht ihre Regeln für eingehende Verbindungen und verhindert, dass ihre Dienste sie beim nächsten Start laden. Nein lässt beide Firewalls an, und du kannst später `sudo qhost host apply firewall.takeover-other-off <nftables|iptables|plesk>` ausführen.

Jeden Schritt nimmt der Root-Helfer zurück, wenn nicht eine Anmeldung, die nach dem Schritt beginnt, ihn vor Ablauf der Frist bestätigt, mit `sudo qhost host confirm <id>` oder in der Übersicht. Auch Rückgängig unter Host > Änderungen nimmt einen Schritt zurück: Bei Schritt 2 kommt die andere Firewall zurück, bei Schritt 1 wird ufw ausgeschaltet und seine Dateien kommen zurück, wie sie waren. firewalld übernimmt Qatlas Host nie, und die Firewall von Plesk nur mit dem Hinweis, dass Plesk sie danach nicht mehr führt: Nach der Übernahme darf die Firewall von Plesk nicht mehr benutzt werden.

Denselben Plan, ohne etwas zu ändern, zeigt `sudo qhost host firewall`.

Details: `qhost host firewall --help`, `qhost help host-admin`.
