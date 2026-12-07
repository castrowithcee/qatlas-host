---
title: Allgemein
keywords: [Allgemein, neue Versionen, Update-Prüfung, Auslastungszeile, Fußzeile, Design, Sprache, Maus, Symbole, Editor, Navigation, Freie Vorschläge, Verlauf der Auslastung, Aufbewahrung, sudo, Passwort]
---
# Allgemein

Dieser Reiter ist ein Formular mit den Voreinstellungen dieser Oberfläche: Design, Startbereich, Sprache, Maus, Symbole, Navigation, Editor, Auslastungszeile, Fußzeile, Auf neue Versionen prüfen und sudo vergessen nach. Freie Vorschläge und Verlauf der Auslastung erscheinen ebenfalls, sobald der Host-Dienst geantwortet hat.

- {next} und {prev} wechseln zwischen den Feldern.
- {left} und {right} wählen einen Wert in einem Feld mit Auswahl. Textfelder nehmen Eingaben.
- {save} speichert die Werte. Sie gelten sofort, außer dem Startbereich, der ab dem nächsten Start gilt.
- {back} verwirft die Änderungen und führt zur Reiterzeile zurück. Bei ungespeicherten Änderungen fragt es vorher, und {yes} wirft sie weg.

Auslastungszeile zeigt oder blendet die Zeile unter dem Kopf mit CPU, RAM, Swap, der vollsten Platte, GPU und Netzwerk aus, alle zwei Sekunden gemessen, und misst nichts, solange sie aus ist. Werte ab 80 % sind als Warnung markiert, ab 95 % als Fehler. Fußzeile stellt eine oder zwei Zeilen für die Tastenhinweise ein. Mit zwei Zeilen weichen Hinweise später. Auf neue Versionen prüfen (standardmäßig an) lässt die Oberfläche beim Start und danach höchstens einmal am Tag bei GitHub nach einem neueren stabilen Release fragen und zeigt es im Kopf an; `QHOST_NO_UPDATE_CHECK=1` schaltet die Prüfung ab, was das Formular auch sagt.

sudo vergessen nach (standardmäßig 5 Minuten) ist die Zeit ohne Tasten- oder Mauseingabe, nach der qhost `sudo -k` aufruft, und es ruft es auch beim Beenden von qhost auf, ebenso bei einem Beenden-Signal. `sudo` merkt sich das Passwort eine Weile, für jeden Befehl in diesem Terminal. Vergessen heißt: Die nächste Aktion mit root fragt wie gewohnt wieder nach dem Passwort, und auf dem Bildschirm erscheint nichts Neues. Andere Terminals behalten, was sie sich gemerkt haben. Läuft qhost selbst mit root (`sudo qhost`), gibt es nichts zu vergessen, und die Einstellung gilt nicht. Sie steht als `sudo_forget_minutes` in `~/.qatlas/qhost/tui.yaml`, und ein älteres qhost ignoriert den Schlüssel.

Hat dieses Gerät keinen Ort für die Voreinstellungen, sagt das Formular es und speichert nichts.
Freie Vorschläge lässt Agenten Befehle vorschlagen, die qhost nicht prüft und nicht rückgängig machen kann. Speichern mit geändertem Wert fragt nach und läuft mit sudo: {yes} schaltet um, {no} lässt es, wie es war.
Verlauf der Auslastung schaltet die Aufzeichnung der Host-Last an oder aus und legt fest, wie lange Rohwerte, Minuten und Stunden behalten werden, jede gröbere Stufe mindestens so lange wie die feinere. Speichern einer Änderung fragt nach und läuft mit sudo, nach Freie Vorschläge, wenn sich beide ändern.

Details: `qhost help proposals`, `man qhost-proposal-commands`, `man qhost-host-usage-history-settings`.
