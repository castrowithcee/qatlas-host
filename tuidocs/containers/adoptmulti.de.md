---
title: Mehrere Projekte übernehmen
keywords: [übernehmen, mehrere, Tabelle, markieren, Umzug, fremde Projekte, Quelle, Ausfallzeit, Rücknahme]
---
# Mehrere Projekte übernehmen

{adoptmulti} in der Container-Liste fragt nach einer Quelle und zeigt dann jedes fremde Projekt in einer Tabelle mit Ordner, Engine, laufenden Containern und Zustand. Der Zustand ist einer von:

- beweglich: der Umzug in diese Quelle kann laufen.
- beweglich, Ausfallzeit: das Projekt läuft und ist während des Umzugs aus.
- nicht möglich, mit Grund und dem, was zu ändern ist: eine Sperre der Vorschau, eine andere Engine oder ein anderes Dateisystem als die Quelle, ein Ordnername, den ein anderes Projekt teilen würde, oder ein Projekt, dessen Engine keinen Deploy-Dienst hat.

Ein Projekt, das nicht verschoben werden kann, bleibt in der Tabelle und lässt sich nicht markieren.

- {toggle} markiert oder entmarkiert das gewählte Projekt, {adoptall} markiert jedes Projekt, das verschoben werden kann.
- {enter} öffnet die Vorschau des gewählten Projekts, wie die einzelne Übernahme sie zeigt, und verschiebt nur dieses nach {yes}.
- {adoptrun} fragt einmal nach allen markierten Projekten: jedes mit Ziel, Ausfallzeit und ausgelassenen Dateien, und mit dem Befehl, wenn du nicht Root bist. Es braucht ein sudo-Passwort.
- {back} verlässt die Tabelle.

Die Projekte werden nacheinander verschoben. Vor jedem wird die Vorschau neu genommen, ein dann gesperrtes Projekt wird übersprungen. Ein gescheitertes Projekt wird vollständig zurückgenommen, das nächste folgt. Ein Rückweg, der nicht fertig wird, hält den Rest an: das Ergebnis listet dann, was von Hand zu tun ist.
Das Ergebnis nennt jedes Projekt als verschoben, zurückgenommen, übersprungen oder nicht versucht. Daten werden nie kopiert oder gelöscht.

Details: `qhost help sources`, `man qhost-source-move`.
