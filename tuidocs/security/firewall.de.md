---
title: Firewall
keywords: [Firewall, Ports, ufw, firewalld, nftables, iptables, Plesk, Docker, Container, sudo, root]
---
# Firewall

Zeigt, welche Firewall den Host führt und welche Ports von außen erreichbar sind. Die Seite liest nur: Sie ändert keine Regel und startet nichts.

Das erste Feld nennt die Firewall (ufw, firewalld, nftables, iptables, die Firewall von Plesk oder keine gefunden), wer sie führt, ob die Regeln gelesen wurden und ob Docker über iptables oder nftables arbeitet. Wer sie führt, ist eines von dreien: qhost kann sie führen, qhost bewertet sie nur, oder ein anderes Werkzeug wie Plesk führt sie. In den letzten beiden Fällen ändert qhost nie eine Regel. Eine Firewall außerhalb des Hosts, etwa im Panel deines Anbieters, ist von hier aus nicht zu sehen.

Das zweite Feld listet jeden Port, der lauscht oder den Docker veröffentlicht: Port und Protokoll, Adresse, Herkunft und was die Firewall damit tut. Die Herkunft ist ein Programm des Hosts mit dem Konto, unter dem es läuft, oder ein Container mit seiner Engine. Ein Port, den Docker veröffentlicht, kann auch dort erreichbar sein, wo die Regeln der Firewall ihn sperren würden, darum führt die Seite auch diese Ports auf.

Die Seite liest beim Öffnen ohne root: die Firewall, wer sie führt, Docker und die Ports mit ihrer Herkunft. Nur die Regeln der Firewall brauchen root. Ohne sie kann die Seite nicht sagen, ob ein Port durchgelassen wird, zeigt ihn als unbekannt und sagt das. {reload} fragt dann vorher: Die Frage zeigt den genauen Befehl, `sudo qhost host firewall --output json`, und {yes} führt ihn mit sudo aus. sudo fragt auf dem Terminal selbst nach deinem Passwort, die Oberfläche sieht es nie. Der Befehl liest nur. Du kannst auch `sudo qhost host firewall` selbst in einem anderen Terminal ausführen. Läuft die Oberfläche als root, liest sie die Regeln sofort.

- {reload} liest die Firewall und die Ports neu.

Details: `qhost host firewall --help`, `qhost help host-admin`.
