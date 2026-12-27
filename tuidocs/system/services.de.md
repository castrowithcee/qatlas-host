---
title: Dienste
keywords: [Dienste, systemd, starten, stoppen, neu starten, Hochfahren, Log, Journal, sudo]
---
# Dienste

Ein Dienst ist ein Programm, das der Host im Hintergrund laufen lässt, etwa der Webserver oder SSH. Die Liste zeigt jeden Dienst des Hosts mit seinem Zustand und ob er beim Hochfahren startet. Fehlgeschlagene stehen zuerst, dann laufende, dann gestoppte, je nach Name.

- {up} und {down} markieren einen Dienst, {search} filtert die Liste. {back} hebt den Filter auf.
- {enter} öffnet den Dienst: seine Beschreibung, seit wann er in seinem Zustand ist und die letzten Zeilen seines Logs.
- {servicestart}, {servicestop} und {servicerestart} starten, stoppen und starten den markierten Dienst neu. {serviceenable} und {servicedisable} schalten ein und aus, dass er beim Hochfahren startet. Gezeigt werden nur die Tasten, die für den Dienst sinnvoll sind.
- {reload} liest die Liste und den geöffneten Dienst neu.

Jede Änderung fragt zuerst. Die Frage zeigt den genauen Befehl, und {yes} führt ihn mit sudo aus: Die Oberfläche startet `sudo qhost host apply`, das `systemctl` ausführt und die Änderung ins Journal schreibt, sodass die Seite Änderungen sie zurücknehmen kann. Ein Neustart lässt sich nicht zurücknehmen.
Bei SSH und Docker nennt die Frage zusätzlich, was folgt, etwa dass du vom Host getrennt wirst oder alle Container stoppen.

Das Log stammt aus dem Journal. Ohne root oder die Gruppe adm oder systemd-journal fragt die Oberfläche, ob sie es mit `sudo qhost host service` lesen darf. Sagst du nein, bleibt das Log ungelesen, und die Seite sagt es.

Die Dienste von Qatlas Host selbst stehen in der Liste und sind als von Qatlas Host verwaltet markiert. Sie haben hier keine Aktionen, denn Qatlas Host verwaltet sie über `qhost doctor` und `qhost update`.

Details: `qhost help host-admin`, `qhost host services --help`.
