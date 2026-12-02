---
title: Allgemein
keywords: [Allgemein, Design, Sprache, Maus, Symbole, Editor, Navigation, Freie Vorschläge]
---
# Allgemein

Dieser Reiter ist ein Formular mit den Voreinstellungen dieser Oberfläche: Design, Startbereich, Sprache, Maus, Symbole, Navigation und Editor. Freie Vorschläge erscheint ebenfalls, sobald der Host-Dienst geantwortet hat.

- {next} und {prev} wechseln zwischen den Feldern.
- {left} und {right} wählen einen Wert in einem Feld mit Auswahl. Textfelder nehmen Eingaben.
- {save} speichert die Werte. Sie gelten sofort, außer dem Startbereich, der ab dem nächsten Start gilt.
- {back} verwirft die Änderungen und führt zur Reiterzeile zurück. Bei ungespeicherten Änderungen fragt es vorher, und {yes} wirft sie weg.

Hat dieses Gerät keinen Ort für die Voreinstellungen, sagt das Formular es und speichert nichts.
Freie Vorschläge lässt Agenten Befehle vorschlagen, die qhost nicht prüft und nicht rückgängig machen kann. Speichern mit geändertem Wert fragt nach und läuft mit sudo: {yes} schaltet um, {no} lässt es, wie es war.

Details: `qhost help proposals`, `man qhost-proposal-commands`.
