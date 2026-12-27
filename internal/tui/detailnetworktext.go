package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the Network section of the stack detail.
const (
	textDetailNetwork  kittui.TextID = "detail.network"
	textNetNone        kittui.TextID = "network.none"
	textNetFile        kittui.TextID = "network.file"
	textNetCompose     kittui.TextID = "network.compose"
	textNetComposeNote kittui.TextID = "network.compose.note"
	textNetServices    kittui.TextID = "network.services"
	textNetPath        kittui.TextID = "network.path"
	textNetProblem     kittui.TextID = "network.problem"
	textNetLines       kittui.TextID = "network.lines"
)

func detailNetworkEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textDetailNetwork:  "Network",
		textNetNone:        "No join: no service of this stack shares a network with the reverse proxy.",
		textNetFile:        "Qatlas Host file",
		textNetCompose:     "in the compose file",
		textNetComposeNote: "The compose files of the stack hold the join themselves, so Qatlas Host passes no file.",
		textNetServices:    "Services: %s",
		textNetPath:        "File: %s",
		textNetProblem:     "Problem: %s. That join does nothing.",
		textNetLines:       "To keep the join in the compose file instead, merge these lines into it:",
	}
}

func detailNetworkGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textDetailNetwork:  "Netz",
		textNetNone:        "Kein Beitritt: Kein Dienst dieses Stacks teilt ein Netz mit dem Reverse-Proxy.",
		textNetFile:        "Datei von Qatlas Host",
		textNetCompose:     "in der Compose-Datei",
		textNetComposeNote: "Die Compose-Dateien des Stacks halten den Beitritt selbst, daher gibt Qatlas Host keine Datei mit.",
		textNetServices:    "Dienste: %s",
		textNetPath:        "Datei: %s",
		textNetProblem:     "Problem: %s. Dieser Beitritt bewirkt nichts.",
		textNetLines:       "Um den Beitritt stattdessen in der Compose-Datei zu halten, diese Zeilen dort einfügen:",
	}
}
