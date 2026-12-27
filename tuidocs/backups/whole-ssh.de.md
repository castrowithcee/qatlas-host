---
title: "14. SSH-Schlüssel und SSH-Einstellungen"
keywords: [SSH, Host-Schlüssel, Fingerabdruck, bestätigen, Frist]
---
# 14. SSH-Schlüssel und SSH-Einstellungen

Übernimmt die SSH-Schlüssel des alten Servers, damit Rechner, die ihn kennen, nicht warnen. Das ist nur sicher, wenn der alte Server endgültig aus ist und nie jemand Fremdes Zugang hatte. Sonst hake sie ab. Rechner, die den jetzigen Schlüssel dieses Servers schon kennen, warnen einmal.

Von den Einstellungen kommen nur harmlose. Die Härtung und der Port dieses Servers bleiben.

Die Änderung hat eine Frist von 10 Minuten. Lass diese Sitzung offen, melde dich in einem zweiten Terminal neu über SSH an, starte dort Qatlas Host, öffne diese Seite und bestätige mit {enter}. Ohne das kommen die jetzigen Schlüssel und Einstellungen von selbst zurück. Danach sind die ersetzten Schlüssel gelöscht.

Auf der Kommandozeile: `sudo qhost backup restore-ssh`, dann `sudo qhost host confirm`.
