---
title: Netzwerk
keywords: [Netzwerk, Tailscale, Headscale, VPN, Anmeldung, Auth-Key, Freigabe, Adresse]
---
# Netzwerk

Zeigt, wie es Tailscale auf diesem Host geht. Der Bereich erscheint nur, wenn der Tailscale-Client installiert ist, und er liest nur: Er ändert und startet nichts. Er liest den Client so, wie `tailscale status` es für jeden Benutzer tut, braucht also kein Root, und liest alle paar Sekunden und mit {reload} neu.

Das Feld nennt den Zustand und sagt in einem Satz, was er bedeutet und was zu tun ist:

- **verbunden**: Der Host gehört zu seinem Netz. Name, Netz und Adressen werden gezeigt.
- **nicht angemeldet**: Der Client läuft, aber der Host ist keinem Netz beigetreten. Melde ihn mit `sudo qhost software configure tailscale --secrets-stdin` und einem Auth-Key vom Admin des Netzes an. Für einen eigenen Verwaltungsserver, etwa Headscale, setze zuerst dessen Adresse als Einstellung `login-server`.
- **wartet auf Freigabe**: Der Host hat sich angemeldet, aber der Admin des Netzes muss ihn freigeben.
- **läuft nicht**: Der Hintergrunddienst `tailscaled` läuft nicht.
- **ausgeschaltet**: Der Client wurde mit `tailscale down` ausgeschaltet.
- **startet**: Der Client ist noch nicht verbunden.
- **unbekannter Zustand**: Der Client meldet einen Zustand, den diese qhost-Version nicht kennt.

Der Auth-Key wird hier nie angezeigt. Lässt sich der Zustand einen Moment nicht lesen, behält die Seite die letzten Werte und sagt das.

{menu} wechselt den Bereich, {quit} beendet.

Einzelheiten: `qhost help software`.
