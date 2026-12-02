---
title: Unklare Dateien wählen
keywords: [unklare Dateien, Secrets, wählen]
---
# Unklare Dateien wählen

Ein Ordner mit Dateien erhält einen ersten Commit der Dateien, die seine Stacks brauchen. Unklare Dateien, die ein Stack beschreibbar einbindet oder als Secrets-Datei nennt, bleiben draußen, solange du sie nicht wählst, weil Daten oder ein Geheimnis darin sein können. Auch eine Datei, auf die kein Stack verweist, etwa eine README, lässt sich wählen. Das Formular listet jede mit ihrem Grund.

- {toggle} hakt die Datei unter dem Cursor an oder ab. Angehakte Dateien kommen in den ersten Commit.
- {up} und {down} wechseln zwischen den Dateien.
- {save} übernimmt die Wahl.
- {back} verwirft das Formular, nach einer Frage.

Speichern plant den Ordner mit deiner Wahl neu, und die Fragen zeigen dann die neue Liste. Eine gewählte Datei mit geheimem Inhalt wird vor jedem Push trotzdem geprüft.

Details: `qhost help sources`
