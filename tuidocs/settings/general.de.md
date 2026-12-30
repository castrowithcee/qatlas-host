---
title: Allgemein
keywords: [Allgemein, Aussehen, neue Versionen, Update-Prüfung, Auslastungszeile, Statusleiste, Fußzeile, Theme, Design, Sprache, Maus, Rechtsklick, Kontextmenü, Tooltips, Symbole, Bilder, Editor, sudo, Passwort]
---
# Allgemein

Die Abschnitte Aussehen (Theme, Symbole, Bilder, Auslastungszeile, Statusangaben, Fußzeile) und Allgemein (Sprache, Startansicht, Maus, Rechtsklick, Tooltips, Editor, Prüfung auf Updates, sudo vergessen nach) enthalten die Voreinstellungen dieses Geräts. Bis auf sudo vergessen nach sind diese Felder in jedem Qatlas-Werkzeug gleich. Was für den ganzen Host gilt, steht unter Einstellungen > Host.

- {next} und {prev} wechseln zwischen den Feldern.
- {enter} öffnet die Liste eines Felds mit Auswahl, darin markieren {up} und {down} einen Wert und {enter} übernimmt ihn. Textfelder nehmen Eingaben.
- Eine Auswahl gilt und speichert sofort, ein Text, sobald {enter} ihn übernimmt oder du das Feld verlässt. Es gibt nichts zu speichern. Die Startansicht gilt ab dem nächsten Start.
- {back} schließt die Einstellungen ohne Rückfrage.

Bei eingeschalteter Maus markierst du Text wie im Terminal mit gedrückter Umschalttaste. Mit Rechtsklick öffnet die rechte Taste das Kontextmenü eines Eintrags. Ausgeschaltet öffnen es ein Klick mit Alt und ein langes Drücken weiter. Bei ausgeschalteter Maus wirkt keines davon. Tooltips (standardmäßig an) zeigt neben dem ruhenden Mauszeiger, was ein Klick tut, und seine Taste. Ausgeschaltet bleibt die Hervorhebung unter dem Zeiger. Die Einstellung steht als `tooltips` in `~/.qatlas/qhost/tui.yaml`, und eine ältere Version von Qatlas Host ignoriert den Schlüssel.

Wo das Terminal Bilder zeichnet, sind die Symbole vor den Hauptpunkten und den Aktionen Bilder und brauchen keine besondere Schrift; Bilder (Vorgabe automatisch) auf aus lässt es bei Schriftzeichen. Symbole wählt diese Zeichen: Unicode (Vorgabe) zeichnet einfache Zeichen, Nerd Font braucht eine passende gepatchte Schrift im Terminal, ohne Symbole erscheint keines, auch kein Bild. Auslastungszeile zeigt oder blendet die Zeile mit CPU, RAM, Swap, der vollsten Platte, GPU und Netzwerk aus, alle zwei Sekunden gemessen, und misst nichts, solange sie aus ist. Werte ab 80 % sind als Warnung markiert, ab 95 % als Fehler. Statusangaben (Vorgabe unten) legt fest, wo die Zustände, die Meldungen, die Auslastungszeile und der Hinweis auf ein Release stehen: in einer Statusleiste in der letzten Zeile oder oben im Kopf, mit der Auslastungszeile darunter. Fußzeile legt fest, wie viele Zeilen der Text unten im Bild belegen darf, solange die Statusangaben oben stehen: bis zu zwei (Vorgabe) oder eine. Die Aktionen einer Seite stehen nicht dort, sondern in der Leiste oben, und was dort nicht passt, führt die Aktionsübersicht. Auf Updates prüfen (standardmäßig an) lässt die Oberfläche beim Start und danach höchstens einmal am Tag bei GitHub nach einem neueren stabilen Release fragen und zeigt es bei den Zuständen an. `QHOST_NO_UPDATE_CHECK=1` schaltet die Prüfung ab, was die Einstellung auch sagt.

sudo vergessen nach (standardmäßig 5 Minuten) ist die Zeit ohne Tasten- oder Mauseingabe, nach der Qatlas Host `sudo -k` aufruft, und es ruft es auch beim Beenden von Qatlas Host auf, ebenso bei einem Beenden-Signal. `sudo` merkt sich das Passwort eine Weile, für jeden Befehl in diesem Terminal. Vergessen heißt: Die nächste Aktion mit root fragt wie gewohnt wieder nach dem Passwort, und auf dem Bildschirm erscheint nichts Neues. Andere Terminals behalten, was sie sich gemerkt haben. Läuft Qatlas Host selbst mit root (`sudo qhost`), gibt es nichts zu vergessen, und die Einstellung gilt nicht. Sie steht als `sudo_forget_minutes` in `~/.qatlas/qhost/tui.yaml`, und eine ältere Version von Qatlas Host ignoriert den Schlüssel.

Lässt sich ein Wert nicht speichern, etwa weil dieses Gerät keinen Ort für die Voreinstellungen hat, steht der Grund unter dem Feld und der vorige Wert gilt weiter.
