---
title: Angehaltene Stacks
keywords: [neue Stacks, angehalten, Grenze, Entscheidung, zulassen, Grenze anheben]
---
# Angehaltene Stacks

Bringt ein Abruf mehr neue Stacks, als eine Grenze erlaubt, startet keiner davon, bis du entscheidest. Das schützt den Host vor einem defekten Repository oder einem Versehen. Die vorher bekannten Stacks bleiben in der Liste und laufen wie gewohnt weiter, mit ihren Updates und ihrer Überwachung.

Deployment > Stacks nennt sie über seiner Liste, mit einem Eintrag je Quelle, der Zahl und der Grenze. Ein Klick auf den Eintrag oder {held} öffnet diese Ansicht, ebenso die Zeile der Übersicht. Sie listet die Stacks einer Quelle und sagt zu jedem, ob er nach dem Zulassen startet oder warum nicht: Er ist nicht lesbar, er hat nicht committete Änderungen, oder ein anderer Stack trägt schon seinen Namen.

Es gibt drei Wege zu entscheiden:

- Stacks einmalig starten lassen: {toggle} markiert den gewählten Stack und {admit} lässt die markierten zu, {admitall} lässt alle zu. Die Grenzen bleiben, wie sie sind.
- Die Grenze anheben: {edit} öffnet beide Grenzen des Deploy-Dienstes. Lassen die neuen Grenzen Platz für alle, starten sie mit dem nächsten Abruf.
- So lassen: {back} schließt die Ansicht und ändert nichts. Sie warten weiter. Verschwinden sie aus dem Repository, endet der Eintrag von selbst.

Bevor sich etwas ändert, nennt eine Rückfrage, wie viele Stacks danach starten. {yes} führt es aus und {no} bricht ab. Ohne root läuft es über sudo. Warten bei deiner Antwort andere Stacks, wird nichts zugelassen und die neue Liste erscheint, damit du erneut entscheiden kannst.

- {search} filtert die Liste. Das Häkchen bei „alle“ nimmt dann nur die gezeigten Stacks, was bei Hunderten hilft.
- {held} geht zur nächsten Quelle, wo mehrere Stacks anhalten. {reload} liest die Liste neu.

Das Übernehmen von Projekten, das Importieren eines Stacks und das Hinzufügen eines Stack-Ordners dürfen über einer Grenze liegen, weil du sie selbst bestätigst. Die Rückfrage nennt dann die Grenze.

Details: `qhost help sources`, `man qhost-stack-held`, `man qhost-stack-admit`.
