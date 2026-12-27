---
title: Grenzen für neue Stacks
keywords: [Grenze, neue Stacks, max-stacks, max-new, Instanz, angehalten]
---
# Grenzen für neue Stacks

Zwei Grenzen schützen den Host vor einem Repository, das zu viele Stacks bringt. Dieser Reiter zeigt sie für jeden Deploy-Dienst, mit der Voreinstellung und dem höchsten Wert, dazu wie viele Stacks der Dienst kennt und wie viele neue er anhält.

- Stacks insgesamt zählt die Stacks des Dienstes über alle seine Quellen.
- Neue Stacks auf einmal zählt die neuen Stacks eines Abrufs zusammen mit den noch angehaltenen.

Überschreiten neue Stacks eine der Grenzen, startet keiner davon, bis du in Deployment > Stacks entscheidest. Bekannte Stacks laufen immer weiter, auch wenn eine Grenze unter ihrer Zahl liegt.

- {edit} öffnet das Formular mit beiden Grenzen. {save} fragt mit den alten und den neuen Werten nach, {back} verwirft die Änderungen. Sind Stacks angehalten, nennt die Rückfrage, wie viele davon mit den neuen Grenzen starten. {yes} führt es aus und {no} bricht ab.
- {instance} wählt die Instanz, wo mehrere Dienste existieren.
- {reload} liest die Grenzen neu.

Ohne root läuft die Änderung über sudo. Ein Deploy-Dienst einer älteren Version hat keine Grenzen zum Einstellen, und der Reiter sagt das.

Details: `qhost help sources`, `man qhost-stack-limits`.
