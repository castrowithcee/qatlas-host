---
title: Einen Vorschlag ablehnen
keywords: [ablehnen, Grund, schließen]
---
# Einen Vorschlag ablehnen

Dieses Formular fragt nach einem optionalen Grund, danach bestätigt eine Frage. Das Ablehnen schließt den Vorschlag als abgelehnt, am Host ändert sich nichts.

- {save} übernimmt den Grund und stellt die letzte Frage. Ein leeres Feld lehnt ohne Grund ab.
- {back} bricht ab und lässt den Vorschlag offen.
- In der letzten Frage lehnt {yes} ab und {no} bricht ab. Ohne Root wird zuvor das sudo-Passwort gefragt.

Der Einreicher kann den Grund lesen, halte ihn also kurz und frei von Geheimnissen.
Er darf höchstens 300 Zeichen und keine Steuerzeichen haben, sonst nennt das Formular das Problem.

Details: `qhost help proposals`, `man qhost-proposal-reject`.
