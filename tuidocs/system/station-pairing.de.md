---
title: Koppeln
keywords: [Koppeln, Token, einladen, Leitstelle, Ablauf, Einmal-Schlüssel, Host-Schlüssel]
---
# Koppeln

Das Koppeln verbindet zwei Hosts, ohne dass jemand einen Schlüssel tippt. Der Host, der geführt werden soll, erzeugt ein Token. Die Leitstelle fügt es einmal ein. Danach ist das Token wertlos.

Auf dem Host, der geführt werden soll, öffnet {new} die Einladung:

- Kennung: der Name der Leitstelle hier. Leer erzeugt eine.
- Gültig für: etwa 30m oder 1h, höchstens 24h. Vorgabe ist 1h.
- Adresse: womit sich die Leitstelle verbindet. Leer nimmt die erste globale Adresse dieses Hosts.

{save} führt zur Frage mit dem genauen Befehl `sudo qhost control invite`. Nach {yes} erscheint das Token einmal. Kopiere es ganz, bevor du schließt, es erscheint nicht wieder. Die Rolle ist immer lesen: Die Leitstelle darf nur Fragen stellen.

Auf der Leitstelle öffnet {pair} ein verdecktes Feld. Füge dort das Token ein. Die Frage zeigt Adresse, Port, Host-Schlüssel und Endzeit, bevor `sudo qhost control redeem` läuft. Danach zeigt das Ergebnis, was gekoppelt wurde.

Im Hintergrund:

- Das Token enthält Adresse, SSH-Port, Typ und Fingerabdruck des Host-Schlüssels, Kennung, Rolle, Endzeit und einen privaten Einmal-Schlüssel.
- Der Host trägt nur den öffentlichen Teil dieses Schlüssels in die Schlüsseldatei des Kontos qhost-control ein, mit der Endzeit, die SSH durchsetzt, und einem Befehl, der nur einen dauerhaften Schlüssel anmelden kann.
- Die Leitstelle verbindet sich damit und nimmt nur einen Host mit genau dem Fingerabdruck aus dem Token an. Weicht er ab, bricht sie ab, bevor sie etwas sendet.
- Dann sendet sie den öffentlichen Teil ihres eigenen dauerhaften Schlüssels. Der Host ersetzt die Einmal-Zeile durch die Zeile der Leitstelle. Das Token gilt nicht mehr.
- Das Token wird nirgends gespeichert und steht in keinem Protokoll. Ein verlorenes oder abgelaufenes Token ersetzt ein neues. Der Reiter Änderungen nimmt eine Einladung zurück.

Details: `qhost control invite --help`, `qhost control redeem --help`.
