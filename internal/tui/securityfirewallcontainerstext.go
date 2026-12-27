package tui

import kittui "github.com/castrowithcee/qatlas-kit/tui"

// The texts of the firewall for containers on the Firewall page. The state texts are looked up by their prefix.
const (
	textFwContainers             kittui.TextID = "fw.containers"
	textFwContainersPrefix       kittui.TextID = "fw.containers."
	textFwContainersHow          kittui.TextID = "fw.containershow"
	textFwContainersHowFirewalld kittui.TextID = "fw.containershowfirewalld"
	textFwContainersForeign      kittui.TextID = "fw.containersforeign"
	textFwContainersNftables     kittui.TextID = "fw.containersnft"
	textFwContainersDockerOff    kittui.TextID = "fw.containersoff"
	textKeyFwContainers          kittui.TextID = "key.fwcontainers"
	textAskFwContainers          kittui.TextID = "ask.fwcontainers"
	textAskFwContainersFirewalld kittui.TextID = "ask.fwcontainersfirewalld"
)

func firewallContainersEnglish() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFwContainers:                              "Firewall for containers",
		textFwContainersPrefix + "on":                 "on: a container port is reachable only if ufw allows it",
		textFwContainersPrefix + "off":                "off: Docker lets container ports through past ufw",
		textFwContainersPrefix + "unknown":            "not known, the files of ufw can be read as root only",
		textFwContainersPrefix + "cannot":             "cannot be turned on here",
		textFwContainersPrefix + "firewalld.on":       "on: a container port is reachable only if firewalld opens it",
		textFwContainersPrefix + "firewalld.off":      "off: Docker lets container ports through past firewalld",
		textFwContainersPrefix + "firewalld.inactive": "set up, but not loaded since the start: Docker lets container ports through past firewalld",
		textFwContainersPrefix + "firewalld.foreign":  "not turned on here, a unit of that name is not from Qatlas Host",
		textFwContainersHowFirewalld: "Docker publishes the ports of containers past the rules of firewalld, so firewalld does not protect them. Press E to change that: " +
			"every port that containers publish now and that firewalld does not open yet is opened in firewalld with the reason \"published by Docker\", so nothing stops working. " +
			"Then Qatlas Host writes its own nftables table, inet qhost, and a unit that loads it at every start. The table lets a new connection reach a container only on a port that firewalld opens, " +
			"and a reload of firewalld does not touch it. A port that a container publishes later stays closed until you open it. You can take this back with undo.",
		textFwContainersForeign: "A unit qhost-firewall-containers.service exists that Qatlas Host did not write. Qatlas Host leaves it as it is and does not turn the firewall for containers on.",
		textFwContainersHow: "Docker publishes the ports of containers past the rules of ufw, so ufw does not protect them. Press E to change that: " +
			"every port that containers publish now is opened in ufw with the reason \"published by Docker\", so nothing stops working, " +
			"and rules for the chain DOCKER-USER let new connections reach a container only on a port that ufw allows. A port that a container " +
			"publishes later stays closed until you open it. You can take this back with undo.",
		textFwContainersNftables:  "Docker writes its rules with nftables here. Qatlas Host only assesses these ports and does not turn the firewall for containers on.",
		textFwContainersDockerOff: "Docker is set not to write firewall rules here. Qatlas Host only assesses these ports and does not turn the firewall for containers on.",
		textKeyFwContainers:       "firewall for containers",
		textAskFwContainersFirewalld: "Let firewalld decide for the ports of containers too? Every port that Docker publishes now and that firewalld does not open yet is opened in firewalld " +
			"with the reason \"published by Docker\". Qatlas Host then writes the nftables table inet qhost to /etc/qhost/firewall-containers.nft and a unit that loads it at every start, " +
			"after firewalld and before Docker, and starts the unit. firewalld is not reloaded. Ports that containers publish later stay closed until you open them.",
		textAskFwContainers: "Let ufw decide for the ports of containers too? Every port that Docker publishes now is opened in ufw with the reason " +
			"\"published by Docker\", and Qatlas Host writes rules for the chain DOCKER-USER into the files of ufw and reloads ufw. " +
			"Ports that containers publish later stay closed until you open them.",
	}
}

