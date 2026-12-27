---
title: Vorschläge
keywords: [Vorschlag, vorschlagen, Updates, Rezept, Dienst neu starten, Stack neu starten, Stack aktualisieren, Stack ausrollen, Zurückziehen, Rolle anfragen, Grund, Leitstelle]
---
# Vorschläge

In der Ansicht eines Hosts listet der Abschnitt Vorschläge, was diese Leitstelle dort vorgeschlagen hat, die Vorschläge an den Host und die zu seinen Stacks zusammen, der neueste zuerst: die Zeit, die Änderung in Worten und den Stand. Der Host antwortet jedes Mal, wenn du die Ansicht öffnest und bei {reload}. Hier wird nichts gespeichert.

Ein Vorschlag ändert von sich aus nichts. Ein Admin auf dem Host liest ihn mit deinem Grund und übernimmt oder lehnt ihn ab. Der Host prüft ihn mit seinen eigenen Regeln und kann ihn verweigern. Ein offener Vorschlag läuft nach 14 Tagen ab.

Die Tasten erscheinen nur, wenn der Host dieser Leitstelle die Rolle anfragen gegeben hat:

- {ctlupdates} spielt alle verfügbaren Updates ein oder frischt nur die Paketliste auf: direkt, wo der Host es erlaubt, sonst als Vorschlag. Sicherheitsupdates allein stehen nur dort zur Wahl, wo der Host sie erlaubt, weil es dafür keinen Vorschlag gibt. Der Host wird nie neu gestartet.
- {stackrestart} startet alle Container eines Stacks neu und {stackupdate} setzt einen Stack auf die Versionen, die seine Update-Regel erlaubt, direkt, wo der Host es erlaubt (siehe Aktionen an Stacks), sonst als Vorschlag. {deploy} schlägt vor, einen Stack aus seinem Repository auszurollen. Das Formular listet die Stacks, die der Host gemeldet hat, mit ihrer Engine, wenn sie nicht system ist. Update bietet nur Stacks an, für die der Host ein Update meldet, und fehlt, solange es keins gibt. Die Tasten sind die der gleichen Aktionen unter Deployment > Stacks.
- {ctlrecipe} installiert ein Software-Rezept oder stellt das auf dem Host installierte ein. Hat ein Rezept Einstellungen, zeigt sie ein zweites Formular. Geheime erscheinen nie, die gibt ein Admin auf dem Host ein. Ein als direkt markiertes Rezept läuft direkt, jedes andere wird ein Vorschlag.
- {ctlservice} startet einen Dienst neu, mit seinem vollen Namen wie nginx.service: direkt, wo der Host es erlaubt (siehe Berechtigungen), sonst als Vorschlag. Der Host selbst startet nicht neu.
- {ctlwithdraw} schließt einen offenen Vorschlag dieser Leitstelle, von beiden Arten. Einer, über den ein Admin entschieden hat, bleibt, wie er ist.

Ein Vorschlag zu einem Stack geht an den Deploy-Dienst der Engine des Stacks. Auf dem Host erscheint er unter Übersicht > Vorschläge und Deployment > Vorschläge als von dieser Leitstelle, und bei der Freigabe eines Updates stehen die Versionen, die es setzen würde. Am Stack geschieht nichts, bevor dort ein Admin freigibt.

Jedes Formular hat einen optionalen Grund von höchstens 500 Zeichen. {save} führt zu einer Frage, die den Host nennt. Erst {yes} sendet, und zwar einmal.

## Berechtigungen und direkte Aktionen

Die Ansicht eines Hosts hat den Abschnitt Berechtigungen. Er listet, was der Host dieser Leitstelle ohne Genehmigung erlaubt, gelesen vom Host beim Öffnen der Ansicht und bei {reload}, und den Fingerabdruck des Schlüssels dieser Leitstelle, den ein Admin des Hosts unter Host > Leitstellen > Berechtigungen eingibt, um eine Gruppe einzuschalten. Ein Host einer früheren Version kennt keine Berechtigungen. Die Gruppen sind:

- services startet Dienste neu, außer denen, von denen der Zugang zum Host oder sein Schutz abhängt.
- updates spielt Updates ein und frischt die Paketliste auf.
- recipes installiert Rezepte aus einer festen Liste von Qatlas Host und stellt sie ein. Keines davon hat ein Geheimnis, und kein Port wird geöffnet. Die Meldung am Ende nennt die Ports, die ein Rezept braucht.

