---
title: "10. Qatlas Host mit seinem Vault"
keywords: [qhost, Vault, Passphrase, Wiederherstellungsschlüssel, Host-Dienst]
---
# 10. Qatlas Host mit seinem Vault

Holt Kanäle, Zugangsdaten, Zeitplan und Einstellungen von Qatlas Host zurück. Ist der Vault angehakt, fragt ein Formular nach seiner alten Passphrase oder seinem Wiederherstellungsschlüssel. Eine falsche Eingabe ändert nichts: Versuche es erneut.

Der Host-Dienst stoppt kurz und startet mit dem alten Zustand. Qatlas Host wartet auf ihn und verbindet sich von selbst neu. Schlägt etwas fehl, kommt der Zustand von vor dem Schritt zurück.

Backup-Ziele dieses Servers bleiben. Berechtigungen für Agenten kommen nie zurück, du erteilst sie neu. Auf der Kommandozeile: `sudo qhost backup restore-qhost`.
