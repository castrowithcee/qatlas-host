---
title: Ein Profil senden
keywords: [Profil, senden, Ebene, Grundlage, Rolle, Abweichung, Hosts, Gruppe, Git-Repository, Datei, angeglichen, Passwort]
---
# Ein Profil senden

Ein Profil sagt, wie ein Host aussehen soll. Diese Leitstelle sendet es für eine Ebene an einen oder mehrere gekoppelte Hosts. Ein Host, der dieser Leitstelle die Gruppe profiles erlaubt, weist es direkt zu. Jeder andere Host bekommt einen eigenen Vorschlag, und dort ändert sich nichts, bis ein Admin ihn übernimmt.

Direkt heißt: Der Host weist das Profil zu und gleicht Updates, Rezepte und Bereiche ohne Genehmigung an, auch wo er die Gruppe recipes nicht erlaubt. Admins, SSH, die Firewall und jede andere Änderung warten dort als Vorschlag, der nur diese Änderungen enthält, auf eine Genehmigung.

1. {ctlprofile} in der Liste oder in der Ansicht eines Hosts zeigt die Hosts. {toggle} hakt einen an, die Zeilen ganz oben haken alle an, die ein Profil annehmen, oder die einer Gruppe. Ein Host mit der Rolle lesen oder einer früheren Version sagt, warum er sich nicht anhaken lässt. {enter} geht weiter.
2. Die Liste zeigt die Profile, die Qatlas Host mitbringt, die Dateien des Git-Repositorys für Profile dieses Hosts (Einstellungen > Profile) und eine Datei, deren Pfad du angibst. {enter} fragt nach der Ebene und einem optionalen Grund.
3. Die nächste Seite zeigt den Inhalt des Profils und fragt jeden Host, ob er es annimmt und welchen Weg es dort geht. {enter} sendet es nach einer Rückfrage an diese Hosts. Weist ein Host es direkt zu, zeigt die Rückfrage den Befehl, der außer in der eigenen Leitstelle sudo braucht. Ein Host, der das nicht mehr erlaubt, bekommt den Vorschlag, einer, der inzwischen mehr erlaubt, trotzdem den gezeigten Vorschlag.
4. Die letzte Seite zeigt das Ergebnis je Host: den Vorschlag, den er hat, oder die Zahl der direkt angeglichenen, auf Freigabe wartenden und offenen Änderungen, oder warum er keinen hat und was zu tun ist. Ein Host, bei dem es scheitert, hält keinen anderen auf.

Ein Profil, das nicht zum Format passt oder ein Passwort enthält, wird nirgendwohin gesendet. Ob ein Host ein Rezept hat, das im Profil steht, entscheidet der Host.

Ein Host erfährt die Ebene, den Inhalt und deinen Grund, nie Herkunft oder Pfad des Profils und nichts über andere Hosts.

Nichts wird von selbst wiederholt. Ist das Ergebnis unklar, sieh zuerst in den direkten Aktionen und Vorschlägen des Hosts nach. Hake beim nächsten Versuch nur die fehlenden Hosts an. {reload} fragt die Hosts vor dem Absenden noch einmal, {back} geht einen Schritt zurück.

Der Abschnitt Vorschläge in der Ansicht eines Hosts zeigt den Stand: offen, abgelehnt mit Grund, angeglichen, teilweise angeglichen mit der Zahl offener Abweichungen oder freigegeben ohne Ergebnis.
