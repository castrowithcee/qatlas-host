---
title: Vorschläge
keywords: [Vorschlag, vorschlagen, Updates, Rezept, Dienst neu starten, Stack, Zurückziehen, Rolle anfragen, Grund]
---
# Vorschläge

Die Ansicht eines Hosts listet, was diese Leitstelle dort vorgeschlagen hat, das Neueste zuerst. Der Host antwortet jedes Mal, wenn du die Ansicht öffnest, und bei {reload}.

Ein Vorschlag ändert von sich aus nichts. Ein Admin auf dem Host liest ihn mit deinem Grund und übernimmt oder lehnt ihn ab. Ein offener Vorschlag läuft nach 14 Tagen ab.

Die Tasten erscheinen nur, wenn der Host dieser Leitstelle die Rolle anfragen gegeben hat:

- {ctlupdates} spielt alle verfügbaren Updates ein oder frischt nur die Paketliste auf: direkt, wo der Host es erlaubt, sonst als Vorschlag. Sicherheitsupdates allein stehen nur dort zur Wahl, wo der Host sie erlaubt. Der Host wird nie neu gestartet.
- {stackrestart}, {stackupdate} und {deploy} schlagen vor, einen Stack neu zu starten, ihn innerhalb seiner Update-Regel zu aktualisieren oder ihn aus seinem Repository auszurollen. Aktualisieren fehlt, solange der Host kein Update meldet.
- {ctlrecipe} installiert ein Software-Rezept oder stellt das auf dem Host installierte ein. Hat ein Rezept Einstellungen, zeigt sie ein zweites Formular, geheime nie. Ein als direkt markiertes Rezept läuft direkt, jedes andere wird ein Vorschlag.
- {ctlservice} startet einen Dienst neu, mit seinem vollen Namen wie nginx.service: direkt, wo der Host es erlaubt, sonst als Vorschlag.
- {ctlwithdraw} schließt einen offenen Vorschlag dieser Leitstelle.

Jedes Formular hat einen optionalen Grund. Es führt zu einer Frage, die den Host nennt. Erst {yes} sendet, und zwar einmal. Kommt keine klare Antwort, kann der Vorschlag angekommen sein: Sieh in der Liste nach, bevor du ihn erneut sendest.

## Berechtigungen und direkte Aktionen

Die Ansicht eines Hosts zeigt, was der Host dieser Leitstelle ohne Genehmigung erlaubt, und den Fingerabdruck ihres Schlüssels, den ein Admin dort unter Host > Leitstellen > Berechtigungen eingibt, um eine Gruppe einzuschalten. Ein Host einer früheren Version kennt keine Berechtigungen. Die Gruppen sind services (Dienste neu starten), updates (Updates einspielen) und recipes (Rezepte aus einer festen Liste von qhost installieren und einstellen). Kein Port wird geöffnet, und die Meldung am Ende nennt die Ports, die ein Rezept braucht.

Stellst du ein Rezept ein, weiß diese Leitstelle nicht, was auf dem Host gerade gilt. Das Formular zeigt die Voreinstellungen, alle werden gesendet, und sie ersetzen dort jede Einstellung. Wurde eine Datei des Rezepts auf dem Host von Hand geändert, ändert ein direkter Lauf nichts und sagt das.

Formular und Frage sagen vor dem Senden, ob die Aktion direkt läuft oder ein Vorschlag wird. Eine direkte Aktion fragt zuerst, wird genau einmal gesendet und wartet auf den Ausgang, bei einem Dienst bis zu 2 Minuten, bei Updates und Rezepten bis zu 15 Minuten. Verlangt der Host doch eine Genehmigung, wird ein Vorschlag gesendet, und eine Meldung sagt das. Sicherheitsupdates allein werden dann gar nicht gesendet. Ist der Ausgang unklar, sieh in die Liste oder auf den Host, bevor du erneut sendest.

Der Abschnitt Vorschläge listet auch die direkten Aktionen, die der Host noch hält, bis zu 7 Tage, mit einem kurzen Grund, wo es einen gibt, den Ports, die ein Rezept braucht, und ob der Host einen Neustart brauchte.

Mit der Rolle lesen kann diese Leitstelle nur zusehen. Ein Admin des Hosts entfernt sie dort unter Host > Leitstellen und lädt sie mit der Rolle anfragen neu ein. Koppele danach neu.
