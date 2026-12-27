---
title: "13. Offene Ports der Firewall"
keywords: [Firewall, Ports, bestätigen, Frist]
---
# 13. Offene Ports der Firewall

Öffnet mit der Firewall dieses Servers die Ports, die auf dem alten für alle offen waren. Nichts wird geschlossen, und der Weg zu SSH ändert sich nie.

Die Änderung hat eine Frist von 10 Minuten. Die Seite zeigt danach, bis wann sie zurückgenommen wird. So behältst du sie:

1. Lass diese Sitzung offen.
2. Melde dich in einem zweiten Terminal neu über SSH an.
3. Starte dort Qatlas Host und öffne diese Seite. Sie steht an diesem Schritt.
4. {enter} bestätigt.

Ohne das wird alles von selbst zurückgenommen, auch wenn deine Sitzung endet. Auf der Kommandozeile: `sudo qhost backup restore-firewall`, dann `sudo qhost host confirm`.
