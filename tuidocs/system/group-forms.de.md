---
title: Gruppenformulare
keywords: [neue Gruppe, Mitglieder, Gruppe umbenennen]
---
# Gruppenformulare

Jedes Formular führt nach {save} zu einer Frage mit den Befehlen. {back} verwirft das Formular, {next} und {prev} wechseln zwischen den Feldern.

## Neue Gruppe

Gib einen Namen aus Kleinbuchstaben, Ziffern, _ und - ein, höchstens 32. Der Name muss frei sein. Das System gibt der Gruppe eine reguläre Gruppennummer.

## Mitglieder

Hinzufügen listet die Benutzer außerhalb der Gruppe, Entfernen die Mitglieder. {toggle} hakt einen Benutzer an, mehrere zugleich sind möglich. Eine Frage deckt alle Änderungen ab. Ein Benutzer, dessen Primärgruppe es ist, steht in keiner Liste.

## Umbenennen

Gib den neuen Namen ein. Die Frage ist rot, weil Konfigurationen wie sudoers den alten Namen behalten.

Details: `qhost help host-tui`, `man qhost-host-group`.
