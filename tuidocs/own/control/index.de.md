---
title: Deine eigene Leitstelle
keywords: [Leitstelle, eigener Rechner, zentral, Server, SSH, Passphrase, Wiederherstellungsschlüssel, Tresor, entsperren, sperren, vergessen]
---
# Deine eigene Leitstelle

Eine Leitstelle zeigt deine Hosts in einer Liste und sendet ihnen Vorschläge. Es gibt zwei Orte dafür.

**Eine zentrale Leitstelle auf einem Server** ist für die meisten die beste Wahl. qhost läuft dort durchgehend, und du öffnest es von jedem Gerät aus über SSH: Melde dich am Server an und starte qhost. Jedes Gerät zeigt dieselben Hosts, jeder Host wird nur einmal gekoppelt, und mit einem Laptop geht nichts verloren.

**Eine eigene Leitstelle auf diesem Rechner** passt, wenn du keinen solchen Server hast oder nur diesen einen Rechner nutzt. Das folgt daraus:

- Sie ist von jeder anderen Leitstelle getrennt. Ein zweites Gerät braucht eine eigene, und jeder Host lässt jede von ihnen einzeln zu. {ctldevice} bringt die Hosts dorthin.
- Sie fragt deine Hosts nur ab, solange qhost offen und entsperrt ist. Im Hintergrund läuft nichts, es achtet also niemand auf die Hosts, solange sie geschlossen ist.
- Sie läuft als dein Benutzer, ohne root. Sie ändert diesen Rechner nie.
- Ihre Schlüssel, ihre Hosts und die verwahrten Backup-Schlüssel liegen in einem Tresor in deinem Home-Ordner. Ohne die Passphrase und ohne den Wiederherstellungsschlüssel öffnet ihn niemand, auch du nicht.
- Geht dieser Rechner verloren, entferne die Leitstelle auf jedem Host unter Host > Leitstellen.

## Einrichten und entsperren

"Leitstelle für diesen Nutzer anlegen" fragt zweimal nach einer neuen Passphrase. Danach erscheint der Wiederherstellungsschlüssel, nur dieses eine Mal. Bewahre ihn getrennt von diesem Rechner auf, etwa in einem Passwortmanager.

Bei jedem späteren Start fragt qhost nach der Passphrase. {lock} sperrt die Leitstelle wieder: Ihre Schlüssel und alles, was sie von den Hosts gelesen hat, verlassen den Speicher, und kein Host wird mehr abgefragt. Dieselbe Taste fragt wieder nach der Passphrase. Auch das Beenden sperrt sie.

{passphrase} ändert die Passphrase, solange sie entsperrt ist. Hast du sie vergessen, setzt "Vergessene Passphrase zurücksetzen" mit dem Wiederherstellungsschlüssel eine neue.
