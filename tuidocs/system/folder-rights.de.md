---
title: Rechte eines Ordners
keywords: [Rechte, Besitzer, Gruppe, Modus, ACL, ändern]
---
# Rechte eines Ordners

Die Seite zeigt, was für den markierten Eintrag gelesen wurde: den echten Pfad hinter einem Link, den Typ, was Besitzer, Gruppe und alle anderen dürfen, den Modus, einen Hinweis zu ACLs und zu Sonderbits.

- {edit} öffnet das Formular zum Ändern eines Ordners. Eine Datei lässt sich hier nicht ändern, und nichts in einem .git-Ordner.
- {reload} liest die Rechte neu.
- {back} führt zurück zum Browser.

Im Änderungsformular:

- {left} und {right} wechseln die Auswahl, {next} und {prev} wechseln zwischen Feldern.
- {save} führt zur Frage mit den Befehlen, und {back} verwirft das Formular.

Alles darunter auf ja ändert auch jede Datei und jeden Ordner darin, und die Frage zeigt zuerst deren Zahl.

Details: `qhost help host-tui`, `man qhost-host-folder`.
