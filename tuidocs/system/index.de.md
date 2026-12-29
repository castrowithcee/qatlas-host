---
title: Host
keywords: [Host, Benutzer, Gruppen, Ordner, Rechte, Journal, Updates, Profile]
---
# Host

Host verwaltet den Host selbst: seine Benutzer und Gruppen, die Rechte von Ordnern und die Dateien darunter. Es arbeitet auch, solange der Deploy-Dienst nicht eingerichtet ist.

Die Reiter sind Benutzer, Gruppen, Ordner, Vorschläge, Änderungen, Protokoll, Updates, Leitstellen, Dienste und Profile.

- {left} und {right} wechseln auf der Reiterzeile zwischen den Reitern, und {down} geht in die Seite.
- {reload} liest neu, wenn das Lesen scheiterte. Der Grund steht im Bereich.
- {yes} führt die Befehle einer Frage mit sudo aus, {no} verwirft die Änderung.

Eine Änderung wird nie sofort gemacht. Ein Formular oder eine Taste führt zuerst zu einer Frage, die die genauen Befehle zeigt.
Jede Änderung geht in ein Journal, das der Reiter Änderungen auflistet und wo möglich zurücknimmt.
Vorschläge anderer Administratoren warten auf dem Reiter Vorschläge, bis du sie freigibst oder ablehnst.

Details: `qhost help host-tui`, `qhost help host-admin`, `man qhost-host`.
