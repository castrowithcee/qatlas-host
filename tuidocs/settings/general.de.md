---
title: Allgemein
keywords: [Allgemein, Design, Sprache, Maus, Symbole, Editor, Navigation, Freie Vorschläge, Verlauf der Auslastung, Aufbewahrung]
---
# Allgemein

Der Reiter Allgemein ist ein Formular mit den Voreinstellungen dieser Oberfläche: Design, Startbereich, Sprache, Maus, Symbole, Navigation und Editor. Freie Vorschläge und der Verlauf der Auslastung erscheinen ebenfalls, sobald der Host-Dienst geantwortet hat.

- {next} und {prev} wechseln zwischen den Feldern.
- {left} und {right} wählen einen Wert in einem Feld mit Auswahl. Textfelder nehmen Eingaben.
- {save} speichert die Werte. Sie gelten sofort, außer dem Startbereich, der ab dem nächsten Start gilt. Hat dieses Gerät keinen Ort für die Voreinstellungen, sagt das Formular es und speichert nichts.
- {back} verwirft die Änderungen und führt zur Reiterzeile zurück. Bei ungespeicherten Änderungen fragt es vorher, und {yes} wirft sie weg.

Freie Vorschläge entscheidet, ob Agenten Befehle vorschlagen dürfen, die qhost nicht prüft und nicht rückgängig machen kann. Nichts läuft, bevor ein Administrator einen Vorschlag ausführt. Speichern mit geändertem Wert fragt nach und läuft mit sudo: {yes} schaltet um, {no} lässt es, wie es war.

Verlauf der Auslastung schaltet den Verlauf der Host-Last an oder aus und legt fest, wie lange Rohwerte, Minuten und Stunden behalten werden. Jede gröbere Stufe hält mindestens so lange wie die feinere. Ausgeschaltet misst der Host-Dienst sofort nicht mehr, und vorhandene Daten bleiben, bis sie älter als ihre Aufbewahrung sind. Eine kürzere Aufbewahrung löscht das Überzählige innerhalb der Stunde. Speichern eines geänderten Werts fragt nach und läuft mit sudo: {yes} übernimmt ihn, {no} lässt ihn, wie er war. Lehnt der Host-Dienst einen Wert ab, erscheint seine Meldung. Ändert sich Freie Vorschläge im selben Speichern, kommt diese Frage zuerst.
