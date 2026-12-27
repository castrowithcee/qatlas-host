---
title: Einen Stack exportieren
keywords: [Export, Umzug, anderer Host, Archiv, Passphrase, verschlüsselt, scp]
---
# Einen Stack exportieren

{stackexport} schreibt den Stack in eine neue verschlüsselte Datei, um ihn auf einen anderen Host zu ziehen. Es geht für einen Stack der System-Engine und einer rootless Engine. Das Archiv eines rootless Stacks nennt den Bereich der Benutzer- und Gruppen-IDs seiner Engine und geht nur in eine rootless Engine des anderen Hosts, wo jeder Besitzer die Nummer bekommt, die er dort hat. Eine Datei eines anderen Kontos im Stack-Ordner oder in einem Volume lässt den Export mit ihrem Namen scheitern, bevor etwas stoppt. Die Datei enthält den Stack-Ordner mit seinen Geheimnissen, seine Daten, seine Volumes und einen frischen Dump seiner Datenbanken.

1. Im ersten Formular nennst du die Datei: ein absoluter Pfad einer neuen Datei, die auf .tar.age endet. Du wählst, ob der Stack während des Exports anhält. Anhalten ist die Vorgabe und hält Dateien und Datenbanken zusammenpassend, Weiterlaufen nicht.
2. {save} prüft die Datei und die Umzugsprüfung des Stacks. Lässt sich der Stack nicht exportieren, sagt das Formular warum, und es wird keine Passphrase erzeugt. Die Umzugsprüfung ({movecheck}) zeigt, was zu tun ist.
3. Sonst zeigt Qatlas Host einmal eine Passphrase. Sichere sie getrennt von der Datei, in einem Passwortmanager oder auf Papier: Ohne sie kann niemand das Archiv öffnen, und Qatlas Host behält sie nirgends. Tippe ihre letzte Gruppe ab, um zu bestätigen, dass du sie gesichert hast.
4. Eine Frage zeigt den genauen Befehl. {yes} führt ihn mit sudo aus. {no} oder {enter} bricht ab, und nichts wird exportiert.

Der Export kann dauern. Ein angehaltener Stack bleibt danach gestoppt: Starte ihn mit `sudo qhost stack start <stack>` wieder. Schlägt der Export fehl, startet der Stack wieder, wenn er vorher lief. Die Datei ist neu, gehört dir mit den Rechten 0600 und ersetzt nie eine andere Datei. Bring sie selbst auf den anderen Host, zum Beispiel mit scp. Lösche sie von Hand, wenn du sie nicht mehr brauchst.

Details: `man qhost-stack-export`.
