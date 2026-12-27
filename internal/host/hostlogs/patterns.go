package hostlogs

import (
	"regexp"
	"strings"
)

// Explanation is the plain-words reading of a known pattern: what it means, what it affects and where to look.
type Explanation struct {
	ID    string `json:"id"`
	Title Text   `json:"title"`
	Text  Text   `json:"text"`
}

type pattern struct {
	re *regexp.Regexp
	Explanation
}

func p(id, re string, title, text Text) pattern {
	return pattern{regexp.MustCompile("(?i)" + re), Explanation{ID: id, Title: title, Text: text}}
}

// patterns is the fixed table of known patterns; one entry can match many lines. A group of entries gets every
// explanation whose pattern matches one of its messages, in the order of this table.
var patterns = []pattern{
	p("out-of-memory", `out of memory|oom-kill|oom_reaper|invoked oom-killer|killed process \d+`,
		Text{EN: "The memory ran out", DE: "Der Speicher war voll"},
		Text{
			EN: "The host ran out of working memory (RAM and swap). To keep running, the kernel ended a program by force (the OOM killer), so a service or a container may have stopped without a message of its own. The line names the program that was ended. Look at memory and swap on the Overview, at containers with a high memory use, and consider memory limits for stacks or more memory for the host.",
			DE: "Dem Host ging der Arbeitsspeicher aus (RAM und Swap). Damit er weiterläuft, hat der Kernel ein Programm zwangsweise beendet (der OOM-Killer), darum kann ein Dienst oder Container ohne eigene Meldung gestoppt sein. Die Zeile nennt das beendete Programm. Prüfe Speicher und Swap in der Übersicht, Container mit hohem Speicherverbrauch, und erwäge Speichergrenzen für Stacks oder mehr Speicher für den Host.",
		}),
	p("disk-full", `no space left on device|filesystem is full|disk is full|not enough space on`,
		Text{EN: "A disk is full", DE: "Eine Platte ist voll"},
		Text{
			EN: "A program could not write because the file system has no space left. This stops databases, logs, updates and deployments, often with errors in several services at once. The message can also mean that the file system ran out of inodes (file entries) while space is free: compare `df -h` with `df -i`. Look for large files and old container images, and free or extend the space.",
			DE: "Ein Programm konnte nicht schreiben, weil das Dateisystem keinen Platz mehr hat. Das stoppt Datenbanken, Logs, Updates und Deployments, oft mit Fehlern in mehreren Diensten zugleich. Die Meldung kann auch bedeuten, dass die Inodes (Dateieinträge) aufgebraucht sind, obwohl Platz frei ist: Vergleiche `df -h` mit `df -i`. Suche große Dateien und alte Container-Images, und schaffe Platz oder vergrößere das Dateisystem.",
		}),
	p("disk-io-error", `\bi/o error\b|medium error|unrecovered read error|ata\d+(\.\d+)?: .*(failed command|exception)`,
		Text{EN: "A disk reports read or write errors", DE: "Eine Platte meldet Lese- oder Schreibfehler"},
		Text{
			EN: "The kernel could not read from or write to a storage device. This can be a failing disk, a bad cable or connection, or a problem of a virtual disk at the provider. Data may be lost or damaged. Check the disk health (for example with `smartctl -a`), make sure a backup is current and plan to replace the device.",
			DE: "Der Kernel konnte von einem Speichergerät nicht lesen oder darauf nicht schreiben. Ursache kann eine defekte Platte, ein schlechtes Kabel oder ein Problem der virtuellen Platte beim Anbieter sein. Daten können verloren oder beschädigt sein. Prüfe den Zustand der Platte (zum Beispiel mit `smartctl -a`), sorge für eine aktuelle Sicherung und plane den Austausch des Geräts.",
		}),
	p("service-failed", `failed with result '|main process exited, code=(exited|killed|dumped)|failed to start |entered failed state|start request repeated too quickly`,
		Text{EN: "A service failed", DE: "Ein Dienst ist fehlgeschlagen"},
		Text{
			EN: "systemd started or ran a service, and it ended with an error. The result in the message tells how: exit-code (the program quit with an error), signal (it was killed), timeout (it did not answer in time) or start-limit-hit (it failed repeatedly and systemd stopped retrying). Read the log of the service for the cause with `journalctl -u <service>`, and see `systemctl status <service>`.",
			DE: "systemd hat einen Dienst gestartet oder ausgeführt, und er endete mit einem Fehler. Das Ergebnis in der Meldung sagt, wie: exit-code (das Programm brach mit Fehler ab), signal (es wurde beendet), timeout (es antwortete nicht rechtzeitig) oder start-limit-hit (es scheiterte wiederholt, und systemd versucht es nicht mehr). Die Ursache steht im Log des Dienstes: `journalctl -u <Dienst>`, dazu `systemctl status <Dienst>`.",
		}),
	p("program-crash", `dumped core|core dumped|segfault at|code=dumped|terminated with signal|trap invalid opcode|general protection fault`,
		Text{EN: "A program crashed", DE: "Ein Programm ist abgestürzt"},
		Text{
			EN: "A program ended because of a serious fault, such as a wrong memory access (SIGSEGV) or an abort (SIGABRT), and the system saved a core dump. The line names the program and the process. A single crash can be a bug, but repeated crashes of the same program point to a bug, a broken update or bad hardware. See `coredumpctl list` for the dumps and update the program if a fix exists.",
			DE: "Ein Programm wurde wegen eines schweren Fehlers beendet, etwa eines falschen Speicherzugriffs (SIGSEGV) oder eines Abbruchs (SIGABRT), und das System hat einen Coredump gespeichert. Die Zeile nennt Programm und Prozess. Ein einzelner Absturz kann ein Programmfehler sein, wiederholte Abstürze desselben Programms deuten auf einen Fehler, ein defektes Update oder schlechte Hardware. Die Dumps zeigt `coredumpctl list`, aktualisiere das Programm, wenn es eine Korrektur gibt.",
		}),
}

// Explain returns the explanations whose pattern matches one of the messages, in the order of the table.
func Explain(messages []string) []Explanation {
	joined := strings.Join(messages, "\n")
	var out []Explanation
	for _, pt := range patterns {
		if pt.re.MatchString(joined) {
			out = append(out, pt.Explanation)
		}
	}
	return out
}
