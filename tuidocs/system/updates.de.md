---
title: Updates
keywords: [Updates, Sicherheit, Pakete, apt, Neustart, zurückgehalten, automatische Updates, unattended-upgrades, dnf-automatic]
---
# Updates

Die Seite zeigt die Software-Updates, die dieser Host anbietet: jedes Paket mit der installierten und der neuen Version. Sicherheitsupdates stehen zuerst und sind markiert. Ein Paket, das die Paketverwaltung zurückhält, steht zuletzt als zurückgehalten mit Grund, weil es noch nicht eingespielt werden kann.

- {up} und {down} markieren ein Paket, {search} filtert die Liste. {back} löscht den Filter.
- {updatesrefresh} frischt die Paketliste auf: Die Paketverwaltung fragt ihre Quellen, welche Updates es gibt. Es wird nichts installiert.
- {updatesinstall} spielt alle Updates ein, {updatessecurity} nur die Sicherheitsupdates. Zurückgehaltene Pakete werden nie eingespielt.
- {edit} richtet die automatischen Updates ein oder übernimmt die, die das System schon ausführt.
- {rebootlist} listet die Pakete, die einen Neustart verlangen, je eines pro Zeile, Pakete einer Familie wie die Kernel-Images zusammen.
- {reload} liest die Updates neu.

Jede Aktion fragt zuerst. Die Frage nennt die Pakete und die Folgen: Das Einspielen dauert Minuten, die bisherigen Versionen bleiben nicht erhalten, es lässt sich also nicht rückgängig machen, und aktualisierte Programme starten eventuell neu. {yes} übergibt das Terminal an `sudo qhost host apply`, das die Ausgabe der Paketverwaltung zeigt, während sie läuft. Läuft gerade ein anderes Update, wartet es bis zu 10 Minuten darauf. Danach liest die Seite neu. Jeder Lauf steht im Protokoll des Host-Dienstes.

Über der Liste steht, wann die Paketliste aufgefrischt wurde. Sie kennt nur Updates bis zu diesem Zeitpunkt. Ab einem Alter von 7 Tagen, oder solange die Liste nie geladen wurde, bietet eine Karte das Auffrischen an.
Braucht der Host einen Neustart für bereits installierte Software, sagt eine Karte, für wie viele Pakete, und bietet den Neustart an. Derselbe Hinweis steht in der Übersicht. Bis zum Neustart laufen noch die alten Versionen. Qatlas Host startet den Host nur dann von allein neu, wenn die automatischen Updates so eingerichtet sind.
- {hostreboot} startet den Host neu. Es fragt vorher und zeigt den genauen Befehl. Alle Dienste und alle Stacks stoppen, solange der Host neu startet, und starten wieder, wenn er oben ist. Alle angemeldeten Personen werden getrennt. Der Neustart beginnt eine Minute nach der Bestätigung, damit die Änderung vorher protokolliert wird, und lässt sich nicht rückgängig machen. {yes} führt ihn mit sudo aus, {no} verwirft ihn. Die Kanäle des Hosts bekommen die Meldung reboot-required einmal für jeden Anlass, an dem der Host einen Neustart braucht.
Eine Zeile über der Liste sagt, was gefunden wurde: von Qatlas Host eingerichtet (mit den Tagen und der Uhrzeit des Starts), schon ohne Qatlas Host laufend, nicht eingerichtet oder nicht aktiv. Laufen die von Qatlas Host eingerichteten nicht oder lassen sich ihre Einstellung oder der Zeitplan nicht lesen, sagt das eine Karte. Der Dienst des Systems ist unattended-upgrades auf Debian und Ubuntu und dnf-automatic auf RHEL, Rocky Linux und AlmaLinux.
{edit} öffnet ein Formular. Es beginnt mit dem vollen Befund, dem Platz „Updates des Hosts“ des Zeitplans und dem, was das System vorher eingestellt hatte. Dann: alle Updates oder nur Sicherheitsupdates installieren, und den Host von selbst neu starten oder nicht. Der Neustart ist zuerst aus, weil er jeden Dienst und jeden Stack anhält und ein verspäteter Lauf das Fenster des Deployments treffen kann. Eine Rückfrage nennt die Dateien, die Qatlas Host schreibt, sagt, dass Dateien des Systems unverändert bleiben und dass ein fehlendes Paket installiert wird, und läuft erst nach deiner Bestätigung. Die Seite Änderungen macht die Einrichtung rückgängig.
Auf einem System ohne apt oder dnf sagt die Seite, dass Updates dort noch nicht unterstützt werden.

Details: `qhost help host-tui`, `qhost help host-admin`.
