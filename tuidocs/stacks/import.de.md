---
title: Einen Stack importieren
keywords: [Import, Umzug, anderer Host, Archiv, Passphrase, Vorschau, Deploy-Dienst]
---
# Einen Stack importieren

{stackimport} richtet einen Stack aus dem verschlüsselten Archiv ein, das der Export eines Stacks auf einem anderen Host geschrieben hat. Es geht auch auf einer leeren Seite, und der Stack bekommt einen neuen Stack-Ordner für sich.

1. Gib im Formular die Datei an: den absoluten Pfad des Archivs, das auf .tar.age endet. Gib seine Passphrase ein, sie wird nicht angezeigt. Nenne den neuen Ordner oder lass ihn leer für /srv/ und den Namen des Stacks. Den Ordner darf es noch nicht geben: Der Import legt ihn an.
2. {save} liest und prüft das ganze Archiv. Bei einem großen Archiv kann das dauern, und das Formular sagt es. Eine falsche Passphrase, eine beschädigte Datei oder eine Datei, die du nicht lesen darfst, bleibt im Formular, und nichts wird geändert.
3. Die Vorschau öffnet sich als eigene Seite. Zuerst steht, was gegen den Import spricht. Danach steht, was der Stack auf diesem Host darf, in der Warnfarbe und mit ! oder !! markiert: privilegierte Dienste, der Socket der Container-Engine, Ordner dieses Hosts, die ein Container einbindet, Geräte und Befehle in den Einstellungen. Jeder kann ein Archiv erzeugen, lies darum jede Zeile. Darunter folgen die Images, die Daten, die Dumps, Hinweise des Exports, was sich nicht prüfen ließ, und die Routen und Ports des alten Hosts, die der Import nicht einrichtet. {up} und {down} blättern.
4. Spricht etwas gegen den Import, sagt die Seite nur, was zu tun ist, und {no} schließt sie. Sonst stellt {yes} die Frage mit dem genauen Befehl, und {yes} noch einmal führt ihn mit sudo aus.

Fehlt der Deploy-Dienst, sagt die Frage das, und der Import richtet ihn zuerst ein und schaltet den Bereich Deployment ein. Scheitert ein Schritt des Imports, nimmt er alles zurück, was er angelegt hat. Das Archiv und der alte Host bleiben unverändert.

Einzelheiten: `man qhost-stack-import`.
