---
title: Weg zum Host
keywords: [qrelay, Weg, Route, direkt, Adresse, hinter NAT, private Adresse, nur über qrelay, Host-Schlüssel]
---
# Weg zum Host

Ein gekoppelter Host wird direkt unter seiner Adresse und seinem SSH-Port erreicht, über qrelay oder auf beiden Wegen. qrelay verbindet Rechner, die sich nicht erreichen, etwa einen Host hinter einem Heimrouter oder mit für das Internet geschlossenem SSH. Sein Client muss auf diesem und auf dem anderen Host laufen, und der Besitzer des anderen Hosts gibt dessen SSH-Server in qrelay frei.

{ctlroute} beim markierten Host oder in der Ansicht eines Hosts fragt vor der Änderung und zeigt den genauen Befehl, `sudo qhost control route set` oder `sudo qhost control route clear`. Es wird nichts an den Host gesendet. Der Weg über qrelay ist eine Person, ein Rechner und ein Dienst, wie `qrelay right list` sie zeigt, meist ssh.

- Bei beiden Wegen wird zuerst der direkte 5 Sekunden lang versucht. Nur wenn keine Verbindung oder keine SSH-Anmeldung zustande kommt, nimmt dieser Host qrelay. Ein gescheiterter direkter Weg wird 10 Minuten ausgelassen.
- Ein falscher Host-Schlüssel beendet die Verbindung auf jedem Weg und führt nie zum anderen. Eine Änderung, die schon gesendet wurde, wird nie über den anderen Weg wiederholt, ihr Ausgang bleibt unklar.
- Nur über qrelay ist nötig, wenn die Adresse im Token von hier aus zu einem anderen Rechner führt, etwa eine private Adresse, die im eigenen Netz ein anderer Rechner hat. Sonst antwortet zuerst dieser Rechner mit einem falschen Host-Schlüssel, und die Verbindung endet dort. Mit dieser Wahl wird keine direkte Adresse behalten.
- qrelay entfernen lässt den direkten Weg. Bei einem Host ohne direkte Adresse wird es abgelehnt.

Die Liste zeigt den zuletzt genutzten Weg in der Spalte Weg, die Ansicht eines Hosts im Feld Kopplung. Verbindet qrelay nicht, nennt die Ursache den nächsten Schritt. Ist eine Adresse gesetzt, sind beide Wege gescheitert. Läuft der Host-Dienst als Benutzer `qhost`, braucht dieser die Gruppe qrelay-users und ein Recht aus `sudo qrelay right assign`, und der Dienst muss einmal neu gestartet werden.

Einzelheiten: `qhost control route --help`, `qhost control redeem --help`.
