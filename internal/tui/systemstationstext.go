package tui

import (
	"fmt"

	kittui "github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// The texts of System > Control stations. Ids and fingerprints come from the host service and are escaped where
// they are drawn.
const (
	textPageStations     kittui.TextID = "system.page.stations"
	textColStation       kittui.TextID = "col.station"
	textColRole          kittui.TextID = "col.role"
	textColFingerprint   kittui.TextID = "col.fingerprint"
	textColLastAccess    kittui.TextID = "col.lastaccess"
	textStationsEmpty    kittui.TextID = "stations.empty"
	textStationReading   kittui.TextID = "stations.reading"
	textStationFailed    kittui.TextID = "stations.failed"
	textStationNoChannel kittui.TextID = "stations.nochannel"
	textStationStale     kittui.TextID = "stations.stale"
	textStationNever     kittui.TextID = "stations.never"
	textAskStationRemove kittui.TextID = "ask.stationremove"
)

func stationEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageStations:   "Control stations",
		textColStation:     "station",
		textColRole:        "role",
		textColFingerprint: "key fingerprint",
		textColLastAccess:  "last access",
		textStationsEmpty: "No control station is set up. A control station may ask this host read-only questions over SSH. " +
			"Press {new} to invite one: this host makes a token that the other machine pastes to pair, or press {pair} to pair this host with another one. " +
			"The lines of stations are in " + control.StationKeysFile + ", which only root can write.",
		textStationReading:   "Reading the control stations from the host service...",
		textStationFailed:    "The control stations cannot be read: %s",
		textStationNoChannel: "The control stations cannot be read here: the interface does not reach the host service.",
		textStationStale:     "The host changed since the list was read. Press {reload} to read it again.",
		textStationNever:     "never",
		textAskStationRemove: fmt.Sprintf("Remove control station %%s? Its line leaves %s, so its key is not accepted any more and a session that is open ends.", control.StationKeysFile),
	}
}

func stationGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textPageStations:   "Leitstellen",
		textColStation:     "Kennung",
		textColRole:        "Rolle",
		textColFingerprint: "Fingerabdruck des Schlüssels",
		textColLastAccess:  "letzter Zugriff",
		textStationsEmpty: "Keine Leitstelle eingerichtet. Eine Leitstelle darf diesem Host über SSH nur lesende Fragen stellen. " +
			"Drücke {new}, um eine einzuladen: Dieser Host erzeugt ein Token, das die andere Maschine zum Koppeln einfügt, oder drücke {pair}, um diesen Host mit einem anderen zu koppeln. " +
			"Die Zeilen der Leitstellen stehen in " + control.StationKeysFile + ", die nur root schreiben kann.",
		textStationReading:   "Die Leitstellen werden vom Host-Dienst gelesen...",
		textStationFailed:    "Die Leitstellen lassen sich nicht lesen: %s",
		textStationNoChannel: "Die Leitstellen lassen sich hier nicht lesen: Die Oberfläche erreicht den Host-Dienst nicht.",
		textStationStale:     "Der Host hat sich geändert, seit die Liste gelesen wurde. Drücke {reload}, um sie neu zu lesen.",
		textStationNever:     "nie",
		textAskStationRemove: fmt.Sprintf("Leitstelle %%s entfernen? Ihre Zeile verschwindet aus %s, ihr Schlüssel wird nicht mehr angenommen und eine offene Sitzung endet.", control.StationKeysFile),
	}
}
