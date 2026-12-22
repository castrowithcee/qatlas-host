---
title: Vorschläge
keywords: [Vorschlag, vorschlagen, Updates, Rezept, Dienst neu starten, Stack neu starten, Stack aktualisieren, Stack ausrollen, Zurückziehen, Rolle anfragen, Grund, Leitstelle]
---
# Vorschläge

In der Ansicht eines Hosts listet der Abschnitt Vorschläge, was diese Leitstelle dort vorgeschlagen hat, die Vorschläge an den Host und die zu seinen Stacks zusammen, der neueste zuerst: die Zeit, die Änderung in Worten und den Stand. Der Host antwortet jedes Mal, wenn du die Ansicht öffnest und bei {reload}. Hier wird nichts gespeichert.

Ein Vorschlag ändert von sich aus nichts. Ein Admin auf dem Host liest ihn mit deinem Grund und übernimmt oder lehnt ihn ab. Der Host prüft ihn mit seinen eigenen Regeln und kann ihn verweigern. Ein offener Vorschlag läuft nach 14 Tagen ab.

Die Tasten erscheinen nur, wenn der Host dieser Leitstelle die Rolle anfragen gegeben hat:

- {ctlupdates} schlägt vor, alle verfügbaren Updates einzuspielen.
- {stackrestart} schlägt vor, alle Container eines Stacks neu zu starten, {stackupdate}, einen Stack auf die Versionen zu setzen, die seine Update-Regel erlaubt, und {deploy}, einen Stack aus seinem Repository auszurollen. Das Formular listet die Stacks, die der Host gemeldet hat, mit ihrer Engine, wenn sie nicht system ist. Update bietet nur Stacks an, für die der Host ein Update meldet, und fehlt, solange es keins gibt. Die Tasten sind die der gleichen Aktionen unter Deployment > Stacks.
- {ctlrecipe} schlägt vor, ein Software-Rezept mit seinen Standardeinstellungen zu installieren. Angeboten werden nur Rezepte ohne Einstellungen und ohne Geheimnis.
- {ctlservice} startet einen Dienst neu, mit seinem vollen Namen wie nginx.service: direkt, wo der Host es erlaubt (siehe Berechtigungen), sonst als Vorschlag. Der Host selbst startet nicht neu.
- {ctlwithdraw} schließt einen offenen Vorschlag dieser Leitstelle, von beiden Arten. Einer, über den ein Admin entschieden hat, bleibt, wie er ist.

Ein Vorschlag zu einem Stack geht an den Deploy-Dienst der Engine des Stacks. Auf dem Host erscheint er unter Übersicht > Vorschläge und Deployment > Vorschläge als von dieser Leitstelle, und bei der Freigabe eines Updates stehen die Versionen, die es setzen würde. Am Stack geschieht nichts, bevor dort ein Admin freigibt.

Jedes Formular hat einen optionalen Grund von höchstens 500 Zeichen. {save} führt zu einer Frage, die den Host nennt. Erst {yes} sendet, und zwar einmal.

## Berechtigungen und direkte Aktionen

Die Ansicht eines Hosts hat den Abschnitt Berechtigungen. Er listet, was der Host dieser Leitstelle ohne Genehmigung erlaubt, gelesen vom Host beim Öffnen der Ansicht und bei {reload}, und den Fingerabdruck des Schlüssels dieser Leitstelle, den ein Admin des Hosts unter Host > Leitstellen > Berechtigungen eingibt, um eine Gruppe einzuschalten. Ein Host einer früheren Version kennt keine Berechtigungen. Bisher lässt sich nur der Neustart eines Dienstes erlauben.

Formular und Frage sagen vor dem Senden, ob die Aktion direkt läuft oder ein Vorschlag wird. Eine direkte Aktion fragt zuerst und führt dann `sudo qhost control propose restart-service` mit `--confirm` aus. Sie wird genau einmal gesendet, und die Ansicht wartet bis zu 2 Minuten auf den Ausgang. Der Host entscheidet erneut: Verlangt er doch eine Genehmigung, wird ein Vorschlag gesendet, und eine Meldung sagt das. Ist der Ausgang unklar, sieh in die Liste oder auf den Host, bevor du erneut sendest. War ein Vorschlag angekündigt, läuft nichts direkt.

Der Abschnitt Vorschläge listet auch die direkten Aktionen, die der Host für diese Leitstelle noch hält, bis zu 7 Tage: läuft, erledigt, fehlgeschlagen oder unklar. Warum eine fehlschlug, zeigt nur dieser Host.

Ein Hinweis unter der Liste sagt, wenn der Host keine Vorschläge zu Stacks listet (ältere Version), wenn ältere weggelassen sind oder wenn ein Deploy-Dienst nicht antwortete und die Liste daher unvollständig sein kann.

Stände: offen, übernommen, abgelehnt (mit dem Grund des Admins), fehlgeschlagen, zurückgezogen und abgelaufen. Warum eine Änderung fehlschlug, zeigt nur der Host selbst.

Kommt keine klare Antwort, kann der Vorschlag angekommen sein. Er wird nie von selbst wiederholt: Sieh erst in der Liste nach.

Mit der Rolle lesen kann diese Leitstelle nur zusehen. Ein Admin des Hosts entfernt sie unter Host > Leitstellen und lädt sie mit der Rolle anfragen neu ein, danach koppelst du neu.

Einzelheiten: `qhost control propose --help`, `qhost control proposals --help`.
