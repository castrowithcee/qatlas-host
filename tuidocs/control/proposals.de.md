---
title: Vorschläge
keywords: [Vorschlag, vorschlagen, Updates, Rezept, Dienst neu starten, Zurückziehen, Rolle anfragen, Grund, Leitstelle]
---
# Vorschläge

In der Ansicht eines Hosts listet der Abschnitt Vorschläge, was diese Leitstelle dort vorgeschlagen hat: die Zeit, die Änderung in Worten und den Stand. Der Host antwortet jedes Mal, wenn du die Ansicht öffnest und bei {reload}. Hier wird nichts gespeichert.

Ein Vorschlag ändert von sich aus nichts. Ein Admin auf dem Host liest ihn mit deinem Grund und übernimmt oder lehnt ihn ab. Der Host prüft ihn mit seinen eigenen Regeln und kann ihn verweigern. Ein offener Vorschlag läuft nach 14 Tagen ab.

Die Tasten erscheinen nur, wenn der Host dieser Leitstelle die Rolle anfragen gegeben hat:

- {ctlupdates} schlägt vor, alle verfügbaren Updates einzuspielen.
- {ctlrecipe} schlägt vor, ein Software-Rezept mit seinen Standardeinstellungen zu installieren. Angeboten werden nur Rezepte ohne Einstellungen und ohne Geheimnis.
- {ctlservice} schlägt vor, einen Dienst neu zu starten, mit seinem vollen Namen wie nginx.service. Der Host selbst startet nicht neu.
- {ctlwithdraw} schließt einen offenen Vorschlag dieser Leitstelle. Einer, über den ein Admin entschieden hat, bleibt, wie er ist.

Jedes Formular hat einen optionalen Grund von höchstens 500 Zeichen. {save} führt zu einer Frage, die den Host nennt. Erst {yes} sendet, und zwar einmal.

Stände: offen, übernommen, abgelehnt (mit dem Grund des Admins), fehlgeschlagen, zurückgezogen und abgelaufen. Warum eine Änderung fehlschlug, zeigt nur der Host selbst.

Kommt keine klare Antwort, kann der Vorschlag angekommen sein. Er wird nie von selbst wiederholt: Sieh erst in der Liste nach.

Mit der Rolle lesen kann diese Leitstelle nur zusehen. Ein Admin des Hosts entfernt sie unter Host > Leitstellen und lädt sie mit der Rolle anfragen neu ein, danach koppelst du neu.

Einzelheiten: `qhost control propose --help`, `qhost control proposals --help`.
