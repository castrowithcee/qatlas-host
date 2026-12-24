---
title: Ein Profil senden
keywords: [Profil, senden, Ebene, Grundlage, Rolle, Abweichung, Hosts, Gruppe, Git-Repository, Datei, angeglichen, Passwort]
---
# Ein Profil senden

Ein Profil sagt, wie ein Host aussehen soll. Diese Leitstelle schlägt es für eine Ebene einem oder mehreren gekoppelten Hosts vor. Jeder Host bekommt einen eigenen Vorschlag, und dort ändert sich nichts, bis ein Admin ihn übernimmt.

1. {ctlprofile} in der Liste oder in der Ansicht eines Hosts zeigt die Hosts. {toggle} hakt einen an, die Zeilen ganz oben haken alle an, die ein Profil annehmen, oder die einer Gruppe. Ein Host mit der Rolle lesen oder einer früheren Version sagt, warum er sich nicht anhaken lässt. {enter} geht weiter.
2. Die Liste zeigt die Profile, die qhost mitbringt, die Dateien des Git-Repositorys für Profile dieses Hosts (Einstellungen > Profile) und eine Datei, deren Pfad du angibst. {enter} fragt nach der Ebene und einem optionalen Grund.
3. Die nächste Seite zeigt den Inhalt des Profils und fragt jeden Host, ob er es annimmt. {enter} sendet es nach einer Rückfrage an diese Hosts.
4. Die letzte Seite zeigt das Ergebnis je Host: den Vorschlag, den er hat, oder warum er keinen hat und was zu tun ist. Ein Host, bei dem es scheitert, hält keinen anderen auf.

Ein Profil, das nicht zum Format passt oder ein Passwort enthält, wird nirgendwohin gesendet. Ob ein Host ein Rezept hat, das im Profil steht, entscheidet der Host.

Ein Host erfährt die Ebene, den Inhalt und deinen Grund, nie Herkunft oder Pfad des Profils und nichts über andere Hosts.

Nichts wird von selbst wiederholt. Ist das Ergebnis unklar, sieh zuerst in den Vorschlägen des Hosts nach. Hake beim nächsten Versuch nur die fehlenden Hosts an. {reload} fragt die Hosts vor dem Absenden noch einmal, {back} geht einen Schritt zurück.

Der Abschnitt Vorschläge in der Ansicht eines Hosts zeigt den Stand: offen, abgelehnt mit Grund, angeglichen, teilweise angeglichen mit der Zahl offener Abweichungen oder freigegeben ohne Ergebnis.
