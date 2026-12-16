---
title: Gruppen
keywords: [Gruppe, Gruppen, Abschnitt, Gruppe umbenennen, Filter, ordnen, Leitstelle]
---
# Gruppen

Eine Gruppe fasst in der Liste der Leitstelle Hosts eines Kreises zusammen, etwa deine eigenen, die eines Kunden oder deiner Familie. Eine Gruppe ordnet nur die Liste dieser Leitstelle. Sie geht nie an einen Host, sie gibt niemandem ein Recht, und kein Host erfährt, in welcher Gruppe er steht.

- {ctlgroup} setzt den markierten Host oder den Host der offenen Ansicht in eine Gruppe, aus jeder Gruppe heraus oder in eine neue Gruppe. Wähle "eine neue Gruppe" und tippe ihren Namen in das Feld darunter. Eine Gruppe besteht, solange ihr ein Host zugeordnet ist.
- {ctlgrouprename} benennt die Gruppe des markierten Hosts oder die markierte Gruppenzeile um. Der neue Name gilt für jeden Host der Gruppe. Ein Name, den schon eine andere Gruppe trägt, wird abgelehnt.

Ein Name hat 1 bis 40 Zeichen, keines davon nicht druckbar. Beide Tasten fragen vorher und zeigen den genauen Befehl `sudo qhost control group`, weil dieser Host die Gruppen bei den Kopplungen speichert und nur ein Admin sie ändern darf.

Solange kein Host eine Gruppe hat, bleibt die Liste flach. Sonst stehen die Hosts unter ihrer Gruppe und Hosts ohne Gruppe unter "Ohne Gruppe". {enter} faltet eine Gruppenzeile. Auf einer Gruppenzeile wirkt nur {ctlgrouprename}, weil dort kein Host markiert ist. {search} findet auch einen Gruppennamen, wer ihn tippt, sieht nur seine Hosts.

Einzelheiten: `qhost control group --help`, `qhost control hosts --help`.