func firewallContainersGerman() map[kittui.TextID]string {
	return map[kittui.TextID]string{
		textFwContainers:                              "Firewall für Container",
		textFwContainersPrefix + "on":                 "an: ein Container-Port ist nur erreichbar, wenn ufw ihn erlaubt",
		textFwContainersPrefix + "off":                "aus: Docker lässt Container-Ports an ufw vorbei durch",
		textFwContainersPrefix + "unknown":            "nicht bekannt, die Dateien von ufw darf nur root lesen",
		textFwContainersPrefix + "cannot":             "hier nicht einschaltbar",
		textFwContainersPrefix + "firewalld.on":       "an: ein Container-Port ist nur erreichbar, wenn firewalld ihn öffnet",
		textFwContainersPrefix + "firewalld.off":      "aus: Docker lässt Container-Ports an firewalld vorbei durch",
		textFwContainersPrefix + "firewalld.inactive": "eingerichtet, aber seit dem Start nicht geladen: Docker lässt Container-Ports an firewalld vorbei durch",
		textFwContainersPrefix + "firewalld.foreign":  "hier nicht einschaltbar, eine Unit dieses Namens stammt nicht von Qatlas Host",
		textFwContainersHowFirewalld: "Docker veröffentlicht die Ports von Containern an den Regeln von firewalld vorbei, darum schützt firewalld sie nicht. Drücke E, um das zu ändern: " +
			"Jeder Port, den Container jetzt veröffentlichen und den firewalld noch nicht öffnet, wird in firewalld mit dem Grund \"published by Docker\" geöffnet, damit nichts ausfällt. " +
			"Dann schreibt Qatlas Host eine eigene nftables-Tabelle, inet qhost, und eine Unit, die sie bei jedem Start lädt. Die Tabelle lässt eine neue Verbindung nur zu einem Port eines Containers durch, " +
			"den firewalld öffnet, und ein Neuladen von firewalld berührt sie nicht. Ein Port, den ein Container später veröffentlicht, bleibt zu, bis du ihn öffnest. Mit Rückgängig machst du das wieder rückgängig.",
		textFwContainersForeign: "Es gibt eine Unit qhost-firewall-containers.service, die nicht von Qatlas Host stammt. Qatlas Host lässt sie unverändert und schaltet die Firewall für Container nicht ein.",
		textFwContainersHow: "Docker veröffentlicht die Ports von Containern an den Regeln von ufw vorbei, darum schützt ufw sie nicht. Drücke E, um das zu ändern: " +
			"Jeder Port, den Container jetzt veröffentlichen, wird in ufw mit dem Grund \"published by Docker\" geöffnet, damit nichts ausfällt, " +
			"und Regeln für die Kette DOCKER-USER lassen neue Verbindungen nur zu einem Port eines Containers durch, den ufw erlaubt. Ein Port, den ein Container " +
			"später veröffentlicht, bleibt zu, bis du ihn öffnest. Mit Rückgängig machst du das wieder rückgängig.",
		textFwContainersNftables:  "Docker schreibt hier seine Regeln mit nftables. Qatlas Host bewertet diese Ports nur und schaltet die Firewall für Container nicht ein.",
		textFwContainersDockerOff: "Docker ist hier so eingestellt, dass es keine Firewall-Regeln schreibt. Qatlas Host bewertet diese Ports nur und schaltet die Firewall für Container nicht ein.",
		textKeyFwContainers:       "Firewall für Container",
		textAskFwContainersFirewalld: "firewalld auch für die Ports von Containern entscheiden lassen? Jeder Port, den Docker jetzt veröffentlicht und den firewalld noch nicht öffnet, wird in firewalld " +
			"mit dem Grund \"published by Docker\" geöffnet. Danach schreibt Qatlas Host die nftables-Tabelle inet qhost nach /etc/qhost/firewall-containers.nft und eine Unit, die sie bei jedem Start lädt, " +
			"nach firewalld und vor Docker, und startet die Unit. firewalld wird nicht neu geladen. Ports, die Container später veröffentlichen, bleiben zu, bis du sie öffnest.",
		textAskFwContainers: "ufw auch für die Ports von Containern entscheiden lassen? Jeder Port, den Docker jetzt veröffentlicht, wird in ufw mit dem Grund " +
			"\"published by Docker\" geöffnet, und Qatlas Host schreibt Regeln für die Kette DOCKER-USER in die Dateien von ufw und lädt ufw neu. " +
			"Ports, die Container später veröffentlichen, bleiben zu, bis du sie öffnest.",
	}
}
