---
title: Übergabe auf der Befehlszeile
keywords: [Übergabe, Umzug, Stack, Leitstelle, start, continue, show, cancel, Quelle, Ziel]
---
# Übergabe auf der Befehlszeile

Die Übergabe eines einzelnen Stacks führt diese Station nur auf der Befehlszeile. Mehrere Stacks ziehen über die Oberfläche um, siehe Stacks umziehen. Beide Hosts brauchen für diese Station die Rolle propose.

- `qhost control handover start <Stack> --from <Host> --to <Host>` lässt das Ziel einen Schlüssel für diesen Umzug machen und schlägt den Export auf der Quelle vor.
- `qhost control handover continue` macht den nächsten Schritt, den die Zustände beider Hosts erlauben: Es reicht das Archiv weiter, schlägt den Import vor und, sobald der Stack auf dem Ziel läuft, das Entfernen auf der Quelle. `--wait` macht weiter, bis eine Freigabe fehlt.
- `qhost control handover show` fragt beide Hosts und sagt, was als Nächstes kommt. `cancel` beendet die Übergabe, zuerst das Ziel, und die Quelle startet den Stack wieder, wenn er vorher lief.

Ein Administrator jedes Hosts gibt dort jeden Schritt in Deployment > Proposals frei und sieht vorher die ganze Wirkung. Die Station behält nichts von der Übergabe und kann das Archiv nicht lesen. Eine Übergabe läuft nach 48 Stunden ab.

Details: `qhost help stack-move`, `qhost control handover --help`.
