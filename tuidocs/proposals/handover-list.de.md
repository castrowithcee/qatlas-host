---
title: Übergaben unterwegs
keywords: [Übergabe, Umzug, Stack, needs-admin, beenden, Zustand, Fingerabdruck, Prüfsumme, Ablauf, Hinweis]
---
# Übergaben unterwegs

Solange eine Leitstelle den Umzug eines Stacks auf diesen Host oder von ihm weg führt, zeigt die Liste der Vorschläge die Übergabe unter den Vorschlägen, solange sie läuft. Gibt es keine, zeigt sie nichts. Eine geöffnete Zeile zeigt die Seite (ab gibt den Stack ab, an nimmt ihn), den Stack, den Namen des anderen Hosts, die Station, den Zustand, den Fingerabdruck des Schlüssels und die SHA-256-Prüfsumme des Archivs, die auf beiden Hosts gleich sein müssen, wie viel vom Archiv angekommen ist, den Vorschlag, wann sie endet und einen Hinweis.

Der Zustand needs-admin fällt auf: Die Übergabe wartet auf einen Menschen.

- Auf dem Quellhost hat niemand gesagt, ob der Stack auf dem anderen Host läuft. Finde es heraus. Läuft er dort nicht, starte ihn hier mit `sudo qhost stack start <Stack>`. Läuft er dort, entferne ihn hier. Die Übergabe endet dann von selbst.
- Auf dem Zielhost ist ein Import abgebrochen oder niemand hat sein Ende gemeldet. Sieh dir zuerst den Stack und seine Daten hier an. {approve} fragt dann, ob der Stack hier richtig läuft oder nichts von ihm übrig ist, und meldet das, nachdem du den gezeigten Befehl bestätigt hast. Der Befehl wird abgelehnt, wenn der Stack deiner Antwort widerspricht.

Ein Stack, der wegen einer Übergabe still steht, sagt das in seiner Ansicht unter Stopped.

Details: `qhost stack handover list`, `qhost stack handover resolve --help`.
