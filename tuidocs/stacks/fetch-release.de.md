---
title: Ordner abrufen oder lösen
keywords: [abrufen, lösen, Stack-Ordner]
---
# Ordner abrufen oder lösen

Zwei Fragen zum markierten Stack-Ordner teilen sich diese Seite.

- Abrufen aktualisiert den Remote-Tracking-Branch vom Remote und sagt, ob der Ordner aktuell ist oder das Remote neuere Commits hat. Die Arbeitskopie bleibt, wie sie ist. Ein lokaler Ordner hat kein Remote, {fetch} sagt dir nur das.
- Lösen hindert Qatlas Host daran, aus dem Ordner auszurollen. Nichts wird gelöscht, und kein Container wird gestoppt.
- {yes} führt es aus. Ohne root fragt es zuerst nach dem sudo-Passwort.
- {no} bricht ab. {enter} nimmt die markierte Antwort, nämlich Abbrechen.

Details: `qhost help sources`, `man qhost-source-remove`.
