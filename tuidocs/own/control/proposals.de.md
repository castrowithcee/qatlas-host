---
title: Vorschläge
keywords: [Vorschlag, vorschlagen, Updates, Rezept, Dienst neu starten, Stack, Zurückziehen, Rolle anfragen, Grund]
---
# Vorschläge

Die Ansicht eines Hosts listet, was diese Leitstelle dort vorgeschlagen hat, das Neueste zuerst. Der Host antwortet jedes Mal, wenn du die Ansicht öffnest, und bei {reload}.

Ein Vorschlag ändert von sich aus nichts. Ein Admin auf dem Host liest ihn mit deinem Grund und übernimmt oder lehnt ihn ab. Ein offener Vorschlag läuft nach 14 Tagen ab.

Die Tasten erscheinen nur, wenn der Host dieser Leitstelle die Rolle anfragen gegeben hat:

- {ctlupdates} schlägt vor, alle verfügbaren Updates einzuspielen.
- {stackrestart}, {stackupdate} und {deploy} schlagen vor, einen Stack neu zu starten, ihn innerhalb seiner Update-Regel zu aktualisieren oder ihn aus seinem Repository auszurollen. Aktualisieren fehlt, solange der Host kein Update meldet.
- {ctlrecipe} schlägt vor, ein Software-Rezept mit seinen Standardeinstellungen zu installieren.
- {ctlservice} schlägt vor, einen Dienst neu zu starten, mit seinem vollen Namen wie nginx.service.
- {ctlwithdraw} schließt einen offenen Vorschlag dieser Leitstelle.

Jedes Formular hat einen optionalen Grund. Es führt zu einer Frage, die den Host nennt. Erst {yes} sendet, und zwar einmal. Kommt keine klare Antwort, kann der Vorschlag angekommen sein: Sieh in der Liste nach, bevor du ihn erneut sendest.

Mit der Rolle lesen kann diese Leitstelle nur zusehen. Ein Admin des Hosts entfernt sie dort unter Host > Leitstellen und lädt sie mit der Rolle anfragen neu ein. Koppele danach neu.
