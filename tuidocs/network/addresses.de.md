---
title: Adressen
keywords: [Netzwerk, Adressen, Schnittstellen, IP, IPv4, IPv6, Routen, öffentliche Adresse, Domain, DNS, A-Eintrag, AAAA, Zertifikat, Ablauf, TLS, NAT]
---
# Adressen

Die Seite Adressen zeigt, wie dieser Host im Netz aussieht und ob seine Domains dafür eingerichtet sind. Sie liest und prüft nur. Qatlas Host ändert keine Netzwerkeinstellung und setzt keinen DNS-Eintrag. Lesen braucht kein root, und die Seite liest mit {reload} neu.

## Was sie zeigt

- **Schnittstellen und Adressen**: jede Schnittstelle des Hosts mit ihren IPv4- und IPv6-Adressen. Die virtuellen Enden von Containern fehlen.
- **Routen**: wohin der Host Verkehr schickt, mit dem Gateway für alles andere.
- **Öffentliche Adresse**: die Adresse, die die Außenwelt sieht. Sie wird nur abgefragt, wenn du das einschaltest, siehe unten.
- **Domains**: die Domains deiner Routen (Software > Routen) und die, die du von Hand eingetragen hast. Zu jeder zeigt die Liste, ob ihr DNS-Eintrag auf diesen Host zeigt und bis wann ihr Zertifikat gilt.

## Wie eine Domain geprüft wird

Qatlas Host fragt die A- und AAAA-Einträge der Domain über das DNS dieses Hosts ab. Der Eintrag **zeigt hierher**, wenn eine seiner Adressen eine Adresse einer Schnittstelle dieses Hosts oder die öffentliche Adresse ist. **zeigt woandershin** heißt, es gibt Einträge, aber keinen dieses Hosts, **kein Eintrag** heißt, die Domain hat keinen, und **Abfrage gescheitert** heißt, das DNS hat nicht geantwortet.

Für das Zertifikat öffnet Qatlas Host eine TLS-Verbindung zu Port 443 dieses Hosts, fragt nach der Domain und liest das gelieferte Zertifikat. Es vertraut ihm nicht, ein abgelaufenes oder für einen anderen Namen ausgestelltes Zertifikat erscheint also als solches, statt die Verbindung scheitern zu lassen: **gültig bis** ein Datum, **abgelaufen am** ein Datum, **für einen anderen Namen** oder **keines geliefert**. Über den Handshake hinaus wird nichts gesendet. Beide Prüfungen laufen bei jedem Lesen und fragen dein eigenes DNS und deinen eigenen Proxy.

Eine Domain, bei der etwas nicht stimmt, steht in der Übersicht: ein Eintrag, der woandershin zeigt oder fehlt, ein abgelaufenes Zertifikat, eines, das innerhalb von 14 Tagen endet oder für einen anderen Namen gilt, oder ein nicht geliefertes Zertifikat bei einer Domain, die hierher zeigt.

## Domains von Hand

{new} trägt eine Domain ein, die keine Route ist, zum Beispiel eine, die ein Proxy außerhalb von Qatlas Host bedient. Sie wird nach einer Frage mit sudo in `/etc/qhost/network.json` geschrieben. {delete} entfernt die markierte Domain wieder. Entfernen lässt sich nur eine von Hand eingetragene Domain, denn eine Route bleibt geprüft, solange es sie gibt. Das Journal kann beides zurücknehmen.

## Die öffentliche Adresse

Die Abfrage ist aus, bis du sie mit {edit} einschaltest, denn sie ist eine Anfrage an einen Dienst außerhalb dieses Hosts. Eingeschaltet fragt jedes Lesen einen Dienst, `https://api.ipify.org`, wenn du auf der Kommandozeile keinen anderen gewählt hast, der die Adresse nennt, die er sieht. Dieser Dienst erfährt damit die Adresse dieses Hosts und dass dort ein Programm gefragt hat. Die Frage nennt den Dienst, bevor du bestätigst. {edit} schaltet sie wieder aus. Hinter einem Router mit NAT macht die öffentliche Adresse die DNS-Prüfung erst richtig, denn die Schnittstellen tragen dort nur private Adressen.

Dasselbe auf der Kommandozeile: `qhost network show`, `network domain add|remove` und `network public on|off`, siehe `qhost help network-show`.

{menu} und ein Name führen in einen anderen Bereich und {quit} beendet.
