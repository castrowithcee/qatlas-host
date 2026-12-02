---
title: Datenordner anlegen
keywords: [Datenordner, Besitzer, Modus]
---
# Datenordner anlegen

Der Stack wartet, bis seine Datenordner existieren. Dieses Formular listet die fehlenden unterhalb des Stack-Ordners und fragt nach Besitzer und Modus, die sie erhalten.

- {next} und {prev} wechseln zwischen den Feldern.
- Besitzer: UID:GID des Benutzers, als der der Container läuft, zum Beispiel 1000:1000. Es ist vorbelegt, wenn sich die gelisteten Ordner auf einen einigen.
- Modus: oktale Berechtigungsbits, zum Beispiel 0750. Setuid, Setgid und Sticky sind nicht erlaubt.
- {save} prüft beide Werte und öffnet eine Frage. {yes} legt nur die gelisteten Ordner an, danach startet ein Lauf des Stacks. Ohne root zeigt die Frage den Befehl, der über sudo läuft. {no} oder {enter} bricht ab.
- {back} verwirft das Formular und fragt zuerst, wenn sich etwas geändert hat.

Schlägt das Anlegen fehl, bleibt das Formular mit dem Grund offen, sodass du einen Wert korrigieren und erneut speichern kannst.

Details: `qhost help data-directories`, `man qhost-stack-datadir`.
