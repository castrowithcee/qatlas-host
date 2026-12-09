---
title: Firewall
keywords: [Firewall, Ports, ufw, firewalld, nftables, iptables, Plesk, Docker, Container, sudo, root]
---
# Firewall

Zeigt, welche Firewall den Host führt und welche Ports von außen erreichbar sind. Wo qhost die Firewall führt, kannst du hier auch Ports öffnen und schließen.

Das erste Feld nennt die Firewall (ufw, firewalld, nftables, iptables, die Firewall von Plesk oder keine gefunden), wer sie führt, ob die Regeln gelesen wurden und ob Docker über iptables oder nftables arbeitet. Wer sie führt, ist eines von dreien: qhost kann sie führen, qhost bewertet sie nur, oder ein anderes Werkzeug wie Plesk führt sie. In den letzten beiden Fällen ändert qhost nie eine Regel. Eine Firewall außerhalb des Hosts, etwa im Panel deines Anbieters, ist von hier aus nicht zu sehen.

Das zweite Feld listet jeden Port, der lauscht oder den Docker veröffentlicht: Port und Protokoll, Adresse, Herkunft und was die Firewall damit tut. Die Herkunft ist ein Programm des Hosts mit dem Konto, unter dem es läuft, oder ein Container mit seiner Engine. Ein Port, den Docker veröffentlicht, kann auch dort erreichbar sein, wo die Regeln der Firewall ihn sperren würden, darum führt die Seite auch diese Ports auf.

Die Seite liest beim Öffnen ohne root: die Firewall, wer sie führt, Docker und die Ports mit ihrer Herkunft. Nur die Regeln der Firewall brauchen root. Sind die Regeln gelesen, zeigt die Liste auch einen Port, den ufw für alle öffnet, obwohl noch nichts auf ihm lauscht, als „in der Firewall offen, nichts lauscht“ mit seinem Grund. Ohne sie kann die Seite nicht sagen, ob ein Port durchgelassen wird, zeigt ihn als unbekannt und sagt das. {reload} fragt dann vorher: Die Frage zeigt den genauen Befehl, `sudo qhost host firewall --output json`, und {yes} führt ihn mit sudo aus. sudo fragt auf dem Terminal selbst nach deinem Passwort, die Oberfläche sieht es nie. Der Befehl liest nur. Du kannst auch `sudo qhost host firewall` selbst in einem anderen Terminal ausführen. Läuft die Oberfläche als root, liest sie die Regeln sofort.

- {reload} liest die Firewall und die Ports neu.
- {new} öffnet einen Port: Du gibst Port, Protokoll und einen Grund ein. Der Grund ist Pflicht und wird zum Kommentar der ufw-Regel, so sieht jeder, der die Firewall später liest, warum der Port offen ist. Die Liste zeigt ihn neben dem Port.
- {delete} schließt einen Port, den die Firewall durchlässt. Der Port des SSH-Servers wird nie geschlossen.

- {edit} speichert den Grund für einen Port, den die Seite auflistet, wo qhost die Firewall nicht führt (firewalld, nftables, iptables, Plesk). Eine solche Firewall hat keine Notiz an einer Regel, darum bewahrt qhost den Grund in seiner eigenen Datei `/etc/qhost/port-reasons.json` auf und ändert nichts an der Firewall. Die Liste zeigt ihn neben dem Port, wie bei ufw.

Die Knöpfe zum Öffnen und Schließen erscheinen nur, wo ufw die Firewall ist und qhost sie führt. Sonst liest die Seite nur, außer beim Grund, und sagt das. Jede Änderung fragt vorher, zeigt den genauen Befehl `sudo qhost host apply` und lässt sich unter Host > Änderungen rückgängig machen. Nach jeder Änderung schreibt qhost die Liste offener Ports nach `/etc/qhost-deploy/firewall-ports.json` für die Deploy-Instanzen. Die Seite liest die Firewall danach mit sudo neu.

Details: `qhost host firewall --help`, `qhost help host-admin`.
