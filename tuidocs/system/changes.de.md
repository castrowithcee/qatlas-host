---
title: Änderungen
keywords: [Änderungen, Journal, rückgängig, Verlauf]
---
# Änderungen

Die Liste zeigt die letzten Änderungen des Hosts aus seinem Journal, die neueste zuerst: Zeit, wer sie gemacht hat („Qatlas Host selbst“ bei einer Änderung der automatischen Reaktion, siehe Sicherheit > Auffälligkeiten), die Änderung in einem Satz, das Ergebnis und ob ein Rückgängigmachen möglich ist. Darunter zeigt der markierte Eintrag sein Rückgängigmachen als Satz und die genauen Befehle.

- {up} und {down} markieren einen Eintrag, {search} filtert die Liste.
- {enter} fragt, ob die markierte Änderung rückgängig gemacht wird. Die Frage zeigt die Befehle, {yes} führt sie mit sudo aus und {no} verwirft das Rückgängigmachen.
- {reload} liest das Journal neu, über sudo nach einer Frage.

Nur root kann das Journal lesen, deshalb bittet die Seite zuerst darum, {reload} zu drücken.
Ein Rückgängigmachen steht selbst im Journal und lässt sich nicht rückgängig machen. Bei einem Eintrag ohne Rückgängigmachen erklärt {enter} den Grund.

Details: `qhost help host-tui`, `man qhost-host-undo`.
