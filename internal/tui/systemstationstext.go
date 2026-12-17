package tui

import (
	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The texts of Host > Control stations. Ids and fingerprints come from the host service and are escaped where
// they are drawn.
const (
	textPageStations     kittui.TextID = "system.page.stations"
	textColStation       kittui.TextID = "col.station"
	textColRole          kittui.TextID = "col.role"
	textColFingerprint   kittui.TextID = "col.fingerprint"
	textColLastAccess    kittui.TextID = "col.lastaccess"
	textColKeepsKeys     kittui.TextID = "col.keepskeys"
	textStationsEmpty    kittui.TextID = "stations.empty"
	textStationReading   kittui.TextID = "stations.reading"
	textStationFailed    kittui.TextID = "stations.failed"
	textStationNoChannel kittui.TextID = "stations.nochannel"
	textStationStale     kittui.TextID = "stations.stale"
	textStationNever     kittui.TextID = "stations.never"
	textAskStationRemove kittui.TextID = "ask.stationremove"
	textRoleRead         kittui.TextID = "stations.roleread"
	textRolePropose      kittui.TextID = "stations.rolepropose"
)

// stationKeyFiles names the key files of both roles.
func stationKeyFiles(and string) string {
	r, _ := control.StationAccountOf(control.StationRoleRead)
	p, _ := control.StationAccountOf(control.StationRolePropose)
	return r.KeysFile() + and + p.KeysFile()
}

func stationEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageStations:   "Control stations",
		textColStation:     "station",
		textColRole:        "role",
		textColFingerprint: "key fingerprint",
		textColLastAccess:  "last access",
		textColKeepsKeys:   "keys kept",
		textStationsEmpty: "No control station is set up. A control station asks this host questions over SSH, either only to read or also to propose changes. " +
			"Press {new} to invite one: this host makes a token that the other machine pastes to pair, or press {pair} to pair this host with another one. " +
			"The lines of stations are in " + stationKeyFiles(" and ") + ", which only root can write.",
		textStationReading:   "Reading the control stations from the host service...",
		textStationFailed:    "The control stations cannot be read: %s",
		textStationNoChannel: "The control stations cannot be read here: the interface does not reach the host service.",
		textStationStale:     "The host changed since the list was read. Press {reload} to read it again.",
		textStationNever:     "never",
		textRoleRead:         "read",
		textRolePropose:      "propose",
		textAskStationRemove: "Remove control station %s? Its line leaves %s, so its key is not accepted any more and a session that is open ends.",
	}
}

func stationGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageStations:   "Leitstellen",
		textColStation:     "Kennung",
		textColRole:        "Rolle",
		textColFingerprint: "Fingerabdruck des Schlüssels",
		textColLastAccess:  "letzter Zugriff",
		textColKeepsKeys:   "Schlüssel verwahrt",
		textStationsEmpty: "Keine Leitstelle eingerichtet. Eine Leitstelle stellt diesem Host über SSH Fragen, entweder nur lesend oder auch mit Änderungsvorschlägen. " +
			"Drücke {new}, um eine einzuladen: Dieser Host erzeugt ein Token, das die andere Maschine zum Koppeln einfügt, oder drücke {pair}, um diesen Host mit einem anderen zu koppeln. " +
			"Die Zeilen der Leitstellen stehen in " + stationKeyFiles(" und ") + ", die nur root schreiben kann.",
		textStationReading:   "Die Leitstellen werden vom Host-Dienst gelesen...",
		textStationFailed:    "Die Leitstellen lassen sich nicht lesen: %s",
		textStationNoChannel: "Die Leitstellen lassen sich hier nicht lesen: Die Oberfläche erreicht den Host-Dienst nicht.",
		textStationStale:     "Der Host hat sich geändert, seit die Liste gelesen wurde. Drücke {reload}, um sie neu zu lesen.",
		textStationNever:     "nie",
		textRoleRead:         "lesen",
		textRolePropose:      "anfragen",
		textAskStationRemove: "Leitstelle %s entfernen? Ihre Zeile verschwindet aus %s, ihr Schlüssel wird nicht mehr angenommen und eine offene Sitzung endet.",
	}
}
