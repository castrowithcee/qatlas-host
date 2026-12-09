---
title: Alarm ändern
keywords: [Alarme, ändern, Schwelle, Warnung, kritisch, Dauer, Vorhersage, Horizont, sudo]
---
# Alarm ändern

Das Formular ändert die markierte Zeile von Alarme. Gesendet wird nur ein Feld, das du änderst.

- Warnung ab und Kritisch ab: die Schwellen. Plattenplatz, Inodes und Speicher sind Prozent belegt, über 0 und höchstens 100. Die CPU-Last ist ein Vielfaches der Kernzahl, zum Beispiel 1.5. Die Warnung muss unter der kritischen bleiben.
- Dauer: wie lange ein Wert über einer Schwelle bleiben muss, bis die Stufe gilt, und darunter, bis sie endet, von 0s bis 24h, zum Beispiel `10m` oder `1h30m`.
- Vorhersage und Warnen unter (Tage): schaltet die Plattenvorhersage ein oder aus und setzt den Horizont, 1 bis 90 Tage.
- {save} prüft, ob die Werte Zahlen und Dauern sind, und fragt dann, ob `sudo qhost host resource-alert-settings set` mit den geänderten Werten laufen soll. Der Host-Dienst prüft die Grenzen und nennt einen Wert, den er ablehnt. {back} verwirft das Formular.

Die Frage zeigt den Befehl. {yes} führt ihn aus, und sudo fragt im Terminal nach deinem Passwort. Der Host-Dienst folgt sofort, und eine bestehende Lage beurteilt er ab der nächsten Messung nach den neuen Schwellen.
