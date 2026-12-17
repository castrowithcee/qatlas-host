---
title: Leitstellen
keywords: [Leitstelle, Leitstellen, SSH, einladen, koppeln, Token, entfernen, Zugang, Fingerabdruck]
---
# Leitstellen

Eine Leitstelle ist ein anderer Rechner, der diesem Host über SSH Fragen stellt. Mit der Rolle lesen schaut sie nur zu. Mit der Rolle anfragen darf sie auch Änderungen vorschlagen, die als Vorschläge der Leitstelle erscheinen und die nur ein Admin auf diesem Host übernehmen kann. Sie kann selbst nichts ändern und keine Shell öffnen. Die Liste zeigt jede Leitstelle mit Kennung, Rolle, Fingerabdruck ihres Schlüssels, ob sie die Backup-Schlüssel dieses Hosts verwahrt, und der Zeit ihrer letzten Anfrage, oder nie, wenn das Protokoll keine enthält. Der Schlüssel selbst wird nie gezeigt.

- {up} und {down} markieren eine Leitstelle, {search} filtert die Liste. {back} hebt den Filter auf.
- {delete} fragt, ob die markierte Leitstelle entfernt werden soll. Die Frage zeigt die genauen Befehle. {yes} führt sie mit sudo aus, {no} verwirft die Änderung.
- {new} lädt eine Leitstelle ein: Es erzeugt ein Token für die andere Maschine. {pair} koppelt diesen Host per Token mit einem anderen. Beides steht auf der Seite Koppeln. {rekeystation} ersetzt den Schlüssel dieses Hosts als Leitstelle auf jedem gekoppelten Host, ohne neu zu koppeln, ebenfalls dort erklärt.
- {reload} liest die Liste neu.

Das Entfernen löscht die Zeile der Leitstelle aus der Schlüsseldatei ihres Kontos, qhost-control für die Rolle lesen oder qhost-control-propose für die Rolle anfragen. Ihr Schlüssel wird nicht mehr angenommen und eine offene Sitzung endet. Der Reiter Änderungen listet die Änderung und nimmt sie zurück.

Details: `qhost help host-tui`, `qhost control --help`.
