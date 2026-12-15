---
title: Vorschlag einer Änderung
keywords: [Vorschlag, freigeben, Startpasswort, freie Befehle, ausführen, Ergebnis]
---
# Vorschlag einer Änderung

Das Blatt beginnt mit der Begründung des Einreichers, als dessen Text, und zeigt, wer ihn vorgeschlagen hat, eine Person mit Konto oder eine Leitstelle, und in welchem Zustand, die Änderung als Satz, eine rote Warnung, wo sie root, ein Systemkonto, das Docker-Recht oder einen Systempfad berührt, und die genauen Befehle, wie von Hand getippt.

## Vorschlag

- {up} und {down} scrollen.
- {yes} gibt einen offenen Vorschlag frei, der die Prüfung besteht. Es geht nur zur Frage weiter, die die Befehle zeigt, und vor deiner Antwort darauf wird nichts angewendet.
- {no} schließt das Blatt. {back} und {enter} ebenso.

## Startpasswort

Ein Vorschlag für einen neuen Benutzer enthält nie das Passwort. Das Formular fragt es zweimal ab, beim Tippen verborgen. {save} geht zur Frage weiter, {back} verwirft das Formular.

## Freie Befehle

Das Blatt zeigt den Grund und die Befehle wörtlich, und {yes} heißt ausführen. Die Frage nennt die Zahl der Befehle. {yes} führt sie als root mit sudo nacheinander aus und hält beim ersten an, der scheitert. Nichts lässt sich rückgängig machen. {no} verwirft.

## Ergebnis der Befehle

Das Blatt listet jeden Befehl mit Exit-Code und Ausgabe und markiert die, die nicht liefen. {no}, {back} und {enter} schließen es. {up} und {down} scrollen.
