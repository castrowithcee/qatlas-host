---
title: Einrichtung aus einer Datei
keywords: [Einrichtungsdatei, Profil, Ersteinrichtung, einfügen, Passwort, sudo qhost setup --file, offene Punkte]
---
# Einrichtung aus einer Datei

Statt jeden Schritt der Ersteinrichtung einzeln zu beantworten, fügst du mit {fsfile} auf der Seite Ersteinrichtung eine Einrichtungsdatei ein oder startest `sudo qhost setup --file <Datei>`. Schreib die Datei vorher auf deinem eigenen Rechner: `qhost profile template` gibt eine zum Ausfüllen aus, `qhost help profiles` beschreibt sie.

Qatlas Host prüft die Datei gegen den Host und zeigt eine Übersicht: je Eintrag, ob er läuft, schon erledigt ist, nicht passt (mit Grund), nicht Teil der Einrichtung ist (mit dem Ort, wo es geht) oder übersprungen wird, danach jede Änderung in ihrer Reihenfolge mit den genauen Befehlen. Vor deiner Bestätigung läuft nichts. Eine Bestätigung führt alle Änderungen, die in dieser Anmeldung gehen, nacheinander als Aktionen von `qhost host apply` aus. Schlägt eine fehl, stoppt der Rest, und die Seite zeigt den Host, wie er ist.

- **Passwort:** Ein Passwort aus der Datei wird für den neuen Administrator gesetzt und nirgends gespeichert. Die Übersicht erinnert daran, dass es im Klartext in deiner lokalen Datei steht. Fehlt es, fragt Qatlas Host danach. Lässt du beide Felder leer, erzeugt es ein zufälliges, das die Übersicht einmal zeigt.
- **Neue Anmeldungen:** Der Test des Administrators, ein neuer SSH-Port und die Firewall brauchen je eine neue Anmeldung. Der Lauf stoppt dort, und die Seite sagt, was zu tun ist. In der neuen Anmeldung bestätigst du Port oder Firewall wie gewohnt und gibst die Datei danach erneut mit `--file` an oder fügst sie ein. Jedes Mal wird die Datei erneut geprüft und gezeigt und braucht ihre eigene Bestätigung.
- **Was offen bleibt:** Danach listet die Seite, was die Datei offen gelassen hat, mit dem Ort in Qatlas Host, wo du es erledigst.

Die Datei wird nur in den Speicher gelesen, nirgends geschrieben und überschrieben, sobald sie geprüft ist.