Beim Installieren eines Rezepts wird eine Einstellung, die du auf der Voreinstellung lässt, nicht gesendet, und der Host nimmt seine Voreinstellung. Beim Einstellen weiß diese Leitstelle nicht, was dort gerade gilt: Das Formular zeigt die Voreinstellungen, alle werden gesendet, und sie ersetzen jede Einstellung auf dem Host. Wurde dort eine Datei des Rezepts von Hand geändert, ändert ein direkter Lauf nichts und sagt das.

Formular und Frage sagen vor dem Senden, ob die Aktion direkt läuft oder ein Vorschlag wird. Eine direkte Aktion fragt zuerst und führt dann den angezeigten Befehl `sudo qhost control propose` mit `--confirm` aus. Sie wird genau einmal gesendet, und die Ansicht wartet auf den Ausgang, bei einem Dienst bis zu 2 Minuten, bei Updates und Rezepten bis zu 15 Minuten. Der Host entscheidet erneut: Verlangt er doch eine Genehmigung, wird ein Vorschlag gesendet, und eine Meldung sagt das. Sicherheitsupdates allein werden dann gar nicht gesendet. Ist der Ausgang unklar, sieh in die Liste oder auf den Host, bevor du erneut sendest. War ein Vorschlag angekündigt, läuft nichts direkt.

Der Abschnitt Vorschläge listet auch die direkten Aktionen, die der Host für diese Leitstelle noch hält, bis zu 7 Tage: läuft, erledigt, fehlgeschlagen oder unklar, mit einem kurzen Grund, wo es einen gibt, den Ports, die ein Rezept braucht, und ob der Host einen Neustart brauchte. Mehr zu einem Fehler zeigt nur dieser Host.

## Aktionen an Stacks

Ein Admin eines Hosts kann dieser Leitstelle mit sudo einzelne Aktionen an einem Stack erlauben, oder mit der Gruppe stacks alle an jedem Stack der System-Engine. Die Stacks einer rootless Instanz erlaubt ein Admin mit sudo auf dieser Instanz. Das Feld Stacks nennt unter jedem Stack, was dort direkt läuft, auf der Kommandozeile tut das `qhost control allowed`.

- {stackrestart} startet einen Stack neu, {stackupdate} aktualisiert ihn innerhalb seiner Update-Regel. Die Ansicht liest erneut vom Host, was er erlaubt, und die Frage sagt, ob die Aktion direkt läuft oder ein Vorschlag wird. {deploy} ist immer ein Vorschlag.
- {ctlcontainer} startet einen Container neu, gewählt unter den Namen, die der Host nennt, {ctlcheck} prüft einen Stack erneut auf Updates. Beide erscheinen nur, wo der Host sie erlaubt, weil es dafür keinen Vorschlag gibt.

Eine direkte Aktion fragt zuerst, wird genau einmal gesendet und bis zum Ende verfolgt, bei einem Update bis zu 15 Minuten. Sie wird nie von selbst wiederholt oder in einen Vorschlag umgewandelt: Lehnt der Host sie ab, lief nichts. Eine angenommene Aktion kann trotzdem fehlschlagen, weil das Recht weg ist, wenn sie an der Reihe ist. Ist der Ausgang unklar, sieh in die Liste oder auf den Host, bevor du erneut sendest. Ein Host einer früheren Version erlaubt an Stacks nichts.

Ein Hinweis unter der Liste sagt, wenn der Host keine Vorschläge zu Stacks listet (ältere Version), wenn ältere weggelassen sind oder wenn ein Deploy-Dienst nicht antwortete und die Liste daher unvollständig sein kann.

Stände: offen, übernommen, abgelehnt (mit dem Grund des Admins), fehlgeschlagen, zurückgezogen und abgelaufen. Warum eine Änderung fehlschlug, zeigt nur der Host selbst.

Kommt keine klare Antwort, kann der Vorschlag angekommen sein. Er wird nie von selbst wiederholt: Sieh erst in der Liste nach.

Mit der Rolle lesen kann diese Leitstelle nur zusehen. Ein Admin des Hosts entfernt sie unter Host > Leitstellen und lädt sie mit der Rolle anfragen neu ein, danach koppelst du neu.

Einzelheiten: `qhost control propose --help`, `qhost control proposals --help`.
