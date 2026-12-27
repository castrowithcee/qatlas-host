---
title: Alle Vorschläge
keywords: [Vorschläge, Übersicht, freigeben, ablehnen, filtern, Bereich, Absender, Leitstelle]
---
# Alle Vorschläge

Übersicht > Vorschläge listet die Vorschläge des Host-Dienstes und aller Deploy-Dienste an einer Stelle. Host > Vorschläge und Deployment > Vorschläge zeigen dieselben Vorschläge, je für ihren Bereich.

Offene Vorschläge stehen zuerst, der früher ablaufende oben. Eine Zeile zeigt Bereich, Art, Absender („Qatlas Host selbst“ bei einer Gegenmaßnahme nach einem Einbruchsverdacht), die Begründung als dessen Text, den Ablauf und den Zustand.

- {up} und {down} wählen eine Zeile, {search} filtert nach deiner Eingabe und {back} hebt das auf.
- {enter} öffnet den Vorschlag so wie in seinem Bereich.
- {filter} grenzt die Liste auf Host oder Deployment und auf einen Benutzer oder eine Leitstelle ein.
- {approve} und {reject} entscheiden den markierten offenen Vorschlag zum Host direkt in der Liste. Ein Vorschlag eines Deploy-Dienstes wird in seiner Ansicht entschieden.
- {toggle} hakt einen offenen Vorschlag an. Ein Gerät oder ein Profil einer Control station nimmt keinen Haken an, darüber wird einzeln entschieden. Mit Haken entscheiden {approve} und {reject} sie zusammen. Eine Zeile über der Liste nennt ihre Zahl.
- {reload} liest die Vorschläge neu.

Nach einer Entscheidung öffnet sich der nächste offene Vorschlag der Liste in ihrer Reihenfolge und Filterung. Ist keiner mehr offen, schließt die Ansicht mit einem Satz.

Ein Dienst, der nicht antwortet, steht über der Liste, die dann die Vorschläge der übrigen zeigt.

Details: `qhost help proposals`, `man qhost-proposal`.
