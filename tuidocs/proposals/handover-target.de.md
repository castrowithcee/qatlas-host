---
title: Übergabe eines Stacks, Zielhost
keywords: [Übergabe, Umzug, Stack, Import, Ziel, Host B, Prüfsumme, sha256, Quelle, Ordner, Leitstelle]
---
# Übergabe eines Stacks, Zielhost

Auf dem Host, der den Stack annimmt, gibt ein Administrator den Import als Vorschlag einer Leitstelle frei. Das Archiv ist für einen Schlüssel dieses Hosts verschlüsselt, der ihn nie verlässt, und es ist nicht vertrauenswürdig: Es gelten die Vorschau und alle Prüfungen eines Imports von Hand.

Zuerst wählst du, wohin der Stack kommt. „Ein neuer Stack-Ordner für sich“ nimmt den Ordner, den du angibst, oder /srv und den Namen des Stacks, wenn das Feld leer bleibt. Jede andere Wahl legt den Stack als Ordner in diese Quelle. {save} geht weiter, {back} bricht ab.

Dann öffnet der erste Befehl das Archiv, ändert nichts und gibt die ganze Vorschau aus: Routen, Ports, Pfade und Warnungen. Lies und scrolle sie mit {up} und {down}. Oben steht die SHA-256-Prüfsumme des Archivs. Vergleiche sie mit der, die der Quellhost zeigt: Deployment > Proposals dort oder `qhost stack handover list`. Weichen sie ab, lehne den Vorschlag ab, denn das Archiv kommt nicht von dort. Eine Vorschau mit einer Sperre lässt sich nicht freigeben: Das Blatt sagt, warum. {yes} geht weiter zum letzten Befehl, der den Stack einrichtet und startet. Schlägt ein Schritt fehl oder hat sich die Wirkung geändert, wird alles zurückgenommen und der Stack startet auf der Quelle wieder.

Hat der Stack seinen ersten Lauf geschafft, sagt dieser Host es der Leitstelle, die dann vorschlagen darf, den Stack von der Quelle zu entfernen.

Details: `qhost help stack-move`, `qhost stack handover list`.
