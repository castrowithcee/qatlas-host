---
title: Netz eines Stacks
keywords: [Netz, Proxy, Beitritt, Reverse-Proxy, Compose-Datei, Rollout]
---
# Netz eines Stacks

Ein Stack kann seine Dienste einem eigenen Netz beitreten lassen, das er mit dem Reverse-Proxy und mit keinem anderen Stack teilt. Das Feld Netz in den Stack-Details zeigt, wo der Beitritt gehalten wird: gar nicht, in der Datei von Qatlas Host oder in der Compose-Datei des Stacks. Bei einer Datei zeigt es auch die Dienste, den Pfad und die Zeilen, die den Beitritt stattdessen in der Compose-Datei halten. Ein Dienst der Datei, der fehlt oder nicht mehr beitreten kann, zeigt seinen Grund als Problem, und sein Beitritt bewirkt dann nichts, während die anderen weiter beitreten. Warnungen der Prüfung und des Doctors zum Netz stehen bei den anderen Befunden des Stacks.

- {netjoin} öffnet die Liste der Dienste des Stacks, und die Wahl eines Dienstes öffnet seine Frage. Ein Dienst, der nicht beitreten kann, etwa mit Netzwerkmodus host, steht mit seinem Grund in der Liste und wird bei der Wahl abgewiesen. {yes} lässt ihn beitreten, {no} oder {enter} bricht ab. Die Beitritte anderer Dienste bleiben, so können mehrere Dienste ihre eigenen Domains beantworten.
- {netleave} fragt zuerst, und treten mehrere Dienste bei, fragt eine Liste, welcher oder alle. {yes} beendet alle Beitritte sofort: Die laufenden Container werden vom Netz getrennt, und das Netz wird entfernt. Bei einem Dienst endet nur dessen Beitritt mit dem nächsten Rollout, und das Netz bleibt für die anderen. Die Frage nennt die Routen, die dann nicht mehr antworten. Das Ergebnis zeigt die Zeilen für die Compose-Datei und jeden Container, der das Netz behält, mit dem Grund.
- {netadopt} hält den Beitritt der Compose-Datei zusätzlich als Datei von Qatlas Host. Treten mehrere Dienste bei, fragt eine Liste, welcher. Die Compose-Datei wird nicht geändert.

Ein Beitritt wirkt mit dem nächsten Rollout des Stacks, und eine Frage bietet dann an, den Stack jetzt auszurollen, mit {yes}. Die Tasten erscheinen nur dort, wo sie wirken: {netjoin} ohne Beitritt oder bei einer Datei, {netleave} bei einer Datei, {netadopt} bei einem Beitritt der Compose-Datei.

Details: `qhost help stack-network`.
