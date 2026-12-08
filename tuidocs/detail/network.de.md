---
title: Netz eines Stacks
keywords: [Netz, Proxy, Beitritt, Reverse-Proxy, Compose-Datei, Rollout]
---
# Netz eines Stacks

Ein Stack kann einen seiner Dienste einem eigenen Netz beitreten lassen, das er mit dem Reverse-Proxy und mit keinem anderen Stack teilt. Das Feld Netz in den Stack-Details zeigt, wo der Beitritt gehalten wird: gar nicht, in der Datei von qhost oder in der Compose-Datei des Stacks. Bei einer Datei zeigt es auch den Dienst, den Pfad und die Zeilen, die den Beitritt stattdessen in der Compose-Datei halten. Eine Datei, deren Dienst fehlt oder nicht mehr beitreten kann, zeigt ihren Grund als Problem, und der Beitritt bewirkt dann nichts. Warnungen der Prüfung und des Doctors zum Netz stehen bei den anderen Befunden des Stacks.

- {netjoin} öffnet die Liste der Dienste des Stacks, und die Wahl eines Dienstes öffnet seine Frage. Ein Dienst, der nicht beitreten kann, etwa mit Netzwerkmodus host, steht mit seinem Grund in der Liste und wird bei der Wahl abgewiesen. {yes} lässt ihn beitreten, {no} oder {enter} bricht ab. Ein Beitritt eines anderen Dienstes wird ersetzt.
- {netleave} fragt zuerst. {yes} beendet den Beitritt sofort: Die laufenden Container werden vom Netz getrennt, und das Netz wird entfernt. Das Ergebnis zeigt die Zeilen für die Compose-Datei und jeden Container, der das Netz behält, mit dem Grund.
- {netadopt} hält den Beitritt der Compose-Datei zusätzlich als Datei von qhost. Treten mehrere Dienste bei, fragt eine Liste, welcher. Die Compose-Datei wird nicht geändert.

Ein Beitritt wirkt mit dem nächsten Rollout des Stacks, und eine Frage bietet dann an, den Stack jetzt auszurollen, mit {yes}. Die Tasten erscheinen nur dort, wo sie wirken: {netjoin} ohne Beitritt oder bei einer Datei, {netleave} bei einer Datei, {netadopt} bei einem Beitritt der Compose-Datei.

Details: `qhost help stack-network`.
