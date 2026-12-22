---
title: "8. Dateien der Konten und Dienste"
keywords: [Dateien, home, srv, opt, Besitzer]
---
# 8. Dateien der Konten und Dienste

Jeder Ordner von /home, /srv, /opt und /usr/local ist ein Eintrag. Ein Ordner, der schon hier ist, bekommt nur, was darin fehlt, und keine Datei wird ersetzt. Die Besitzer richten sich nach den Konten dieses Servers.

Die Dateien von /root sind nicht angehakt, weil sie Zugang zu anderen Servern enthalten können. Daten von Docker und den Stacks kommen mit den Stacks.

Auf der Kommandozeile: `sudo qhost backup restore-data`.
