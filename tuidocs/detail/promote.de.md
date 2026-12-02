---
title: Versionen übernehmen
keywords: [Übernahme, übernehmen, Versionen, Quell-Stack, Images]
---
# Versionen übernehmen

{promote} setzt die Image-Versionen dieses Stacks auf die, die ein anderer Stack betreibt. Es öffnet eine Liste der anderen Stacks des Hosts, mit der Übernahme-Quelle der Update-Regeln zuerst markiert, wenn eine gesetzt ist. Die Wahl eines Stacks liest ihn und fragt den Dienst nach einer Vorschau.

- {yes} führt die Übernahme aus. Ein fehlschlagender Lauf wird zurückgerollt.
- {no} oder {enter} bricht ab und ändert nichts.
- In der Liste wählt {enter}, {back} verlässt sie ohne Änderung.

Hat dieser Stack die Versionen für die gemeinsamen Images schon, sagt eine Meldung, dass nichts zu übernehmen ist. Sonst zeigt eine Frage den Quell-Stack mit seinem Commit, ob die Quelle noch unter Beobachtung steht, ob die Fingerabdrücke der Images verglichen werden und jede Variable mit ihrer alten und neuen Version.
Der Dienst lehnt ab, wenn die Quelle seit der Vorschau einen anderen Commit ausgerollt hat.

Details: `qhost help promote`, `man qhost-stack-promote`.
