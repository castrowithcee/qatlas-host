---
title: Hostschlüssel ersetzen
keywords: [Hostschlüssel, Fingerabdruck, rekey, known_hosts, Git-Server]
---
# Hostschlüssel ersetzen

Ein Git-Server, der seinen SSH-Hostschlüssel geändert hat, etwa nach einem Umzug, wird von Qatlas Host verweigert, bis der angeheftete Schlüssel ersetzt ist. {rekey} auf einem Ordner mit Remote startet das.

- Der erste Schritt liest den Hostschlüssel des Servers und vergleicht ihn mit dem angehefteten. Es wird nichts gespeichert.
- Ein Blatt zeigt dann den angehefteten und den gezeigten Fingerabdruck. Prüfe den gezeigten beim Betreiber der Git-Plattform, bevor du weitergehst.
- Das Formular verlangt, den gezeigten Fingerabdruck einzutippen. {save} prüft ihn und stellt die letzte Frage, {back} verwirft das Formular.
- Erst die letzte Frage ersetzt den Schlüssel. Die alte known_hosts-Datei bleibt als Sicherung neben der neuen.
- Zum Zurücknehmen ersetzt du den Schlüssel erneut: die Fingerabdrücke tauschen ihre Rollen.

Ein unerwarteter Schlüssel kann bedeuten, dass jemand die Verbindung abfängt. Ohne root läuft jeder Schritt als `sudo qhost`, nach einer Frage, die den Befehl zeigt.

Details: `qhost help repository`
