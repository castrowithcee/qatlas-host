---
title: Gesperrten Port freigeben
keywords: [Port freigeben, gesperrter Port, Firewall, Container, Grund]
---
# Gesperrten Port freigeben

Die Firewall entscheidet auch über die Ports, die Container veröffentlichen. Ein Port, den der Stack veröffentlicht, bleibt für das Internet zu, bis die Firewall ihn durchlässt. Darum listet ihn das Detail unter Ports, die die Firewall sperrt. Von außen ist nichts erreichbar, bis du ihn freigibst. Ein Port, den die Compose-Dateien an eine Loopback-Adresse binden, wird nicht gelistet, denn er ist von außen ohnehin nicht erreichbar.

- {next} und {prev} wechseln zwischen den Feldern.
- Port: einer der gesperrten Ports des Stacks, immer tcp.
- Grund: Pflicht, eine Zeile, wird mit der Regel gespeichert, so sieht jeder, der die Firewall später liest, warum der Port offen ist.
- {save} prüft den Grund und öffnet eine Frage mit den genauen Befehlen. {yes} führt sie mit sudo aus, danach erreicht jeder im Internet den Port. {no} oder {enter} bricht ab.
- {back} verwirft das Formular.

Die Änderung geht ins Journal und lässt sich rückgängig machen. Die Liste verschwindet, sobald der Port offen ist.

Details: `qhost help host-admin`.
