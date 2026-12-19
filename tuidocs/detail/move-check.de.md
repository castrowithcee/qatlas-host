---
title: Umzugsprüfung eines Stacks
keywords: [Umzug, Umzugsprüfung, Export, Import, anderer Host, Sperren, Warnungen, Routen, Ports, Images]
---
# Umzugsprüfung eines Stacks

{movecheck} zeigt, was der Umzug des Stacks auf einen anderen Host mitnehmen würde und was ihn aufhält. Das liest nur: Nichts wird geändert, kopiert oder gestartet. Bei einem Stack einer rootless Engine nennt das Blatt zuerst die Engine: Dieser Stack geht nur in eine rootless Engine des anderen Hosts. Das Blatt öffnet sich sofort und füllt sich, sobald die Prüfung fertig ist. Mit den Pfeiltasten blätterst du, und {no} oder {enter} schließt es.

Das Blatt beginnt mit dem Urteil:

- **Export auf einen anderen Host** ist möglich, gesperrt oder noch unklar.
- **Import in eine bestehende Quelle** ist möglich, nur als eigene Quelle möglich, gesperrt oder noch unklar.

Noch unklar heißt, dass ein Teil, in dem sich eine Sperre verbergen kann, nicht geprüft werden konnte. Kläre zuerst die Teile am Ende der Liste und prüfe dann erneut.

Unter dem Urteil stehen:

- **Sperren** halten den Umzug auf. Jede sagt, warum, was zu tun ist und welche Namen sie betrifft. Eine Sperre, die nur den Import in eine bestehende Quelle aufhält, lässt den Import als eigene Quelle offen.
- **Warnungen** halten den Umzug nicht auf, nennen aber, was auf diesem Host zurückbleibt, etwa Webhooks, Freigaben, Anmeldungen bei Registries oder externe Netze und Volumes. Ein Systempfad wie der Docker-Socket oder die Zeitzone des Hosts (/var/run/docker.sock, /run/docker.sock, /etc/localtime, /etc/timezone sowie /proc, /sys und /dev mit allem darunter) warnt nur: Er zieht nicht mit um, und der andere Host muss ihn haben. Jeder andere Ordner außerhalb des Stack-Ordners sperrt.
- **Routen**, **Ports** und **Images** sind das, was mitgeht. Ein Port zeigt, ob die Firewall jedem den Zugriff erlaubt, und ihren Grund dafür. Ein Image zeigt seine Architektur, die zum anderen Host passen muss.
- **Konnte nicht geprüft werden** nennt jeden Teil, der sich nicht lesen ließ, mit dem Grund.

Eine fehlgeschlagene Prüfung zeigt ihren Fehler im Blatt. Ein Dienst, der die Prüfung noch nicht kennt, sagt das.

Details: `man qhost-stack-move-check`.
