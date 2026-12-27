---
title: Firewall-Formulare
keywords: [Port öffnen, Port schließen, Grund, Port-Grund, ufw, Firewall]
---
# Firewall-Formulare

Jedes Formular führt nach {save} zu einer Frage mit dem genauen Befehl. {back} verwirft das Formular, {next} und {prev} wechseln zwischen den Feldern.

## Port öffnen

Gib den Port (1 bis 65535) ein, wähle tcp oder udp und nenne einen Grund: eine Zeile, höchstens 120 Zeichen, nicht mit einem Bindestrich beginnend. Der Grund ist Pflicht. ufw speichert ihn als Kommentar der Regel. Das Öffnen lässt jeden im Internet erreichen, was auf dem Port lauscht.

## Port schließen

Wähle einen der Ports, die die Firewall durchlässt, auch einen, auf dem nichts lauscht. Qatlas Host löscht die ufw-Regel, die ihn öffnet. Der Port des SSH-Servers wird nie geschlossen.

## Port-Grund

Nur dort, wo Qatlas Host die Firewall nicht führt. Wähle einen Port, den die Seite auflistet, und nenne einen Grund: eine Zeile, höchstens 120 Zeichen, nicht mit einem Bindestrich beginnend. Der Grund ist Pflicht. Diese Art Firewall hat keine Notiz an einer Regel, darum speichert Qatlas Host den Grund in seiner eigenen Datei `/etc/qhost/port-reasons.json` und ändert nichts an der Firewall. Speicherst du für denselben Port erneut, ersetzt der neue Grund den alten.

Rückgängig unter Host > Änderungen nimmt jede der beiden Änderungen zurück.
