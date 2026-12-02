---
title: Adresse des Repositorys
keywords: [Adresse, SSH, Repository]
---
# Adresse des Repositorys

Das Formular fragt nach der SSH-Adresse des Repositorys, als user@host:pfad oder ssh://[user@]host[:port]/pfad. Es kommt vom Hinzufügen eines Ordners, der fehlt oder leer ist, oder eines Ordners mit Dateien, der mit {withremote} einem Remote beitritt.

- {save} übernimmt die Adresse und liest den Host-Schlüssel.
- {back} verwirft das Formular, nach einer Frage.
- {next} und {prev} wechseln zwischen den Feldern.

Die Adresse darf nicht leer sein und keine Leerzeichen enthalten. Nur der Dienst weiß, welche Adressen er annimmt, und nennt den Grund, wenn er eine ablehnt.
Speichern legt nichts ab. Danach folgt die Frage, ob dem Host-Schlüssel zu trauen ist.

Details: `qhost help repository`
