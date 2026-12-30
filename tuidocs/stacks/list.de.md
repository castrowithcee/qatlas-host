---
title: Stack-Liste
keywords: [Liste, Ordner, Stack, Hinzufügen, Deploy-Schlüssel, Remote]
---
# Stack-Liste

Jeder Stack-Ordner ist eine Zeile mit seiner Art (Klon oder lokal) und seinem letzten Abruf, die Stacks des Ordners stehen darunter. Die Details des markierten Ordners zeigen seine Adresse und seinen letzten Abruf. Ohne Ordner weist die Seite aufs Hinzufügen hin.

Neue Stacks, die eine Grenze anhält, stehen über der Liste, mit einem Eintrag je Quelle, der Zahl und der Grenze. Ein Klick auf den Eintrag oder {held} öffnet die Entscheidung darüber.

Auf einer Ordnerzeile:

- {new} fügt einen Stack-Ordner hinzu, {stackimport} richtet einen Stack aus einem Archiv ein. {enter}, {left} und {right} klappen den Ordner zu und auf.
- {fetch} ruft das Remote jetzt ab und {edit} öffnet den Deploy-Schlüssel des Ordners. Beides nur bei einem Klon.
- {remote} fügt einem lokalen Ordner ein Remote hinzu.
- {merge} mergt den Remote in die lokalen Commits eines solchen Ordners, nach einer Vorschau, und pusht den Merge.
- {follow} folgt dem Remote eines Ordners, dessen Abruf an Commits scheiterte, die dem Remote fehlen, nach einer Vorschau und sichert sie unter einem Ref.
- {secure} macht das .git eines Ordners nur für root beschreibbar, wenn die Zeile sagt, dass dort kein Git läuft. Ohne root läuft `sudo qhost source secure`.
- {delete} löst den Ordner.
- {files} öffnet die Dateien des Ordners. {changes} öffnet seine Änderungen, wo er welche hat, und {commit} committet sie.

Auf einer Stack-Zeile:

- {enter} öffnet den Stack oder den Fortschritt des Updates, das für ihn läuft. {toggle} markiert ihn für eine Aktion.
- {stackupdate}, {deploy} und die weiteren Buchstabentasten der Aktionen führen eine Aktion auf den markierten Stacks aus, sonst auf dem gewählten.
- {cancelrun} bricht den Lauf des gewählten Stacks nach einer Frage ab. Es wird nur angeboten, solange der Stack einen laufenden Lauf hat.
- {stackremove} entfernt den gewählten Stack endgültig mit seinen Daten, nachdem du seinen Namen getippt hast. Es wird für Stacks der System-Engine angeboten, auch für einen, der als entfernt markiert ist.
- {check} fragt die Registries für die markierten Stacks ab, sonst für den gewählten, jeden in seiner Engine. {checkall} fragt sie für alle Stacks aller Engines ab, die du lesen darfst. Beide ändern nichts an den Stacks.
- Ein Stack, dessen letzte Wartungsfenster mindestens zweimal in Folge übersprungen endeten, zeigt in der Spalte Befunde „N Fenster in Folge übersprungen“ in der Warnfarbe. Seine Details nennen den Grund.
- Ein Stack, dessen Ordner nicht committete Änderungen hat, zeigt in der Spalte Befunde „nicht committet“ in der Warnfarbe, und bei den Zuständen steht dieselbe Marke. {changes} öffnet Deployment > Änderungen mit dem Stack angehakt, {commit} fragt dort auch gleich nach seinem Commit, und der Befehl `:diff` ist ein weiterer Name von `:changes`. {changes} gehört auch zu den Aktionen der Seite.

Auf jeder Zeile:

- {update} sucht nach einer neueren Version von Qatlas Host und installiert es nach einer Frage über sudo. Die Oberfläche bietet danach das Beenden an und muss neu gestartet werden.
- {search} filtert die Liste. {reload} liest sie neu.
- {setupdeploy} richtet einen Deploy-Dienst ein oder öffnet die Befunde für einen, der nicht antwortet.
- {menu} und ein Name führen in einen anderen Bereich.

In der Dateiansicht eines Ordners, geöffnet mit {files}:

- {enter} öffnet einen Ordner oder eine Datei. {search} filtert die Einträge. Ein Filter, der mit einem Stern beginnt, sucht unterhalb des gezeigten Ordners.
- {back} löscht den Filter, geht einen Ordner hoch und führt an der Wurzel zur Liste zurück.
- {new}, {rename}, {copy} und {delete} ändern Dateien, {edit} bearbeitet die markierte. {changes} öffnet die nicht committeten Änderungen, wo es welche gibt, und {commit} committet sie. Nach dem Speichern sagt ein Hinweis, dass noch nichts committet ist. {reload} liest den Ordner neu.

Die Spalte Modus nennt nach einem Punkt den höchsten Versionsschritt, bis zu dem der Stack von selbst aktualisiert: patch, minor oder major, im Modus automatic major in der Warnfarbe. Die Spalte Zustand zeigt „beobachtet bis HH:MM“, solange ein Update beobachtet wird.
Solange die HTTP-Prüfung eines Stacks nicht besteht, steht sein Zustand als nicht bereit in der Warnfarbe. Das endet, sobald die Prüfung wieder besteht, oder mit dem Zurückrollen am Ende der Beobachtungszeit.
Der Ordner .git und die Einstellungen in `.qatlas/qhost` werden in der Dateiansicht nur gelesen.

Details: `qhost help sources`, `qhost help stack-settings`, `qhost help containers`
