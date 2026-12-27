---
title: Bewertungs-Formulare
keywords: [akzeptieren, Grund, beheben, Befund, Bewertung, Port-Grund]
---
# Bewertungs-Formulare

Jedes Formular fragt nach einem Grund und führt nach {save} zu einer Frage mit dem genauen Befehl. {back} verwirft das Formular.

## Einen Befund akzeptieren

Du schreibst, warum der Befund so bleibt, zum Beispiel „nur über das Firmen-VPN erreichbar“. Der Grund ist Pflicht. Qatlas Host speichert ihn mit dem Befund in `/etc/qhost/security.json`, sonst ändert sich nichts am Host. Der Befund zählt dann nicht mehr und bleibt als akzeptiert mit deinem Grund in der Liste. Dieselbe Akzeptanz gilt bei späteren Prüfungen für denselben Befund.

## Mit einem Grund beheben

Die Behebung eines Ports ohne Grund braucht den Grund von dir, weil nur du weißt, warum der Port offen ist. Der Grund wird beim Port gespeichert: als Kommentar der ufw-Regel, oder wo Qatlas Host die Firewall nicht führt, in `/etc/qhost/port-reasons.json`.
