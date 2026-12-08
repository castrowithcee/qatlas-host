---
title: Rechte eines Ordners
keywords: [Rechte, Besitzer, Gruppe, Modus, ACL, ändern]
---
# Rechte eines Ordners

Die Seite zeigt, was für den markierten Eintrag gelesen wurde: den echten Pfad hinter einem Link, den Typ, was Besitzer, Gruppe und alle anderen dürfen, den Modus, die ACL-Einträge mit dem, was jeder wirklich erlaubt, und die Vorgabe für neue Dateien sowie einen Hinweis zu Sonderbits. Mit einer ACL ist die Stufe der Gruppe die Obergrenze aller Einträge.

- {edit} öffnet das Formular zum Ändern eines Ordners. Eine Datei lässt sich hier nicht ändern, und nichts in einem .git-Ordner.
- {acl} öffnet das Formular für die Zugriffsliste des Ordners.
- {reload} liest die Rechte neu.
- {back} führt zurück zum Browser.

Im Änderungsformular:

- {left} und {right} wechseln die Auswahl, {next} und {prev} wechseln zwischen Feldern.
- {save} führt zur Frage mit den Befehlen, und {back} verwirft das Formular.

Alles darunter auf ja ändert auch jede Datei und jeden Ordner darin, und die Frage zeigt zuerst deren Zahl.

Details: `qhost help host-tui`, `man qhost-host-folder`.
