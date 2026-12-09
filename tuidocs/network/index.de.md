---
title: Netzwerk
keywords: [Netzwerk, Tailscale, NetBird, Headscale, VPN, Setup-Key, Verwaltungsserver, Anmeldung, Auth-Key, Freigabe, Adresse]
---
# Netzwerk

Zeigt, wie es Tailscale und NetBird auf diesem Host geht, je ein Feld. Der Bereich erscheint, sobald eines von beiden da ist, und er liest nur: Er ändert und startet nichts. Tailscale liest er so, wie `tailscale status` es für jeden Benutzer tut, braucht also kein Root, und liest alle paar Sekunden und mit {reload} neu.

## Tailscale

Das Feld nennt den Zustand und sagt in einem Satz, was er bedeutet und was zu tun ist:

- **verbunden**: Der Host gehört zu seinem Netz. Name, Netz und Adressen werden gezeigt.
- **nicht angemeldet**: Der Client läuft, aber der Host ist keinem Netz beigetreten. Melde ihn mit `sudo qhost software configure tailscale --secrets-stdin` und einem Auth-Key vom Admin des Netzes an. Für einen eigenen Verwaltungsserver, etwa Headscale, setze zuerst dessen Adresse als Einstellung `login-server`.
- **wartet auf Freigabe**: Der Host hat sich angemeldet, aber der Admin des Netzes muss ihn freigeben.
- **läuft nicht**: Der Hintergrunddienst `tailscaled` läuft nicht.
- **ausgeschaltet**: Der Client wurde mit `tailscale down` ausgeschaltet.
- **startet**: Der Client ist noch nicht verbunden.
- **unbekannter Zustand**: Der Client meldet einen Zustand, den diese qhost-Version nicht kennt.

Der Auth-Key wird hier nie angezeigt.

## NetBird

Das Rezept `netbird` (`sudo qhost software install netbird`) betreibt den NetBird-Client als Container, als Stack des Deployments, im Netz des Hosts, damit andere Hosts und Geräte ihn direkt erreichen. Die Einstellung `management-url` ist die Adresse des Verwaltungsservers: standardmäßig NetBird Cloud oder dein eigener, nur https. Das Image des Clients ist auf eine Version und ihren Digest festgelegt. Zum Lesen braucht NetBird kein Root: Das Feld sieht die Netzwerkschnittstelle `wt0`, die der Client anlegt, und den Stand von qhost. Es zeigt:

- **verbunden**: Der Host hat Adressen im NetBird-Netz. Sie werden mit dem Verwaltungsserver gezeigt.
- **nicht verbunden**: qhost hat den Client eingerichtet, aber der Host hat noch keine Adresse. Vom Host aus sieht qhost nicht, warum. Meist fehlt der Setup-Key oder wurde abgelehnt, der Verwaltungsserver ist nicht erreichbar oder der Container läuft nicht. Gib den Schlüssel mit `sudo qhost software configure netbird --secrets-stdin` und `{"setup-key":"..."}` über die Standardeingabe, und lies das Protokoll des Clients mit `sudo docker logs netbird-netbird-1`.

Der Setup-Key liegt im Tresor und in `secrets.env` des Stacks, das Git nie enthält. Er wird nie angezeigt, protokolliert oder Teil eines Vorschlags.

Ein NetBird, das schon da war, wird so gezeigt, wie es ist, und bleibt unverändert. Das Rezept richtet neben einem verbundenen Client keinen zweiten ein.

Lässt sich ein Zustand einen Moment nicht lesen, behält die Seite die letzten Werte und sagt das.

{menu} wechselt den Bereich, {quit} beendet.

Einzelheiten: `qhost help software`.
