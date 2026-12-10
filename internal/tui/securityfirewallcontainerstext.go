package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the firewall for containers on the Firewall page. The state texts are looked up by their prefix.
const (
	textFwContainers          kittui.TextID = "fw.containers"
	textFwContainersPrefix    kittui.TextID = "fw.containers."
	textFwContainersHow       kittui.TextID = "fw.containershow"
	textFwContainersNftables  kittui.TextID = "fw.containersnft"
	textFwContainersDockerOff kittui.TextID = "fw.containersoff"
	textKeyFwContainers       kittui.TextID = "key.fwcontainers"
	textAskFwContainers       kittui.TextID = "ask.fwcontainers"
)

func firewallContainersEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFwContainers:                     "Firewall for containers",
		textFwContainersPrefix + "on":        "on: a container port is reachable only if ufw allows it",
		textFwContainersPrefix + "off":       "off: Docker lets container ports through past ufw",
		textFwContainersPrefix + "unknown":   "not known, the files of ufw can be read as root only",
		textFwContainersPrefix + "cannot":    "cannot be turned on here",
		textFwContainersPrefix + "unmanaged": "off: Docker lets container ports through past firewalld, and qhost does not apply firewalld to containers yet",
		textFwContainersHow: "Docker publishes the ports of containers past the rules of ufw, so ufw does not protect them. Press E to change that: " +
			"every port that containers publish now is opened in ufw with the reason \"published by Docker\", so nothing stops working, " +
			"and rules for the chain DOCKER-USER let new connections reach a container only on a port that ufw allows. A port that a container " +
			"publishes later stays closed until you open it. You can take this back with undo.",
		textFwContainersNftables:  "Docker writes its rules with nftables here. qhost only assesses these ports and does not turn the firewall for containers on.",
		textFwContainersDockerOff: "Docker is set not to write firewall rules here. qhost only assesses these ports and does not turn the firewall for containers on.",
		textKeyFwContainers:       "firewall for containers",
		textAskFwContainers: "Let ufw decide for the ports of containers too? Every port that Docker publishes now is opened in ufw with the reason " +
			"\"published by Docker\", and qhost writes rules for the chain DOCKER-USER into the files of ufw and reloads ufw. " +
			"Ports that containers publish later stay closed until you open them.",
	}
}

func firewallContainersGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFwContainers:                     "Firewall für Container",
		textFwContainersPrefix + "on":        "an: ein Container-Port ist nur erreichbar, wenn ufw ihn erlaubt",
		textFwContainersPrefix + "off":       "aus: Docker lässt Container-Ports an ufw vorbei durch",
		textFwContainersPrefix + "unknown":   "nicht bekannt, die Dateien von ufw darf nur root lesen",
		textFwContainersPrefix + "cannot":    "hier nicht einschaltbar",
		textFwContainersPrefix + "unmanaged": "aus: Docker lässt Container-Ports an firewalld vorbei durch, und qhost wendet firewalld für Container noch nicht an",
		textFwContainersHow: "Docker veröffentlicht die Ports von Containern an den Regeln von ufw vorbei, darum schützt ufw sie nicht. Drücke E, um das zu ändern: " +
			"Jeder Port, den Container jetzt veröffentlichen, wird in ufw mit dem Grund \"published by Docker\" geöffnet, damit nichts ausfällt, " +
			"und Regeln für die Kette DOCKER-USER lassen neue Verbindungen nur zu einem Port eines Containers durch, den ufw erlaubt. Ein Port, den ein Container " +
			"später veröffentlicht, bleibt zu, bis du ihn öffnest. Mit Rückgängig machst du das wieder rückgängig.",
		textFwContainersNftables:  "Docker schreibt hier seine Regeln mit nftables. qhost bewertet diese Ports nur und schaltet die Firewall für Container nicht ein.",
		textFwContainersDockerOff: "Docker ist hier so eingestellt, dass es keine Firewall-Regeln schreibt. qhost bewertet diese Ports nur und schaltet die Firewall für Container nicht ein.",
		textKeyFwContainers:       "Firewall für Container",
		textAskFwContainers: "ufw auch für die Ports von Containern entscheiden lassen? Jeder Port, den Docker jetzt veröffentlicht, wird in ufw mit dem Grund " +
			"\"published by Docker\" geöffnet, und qhost schreibt Regeln für die Kette DOCKER-USER in die Dateien von ufw und lädt ufw neu. " +
			"Ports, die Container später veröffentlichen, bleiben zu, bis du sie öffnest.",
	}
}
