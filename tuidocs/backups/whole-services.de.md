---
title: "9. Aufträge, eigene Units und Systemwerte"
keywords: [cron, systemd, Units, sudo, Hostname, WireGuard, sysctl]
---
# 9. Aufträge, eigene Units und Systemwerte

Holt Cron-Jobs, Kernelwerte, Zeitzone, eigene Zeilen von /etc/hosts und deine eigenen systemd-Units zurück. Eine Unit, deren Programm, Datei oder Konto fehlt, bleibt aus und wird genannt. Hole deshalb zuerst die Dateien.

Nicht angehakt sind Regeln für sudo, WireGuard, der Hostname und geänderte Einstellungen von Paketdiensten: Sie geben Rechte, brauchen einen ausgeschalteten alten Server oder können einen Dienst anhalten.

Auf der Kommandozeile: `sudo qhost backup restore-services`.
