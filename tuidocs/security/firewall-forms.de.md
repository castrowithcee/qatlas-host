---
title: Firewall-Formulare
keywords: [Port öffnen, Port schließen, Grund, ufw, Firewall]
---
# Firewall-Formulare

Jedes Formular führt nach {save} zu einer Frage mit dem genauen Befehl. {back} verwirft das Formular, {next} und {prev} wechseln zwischen den Feldern.

## Port öffnen

Gib den Port (1 bis 65535) ein, wähle tcp oder udp und nenne einen Grund: eine Zeile, höchstens 120 Zeichen, nicht mit einem Bindestrich beginnend. Der Grund ist Pflicht. ufw speichert ihn als Kommentar der Regel. Das Öffnen lässt jeden im Internet erreichen, was auf dem Port lauscht.

## Port schließen

Wähle einen der Ports, die die Firewall durchlässt, auch einen, auf dem nichts lauscht. qhost löscht die ufw-Regel, die ihn öffnet. Der Port des SSH-Servers wird nie geschlossen.

Rückgängig unter Host > Änderungen nimmt jede der beiden Änderungen zurück.
