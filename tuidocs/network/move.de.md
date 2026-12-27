---
title: Zentrale auf einen anderen Host umziehen
keywords: [Netzwerk, VPN, WireGuard, Zentrale, Umzug, Paket, Passwort, einspielen, DNS-Name, entfernen, privater Schlüssel, Geräte, Teilnehmer]
---
# Zentrale auf einen anderen Host umziehen

Die Zentrale zieht auf einen anderen Host um, ohne dass sich ein einziger Teilnehmer oder ein einziges Gerät ändert: Sie finden sie über den DNS-Namen und behalten ihre Konfiguration. Das Umzugspaket trägt, was die neue Zentrale zur selben Zentrale macht: den privaten Schlüssel, das Netz, den Port, den DNS-Namen und jeden Host und jedes Gerät mit seiner Internet-Einstellung.

**Auf der alten Zentrale** öffnet {vpnmove} (Zentrale umziehen) das Formular. Es fragt nach einer neuen Datei, etwa `/home/du/hub-move.pkg`, und nach einem Passwort mit mindestens 12 Zeichen, zweimal und ohne Anzeige. Jede falsche Eingabe wird an ihrem Feld abgewiesen. Die Frage zeigt die Befehle, und nur `y` führt sie mit sudo aus. Qatlas Host liest den privaten Schlüssel als root und verschlüsselt das Paket mit deinem Passwort (PBKDF2 mit SHA-256, dann AES-256-GCM). Die Datei ist neu, gehört dir und hat den Modus 0600; Qatlas Host schreibt nie über eine Datei. Auf diesem Host ändert sich nichts, und die Zentrale läuft weiter.

Das Paket enthält den privaten Schlüssel der Zentrale: Wer die Datei und das Passwort hat, kann die Zentrale betreiben. Bewahre sie getrennt auf und lösche die Datei nach dem Umzug. Passwort und Paket erscheinen in keinem Text, Protokoll oder Journal. Ein Agent kann den Umzug nicht vorschlagen.

**Auf dem neuen Host**, der keine Zentrale und keine Mitgliedschaft hat, fragt {vpnimport} (Umzugspaket einspielen) nach Datei und Passwort. Das Paket wird zuerst geöffnet, ein falsches Passwort oder eine beschädigte Datei wird also an ihrem Feld abgewiesen, und die Frage nennt, was das Paket enthält. Dahinter richtet Qatlas Host diesen Host wie beim Einrichten als Zentrale ein, mit dem alten Schlüssel und den alten Teilnehmern als Gegenstellen (und installiert `wireguard-tools` vorher in derselben Frage, wo es fehlt). Das Journal und `sudo qhost host undo` nehmen das Einspielen zurück.

**Dann der DNS-Name.** Qatlas Host setzt keinen DNS-Eintrag: Lass den Namen bei deinem DNS-Anbieter auf den neuen Host zeigen. Das Feld **Umzug der Zentrale auf einen anderen Host** zeigt die Schritte. {vpndns} (DNS-Namen prüfen) schlägt den Namen nach und sagt, ob er auf diesen Host zeigt, woandershin (mit den Adressen) oder nirgendwohin. Es läuft einmal nach dem Einspielen und auf dieser Taste und vergleicht mit den Adressen des Hosts, auf dem es läuft; hinter einer Adressübersetzung (NAT) schalte zuerst die öffentliche Adresse ein, wie der Hinweis sagt.

**Zuletzt die alte Zentrale entfernen.** Zeigt der Name auf den neuen Host, führe auf der alten Zentrale {delete} (Zentrale entfernen) aus, das ihren Schlüssel löscht. Früher entfernt, verlieren Hosts und Geräte ihre Zentrale.

Dasselbe auf der Kommandozeile: `sudo qhost vpn hub export|import|dns|remove`; siehe `qhost help vpn-hub`.
