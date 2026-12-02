---
title: Einen Vorschlag freigeben
keywords: [freigeben, bestätigen, sudo, Host-Schlüssel, Engine]
---
# Einen Vorschlag freigeben

Diese Frage beginnt mit der Begründung des Einreichers, wenn es eine gibt, und will wissen, ob du den Vorschlag freigibst und die darunter gezeigten Änderungen anwendest.

- {yes} bestätigt den Schritt.
- {no} bricht ab und ändert nichts.
- {up} und {down} scrollen die Details.

Die Freigabe eines Stack-Ordners kann zuvor mehrere Schritte haben: eine Frage zum Fortfahren nach der Prüfung, die Engine, wenn der Host mehr als eine hat, und ob du dem Host-Schlüssel des Servers traust. Jeder Schritt nennt, was folgt, und lässt sich abbrechen.
Hat sich der Stand während deiner Entscheidung geändert, sagt eine Meldung, dass nichts angewendet wurde. Bleibt die Arbeitskopie der Stacks 20 Sekunden belegt oder hat der Stack nicht committete Änderungen, bleibt der Vorschlag mit dem Grund als Hinweis offen, und du kannst ihn später erneut freigeben.
Ohne Root wird der Befehl gezeigt, der über sudo läuft, und das sudo-Passwort wird gefragt.

Details: `qhost help proposals`, `man qhost-proposal-approve`.
