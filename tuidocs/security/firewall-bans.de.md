---
title: Gesperrte Adressen
keywords: [Sperren, gesperrte Adressen, aufheben, fail2ban, crowdsec, Jail, Szenario, Adressbereich, sudo, Firewall]
---
# Gesperrte Adressen

Der zweite Abschnitt von Firewall listet die Adressen, die fail2ban und, wo es installiert ist, CrowdSec auf diesem Host gerade sperren. Eine gesperrte Adresse kommt nicht durch die Firewall.

Jede Zeile zeigt das Werkzeug, das Jail (fail2ban) oder das Szenario (CrowdSec), das die Adresse gesperrt hat, die Adresse, wann die Sperre begann und wann sie endet. CrowdSec sagt nicht, wann eine Sperre begann, darum zeigt diese Spalte einen Strich. Eine Sperre ohne Ende sagt das. Aufgeführt sind nur die Sperren dieses Hosts, nicht die gemeinsame Sperrliste, die CrowdSec von seinem zentralen Dienst bekommt.

Die Liste kommt ohne root vom Host-Dienst. Ein Administrator in der Gruppe `qhost` darf sie lesen. {reload} liest sie neu. Über der Liste sagt der Abschnitt, was bei einem Werkzeug nicht stimmt: Es ist nicht installiert, es läuft nicht, Qatlas Host hat keinen Leseschlüssel, den CrowdSec annimmt, oder der Tresor mit dem Schlüssel ist geschlossen. Er sagt auch, wenn fail2ban und CrowdSec beide laufen, denn beide können dieselbe Adresse sperren, und wer die Sperre in einem aufhebt, lässt die des anderen bestehen.

- {unban} hebt die Sperre der markierten Adresse auf, nach einer Rückfrage. Die Rückfrage zeigt den genauen Befehl, und {yes} führt ihn mit sudo aus. sudo fragt auf dem Terminal selbst nach deinem Passwort, die Oberfläche sieht es nie. Bei fail2ban endet die Sperre nur in diesem Jail. Bei CrowdSec endet jede Sperre genau dieser Adresse, auch eine aus der gemeinsamen Sperrliste. Die Änderung steht im Journal unter Host > Änderungen und lässt sich dort zurücknehmen, was die Adresse wieder sperrt. Eine Adresse, die weiter bei der Anmeldung scheitert, kann erneut gesperrt werden.
- Für einen Adressbereich von CrowdSec gibt es keine Taste zum Aufheben. Qatlas Host hebt nur einzelne Adressen auf, weil das Aufheben eines Bereichs auch andere Sperren darin aufhöbe. Der Abschnitt nennt den Grund und den Befehl für einen Bereich: `sudo cscli decisions delete --range`.

Die Bewertung zeigt die Zahl der gesperrten Adressen, und {showbans} führt von dort zu dieser Liste. Dieselbe Liste gibt `qhost software bans`, und `sudo qhost software unban` hebt eine Sperre auf.

Details: `qhost software bans --help`, `qhost software unban --help`.
