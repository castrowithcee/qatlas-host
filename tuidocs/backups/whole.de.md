---
title: "Host wiederherstellen"
keywords: [Host wiederherstellen, ganzer Host, verlorener Server, neuer Server, Schritte, Fortschritt, fortsetzen, Ernstfall]
---
# Host wiederherstellen

Die dritte Seite von Backups holt in 18 Schritten alles, was passt, aus dem Backup eines alten Servers auf diesen zurück. Sie listet die Schritte mit Zustand und Ergebnis, und die Markierung steht auf dem Schritt, mit dem es weitergeht. {enter} öffnet ihn. Jeder Schritt hat seine eigene Hilfeseite.

- **Nichts ist gesperrt.** Lass einen Schritt mit {skip} aus und öffne ihn später jederzeit. Ein gescheiterter Schritt hält keinen anderen auf: {guidenext} geht weiter.
- **Bevor ein Schritt läuft**, listet seine Seite jeden Eintrag mit dem, was du wissen musst. {toggle} hakt einen an. Was schon hier ist und was nie übernommen wird, steht darunter, der Grund des markierten Eintrags am Ende der Seite. {enter} fragt mit dem genauen Befehl, dann führt sudo ihn aus.
- **Danach** zeigt die Seite, was aus jedem Eintrag wurde. Angehakte Einträge, die nicht zurückkamen, stehen oben. {guideagain} liest die Einträge neu und macht den Schritt noch einmal. Nichts geschieht doppelt.
- **Du kannst jederzeit aufhören**, auch indem du das Terminal schließt. Der Fortschritt liegt auf dem Server, nur für root lesbar, ohne Schlüssel und ohne Passphrase. Nach einem Abbruch, einem Neustart oder einer neuen Anmeldung steht die Seite am selben Schritt. Ein unterbrochener Schritt ist wieder offen und zeigt, was noch fehlt.
- Eine nicht abgeschlossene Änderung eines Schritts lässt sich nicht bestätigen. Die Seite zeigt, wann der Host sie zurücknimmt, und dass es unter Host > Änderungen früher geht.
- Solange ein Schritt offen ist, bietet die Übersicht an, weiterzumachen: Die Oberfläche startet dort mit markierter Zeile, und {enter} führt zum Schritt.
- {delete} verwirft den Fortschritt, etwa um aus einem anderen Stand wiederherzustellen. Was wiederhergestellt ist, bleibt.

Zum Lesen des Stands braucht es root, deshalb wartet die Seite auf {enter}, und sudo fragt vielleicht nach deinem Passwort.

Auf der Kommandozeile: `sudo qhost backup restore-host`. `qhost backup restore-host --help` listet den ganzen Weg.
