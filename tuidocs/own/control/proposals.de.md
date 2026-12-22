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
- {ctlservice} startet einen Dienst neu, mit seinem vollen Namen wie nginx.service: direkt, wo der Host es erlaubt, sonst als Vorschlag.
- {ctlwithdraw} schließt einen offenen Vorschlag dieser Leitstelle.

Jedes Formular hat einen optionalen Grund. Es führt zu einer Frage, die den Host nennt. Erst {yes} sendet, und zwar einmal. Kommt keine klare Antwort, kann der Vorschlag angekommen sein: Sieh in der Liste nach, bevor du ihn erneut sendest.

## Berechtigungen und direkte Aktionen

Die Ansicht eines Hosts zeigt, was der Host dieser Leitstelle ohne Genehmigung erlaubt, und den Fingerabdruck ihres Schlüssels, den ein Admin dort unter Host > Leitstellen > Berechtigungen eingibt, um eine Gruppe einzuschalten. Ein Host einer früheren Version kennt keine Berechtigungen. Bisher lässt sich nur der Neustart eines Dienstes erlauben.

Formular und Frage sagen vor dem Senden, ob die Aktion direkt läuft oder ein Vorschlag wird. Eine direkte Aktion fragt zuerst, wird genau einmal gesendet und wartet bis zu 2 Minuten auf den Ausgang. Verlangt der Host doch eine Genehmigung, wird ein Vorschlag gesendet, und eine Meldung sagt das. Ist der Ausgang unklar, sieh in die Liste oder auf den Host, bevor du erneut sendest.

Der Abschnitt Vorschläge listet auch die direkten Aktionen, die der Host noch hält, bis zu 7 Tage.

Mit der Rolle lesen kann diese Leitstelle nur zusehen. Ein Admin des Hosts entfernt sie dort unter Host > Leitstellen und lädt sie mit der Rolle anfragen neu ein. Koppele danach neu.
