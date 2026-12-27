---
title: "7. Konten und Gruppen"
keywords: [Konten, Gruppen, uid, SSH-Schlüssel, Passwort]
---
# 7. Konten und Gruppen

Qatlas Host gleicht Konten über ihren Namen ab. Ein fehlendes kommt mit Passwort, Gruppen und Shell und mit seiner alten Nummer, wenn sie frei ist. root und der Admin der Ersteinrichtung bleiben, wie sie sind.

Alte SSH-Schlüssel sind nicht angehakt: Wer einen hat, könnte sich anmelden. Hake sie nur an, wenn du weißt, wem sie gehören.

Qatlas Host merkt sich, welche alte Nummer zu welcher neuen gehört, damit die Dateien des nächsten Schritts den richtigen Besitzer bekommen. Auf der Kommandozeile: `sudo qhost backup restore-accounts`.
