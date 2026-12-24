---
title: Stacks umziehen
keywords: [Umzug, Stacks, Ziel, Quelle, Freigabe, Fortschritt, abbrechen]
---
# Stacks umziehen

Mehrere Stacks eines gekoppelten Hosts ziehen auf einen anderen um, einer nach dem anderen, jeder mit seiner eigenen Übergabe. Beide Hosts brauchen für diese Leitstelle die Rolle anfragen und eine aktuelle Version von qhost. Die Leitstelle behält weder Schlüssel noch Archiv.

1. In der Ansicht des Quell-Hosts zeigt {ctlmove} seine Stacks. {toggle} hakt die Stacks an, die umziehen, {enter} geht zum Ziel weiter.
2. Die Zielliste zeigt jeden anderen gekoppelten Host und warum einer nicht teilnehmen kann. {enter} vergleicht die Stacks mit dem Ziel.
3. Der Vergleich nennt, was jeden Stack sperrt, dann mögliche Konflikte, Hinweise und was passt. Er hält nichts auf. {enter} startet den Umzug nach einer Rückfrage.
4. Der Fortschritt zeigt jeden Stack mit seinem Schritt. Fehlt eine Freigabe, nennt er den Host und den Fingerabdruck oder die Prüfsumme zum Vergleich. Ein Admin gibt dort unter Deployment, Vorschläge frei.

Ein Stack, der scheitert, bleibt auf der Quelle, und der nächste beginnt. Danach nennt der Fortschritt, was außerhalb von qhost zu tun ist, etwa DNS-Einträge. {ctlmovecancel} bricht nach einer Rückfrage ab, die sagt, was mit jedem Stack geschieht.

{ctlmoves} listet laufende und beendete Umzüge, auch nach einem Neustart. {reload} liest die Seite neu, {back} geht einen Schritt zurück.

Ein Umzug läuft nur weiter, solange dieses Programm offen ist. Beim nächsten Öffnen geht er von selbst weiter.
