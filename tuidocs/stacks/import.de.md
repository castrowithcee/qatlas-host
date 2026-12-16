---
title: Einen Stack importieren
keywords: [Import, Umzug, anderer Host, Archiv, Passphrase, Vorschau, Deploy-Dienst]
---
# Einen Stack importieren

{stackimport} richtet einen Stack aus dem verschlüsselten Archiv ein, das der Export eines Stacks auf einem anderen Host geschrieben hat. Es geht auch auf einer leeren Seite. Der Stack bekommt einen neuen Stack-Ordner für sich oder kommt in eine Quelle, die es auf diesem Host schon gibt.

1. Gib im Formular die Datei an: den absoluten Pfad des Archivs, das auf .tar.age endet. Gib seine Passphrase ein, sie wird nicht angezeigt. Wohin der Stack kommt: Gibt es auf diesem Host eine Quelle, bietet das Formular zuerst einen neuen Stack-Ordner für sich an, dann jede Quelle der System-Engine. Für einen eigenen Stack-Ordner nenne den neuen Ordner oder lass ihn leer für /srv/ und den Namen des Stacks. Den Ordner darf es noch nicht geben: Der Import legt ihn an. Ist eine Quelle gewählt, lass den Ordner leer: Der Stack wird in der Quelle zum Ordner mit seinem Namen, in einem Commit, der gepusht wird, wenn die Quelle ein Remote hat.
2. {save} liest und prüft das ganze Archiv. Bei einem großen Archiv kann das dauern, und das Formular sagt es. Eine falsche Passphrase, eine beschädigte Datei oder eine Datei, die du nicht lesen darfst, bleibt im Formular, und nichts wird geändert.
3. Die Vorschau öffnet sich als eigene Seite. Zuerst steht, was gegen den Import spricht. Danach steht, was der Stack auf diesem Host darf, in der Warnfarbe und mit ! oder !! markiert: privilegierte Dienste, der Socket der Container-Engine, Ordner dieses Hosts, die ein Container einbindet, Geräte und Befehle in den Einstellungen. Jeder kann ein Archiv erzeugen, lies darum jede Zeile. Die Vorschau nennt die Quelle, sagt ob der Commit gepusht wird, und führt auf, was zur Quelle zu wissen ist. Darunter folgen die Images, die Daten, die Dumps, Hinweise des Exports, was sich nicht prüfen ließ, und die Routen und Ports des alten Hosts, die der Import nicht einrichtet. {up} und {down} blättern.
4. Spricht etwas gegen den Import, sagt die Seite nur, was zu tun ist, und {no} schließt sie. Sonst stellt {yes} die Frage mit dem genauen Befehl, und {yes} noch einmal führt ihn mit sudo aus.

Fehlt der Deploy-Dienst, sagt die Frage das, und der Import richtet ihn zuerst ein und schaltet den Bereich Deployment ein. Ein Import in eine Quelle braucht den Dienst: Ohne ihn sagt das die Vorschau, und es wird keine Frage gestellt. Eine Quelle, die schon eine Einstellungsdatei für den Stack hat, einen Ordner dieses Namens, ein Stack an der Wurzel ist, bei einem Remote eine .env mit Geheimnissen hat oder deren Ignorier-Regeln den Ordner abdecken, sperrt den Import, und die Seite nennt das und was zu tun ist. Scheitert ein Schritt des Imports, nimmt er alles zurück, was er angelegt hat, in einer Quelle mit einem Commit, der den ersten zurücknimmt. Das Archiv und der alte Host bleiben unverändert.

Einzelheiten: `man qhost-stack-import`.
