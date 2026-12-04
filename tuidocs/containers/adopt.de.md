---
title: Fremdes Projekt übernehmen
keywords: [übernehmen, fremdes Projekt, eigene Quelle, Git-Repository, Umzug, Stack-Ordner]
---
# Fremdes Projekt übernehmen

Das Übernehmen macht ein laufendes Compose-Projekt zu einem Stack-Ordner dieses Hosts, ausgehend von den Labels seiner Container. Vor der letzten Frage ändert sich nichts.

Zuerst fragt ein Formular, wie:

- Eine eigene Quelle macht den Ordner zu einem eigenen Stack-Ordner, mit einem neuen Git-Repository, wo er keines hat.
- In eine bestehende Quelle verschoben gibt dem Projekt einen Ordner in einer bestehenden Quelle, siehe die Seite zum Umzug.
- {enter} öffnet die Auswahl, {save} geht weiter, {back} verwirft das Formular. Kann keine Quelle der Engine das Projekt aufnehmen, nennt das Formular den Grund und den Weg zu einer neuen (Stacks > Stack-Ordner hinzufügen); eigene Quelle bleibt die Wahl.

Die nächsten Seiten sind die Fragen des Hinzufügens eines Stack-Ordners:

- {yes} nimmt die Änderungen vor, {no} oder {enter} bricht ab, {up} und {down} scrollen.
- {withremote} und {choose} werden womöglich angeboten, wie dort.

Ein Ordner, der eine eigene Quelle geworden ist, kann danach nicht mehr in eine bestehende Quelle umziehen.
Warnungen nennen, was ein Deploy anders an Compose übergäbe als das, was jetzt läuft, sodass der erste Deploy neue Container anlegte, statt die laufenden zu übernehmen.
Ein Projekt, das sich nicht übernehmen lässt, bekommt eine Seite mit dem Grund und ohne Weg weiter. Schließe sie mit {no}, {enter} oder {back}.

Details: `qhost help sources`, `man qhost-source-add`.
