package controlview

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of pairing this station with a host.
const (
	// TextKeyPair names the action that opens the form.
	TextKeyPair kittui.TextID = "key.stationpair"

	textTitleStationPair    kittui.TextID = "title.stationpair"
	textFieldStationToken   kittui.TextID = "field.stationtoken"
	textHintStationToken    kittui.TextID = "hint.stationtoken"
	textLeadStationPair     kittui.TextID = "lead.stationpair"
	textStationPairedKeep   kittui.TextID = "stations.pairedkeep"
	textStationPairedNoKeep kittui.TextID = "stations.pairednokeep"
	textProblemStationToken kittui.TextID = "problem.stationtoken"
	textProblemStationEnded kittui.TextID = "problem.stationended"
	textAskStationPair      kittui.TextID = "ask.stationpair"
	textStationPairHost     kittui.TextID = "stations.pairhost"
	textStationPairEnds     kittui.TextID = "stations.pairends"
	textWhatStationPair     kittui.TextID = "what.stationpair"
	textStationPaired       kittui.TextID = "stations.paired"
	textStationPairedAs     kittui.TextID = "stations.pairedas"
	textStationPairedKey    kittui.TextID = "stations.pairedkey"
	textStationPairedNote   kittui.TextID = "stations.pairednote"
	textStationPairFailed   kittui.TextID = "stations.pairfailed"
)

func pairEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		TextKeyPair:           "pair with a host",
		textTitleStationPair:  "Pair with a host",
		textFieldStationToken: "Token",
		textHintStationToken:  "The whole line that starts with qhost-pair-.",
		textLeadStationPair: "Paste the token that the other host made. It stays hidden, is never stored and never part of a command line. " +
			"Nothing is sent until you confirm with sudo.",
		textStationPairedKeep:   "This host keeps the backup keys of the other host.",
		textStationPairedNoKeep: "This host keeps no backup keys of the other host.",
		textProblemStationToken: "This is no pairing token. Copy the whole line from the other host.",
		textProblemStationEnded: "This token has ended. Make a new one on the other host.",
		textAskStationPair:      "Pair with the host at %s, port %d, as its control station %s?",
		textStationPairHost:     "Expected host key: %s %s",
		textStationPairEnds:     "The token ends at %s UTC.",
		textWhatStationPair: "This host connects over SSH with the single-use key of the token and accepts only a host with exactly the key above, otherwise it stops before it sends anything. " +
			"It then sends the public half of its own permanent key, made on first use, and a second public key that only the backup keys are encrypted to, made on first use as well. It keeps the address, port, host key, id and role if the other host accepts it. No secret is kept. The token works once.",
		textStationPaired:     "Paired with %s, port %d",
		textStationPairedAs:   "The other host knows this one as the control station %s, role %s.",
		textStationPairedKey:  "Host key checked: %s %s",
		textStationPairedNote: "The token does not work any more.",
		textStationPairFailed: "Pairing did not work",
	}
}

func pairGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		TextKeyPair:           "mit Host koppeln",
		textTitleStationPair:  "Mit einem Host koppeln",
		textFieldStationToken: "Token",
		textHintStationToken:  "Die ganze Zeile, die mit qhost-pair- beginnt.",
		textLeadStationPair: "Füge das Token ein, das der andere Host erzeugt hat. Es bleibt verdeckt, wird nie gespeichert und steht nie in einer Befehlszeile. " +
			"Erst nach deiner Bestätigung mit sudo wird etwas gesendet.",
		textStationPairedKeep:   "Dieser Host verwahrt die Backup-Schlüssel des anderen Hosts.",
		textStationPairedNoKeep: "Dieser Host verwahrt keine Backup-Schlüssel des anderen Hosts.",
		textProblemStationToken: "Das ist kein Kopplungs-Token. Kopiere die ganze Zeile vom anderen Host.",
		textProblemStationEnded: "Dieses Token ist abgelaufen. Erzeuge auf dem anderen Host ein neues.",
		textAskStationPair:      "Mit dem Host unter %s, Port %d, als seine Leitstelle %s koppeln?",
		textStationPairHost:     "Erwarteter Host-Schlüssel: %s %s",
		textStationPairEnds:     "Das Token endet um %s UTC.",
		textWhatStationPair: "Dieser Host verbindet sich per SSH mit dem Einmal-Schlüssel des Tokens und nimmt nur einen Host mit genau dem Schlüssel oben an, sonst bricht er ab, bevor er etwas sendet. " +
			"Dann sendet er den öffentlichen Teil seines eigenen dauerhaften Schlüssels und einen zweiten öffentlichen Schlüssel, mit dem nur die Backup-Schlüssel verschlüsselt werden. Beide entstehen beim ersten Mal. Er behält Adresse, Port, Host-Schlüssel, Kennung und Rolle, wenn der andere Host ihn annimmt. Es bleibt kein Geheimnis zurück. Das Token gilt einmal.",
		textStationPaired:     "Gekoppelt mit %s, Port %d",
		textStationPairedAs:   "Der andere Host kennt diesen als Leitstelle %s mit der Rolle %s.",
		textStationPairedKey:  "Geprüfter Host-Schlüssel: %s %s",
		textStationPairedNote: "Das Token gilt nicht mehr.",
		textStationPairFailed: "Das Koppeln hat nicht geklappt",
	}
}
