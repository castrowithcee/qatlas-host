---
title: Mit einem Host koppeln
keywords: [koppeln, Token, Einladung, Host-Key, Schlüssel ersetzen, verlorener Schlüssel, Rolle]
---
# Mit einem Host koppeln

Ein Admin des Hosts erzeugt dort unter Host > Leitstellen eine Einladung. Sie ist eine Zeile, die mit qhost-pair- beginnt und einmal und nur für kurze Zeit gilt.

{new} öffnet das Formular dafür. Füge die Zeile ein. Sie bleibt verborgen und wird nie gespeichert. Die Felder für qrelay brauchst du nur, wenn dieser Rechner den Host nicht direkt erreicht.

Bevor etwas gesendet wird, zeigt eine Frage die Adresse und den Host-Key aus dem Token. Nur ein Host mit genau diesem Schlüssel wird angenommen. Dann sendet die Leitstelle den öffentlichen Teil ihres eigenen Schlüssels, und der Host lässt sie mit der Rolle der Einladung zu: lesen sieht nur zu, anfragen sendet auch Vorschläge.

Jede Änderung dieser Leitstelle fragt vorher auf dieselbe Weise und zeigt ihr Ergebnis.

## Den Schlüssel ersetzen

{stationrekey} erzeugt einen neuen Schlüssel für diese Leitstelle und stellt jeden gekoppelten Host darauf um, ohne neue Einladung. Ein Host, der nicht erreichbar ist, behält den alten Schlüssel und wird beim nächsten Kontakt nachgezogen.

Ist der Schlüssel vielleicht in fremden Händen, hilft der Tausch nicht, denn wer den alten hat, könnte ihn ebenfalls tauschen. Entferne diese Leitstelle auf jedem Host unter Host > Leitstellen und koppele mit einer neuen Einladung neu.
