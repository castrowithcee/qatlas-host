package hostservices

// Verbs of a change of a service, as the actions of the host name them.
const (
	VerbStart   = "start"
	VerbStop    = "stop"
	VerbRestart = "restart"
	VerbEnable  = "enable"
	VerbDisable = "disable"
)

// Note is a consequence of a change that the confirmation names in clear words, in both languages.
type Note struct {
	EN, DE string
}

type noteKey struct{ unit, verb string }

// Some changes reach further than the service itself: SSH is how most admins are connected, and Docker runs
// every container and the deploy service of qhost.
var notes = map[noteKey]Note{
	{"ssh.service", VerbStop}: {
		EN: "Stopping SSH can end your own connection if you are connected over SSH. On Ubuntu 22.10 and later, ssh.socket starts SSH again at the next connection, so nobody is locked out for long.",
		DE: "Stoppen von SSH kann deine eigene Verbindung trennen, wenn du über SSH verbunden bist. Auf Ubuntu ab 22.10 startet ssh.socket SSH beim nächsten Zugriff wieder, niemand bleibt lange ausgesperrt.",
	},
	{"ssh.service", VerbDisable}: {
		EN: "Turning SSH off at boot locks you out after the next restart: nobody can connect over SSH until it is turned on again at the console.",
		DE: "SSH beim Hochfahren abzuschalten sperrt dich nach dem nächsten Neustart aus: Niemand kann sich per SSH verbinden, bis es an der Konsole wieder eingeschaltet wird.",
	},
	{"docker.service", VerbStop}: {
		EN: "Stopping Docker stops all containers. docker.socket starts the Docker daemon again at the next access, and the deploy service of Qatlas Host fails until then.",
		DE: "Stoppen von Docker stoppt alle Container. docker.socket startet den Docker-Dienst beim nächsten Zugriff wieder, und der Deploy-Dienst von Qatlas Host schlägt bis dahin fehl.",
	},
	{"docker.service", VerbDisable}: {
		EN: "Turning Docker off at boot leaves Docker and all containers off after the next restart, and the deploy service of Qatlas Host fails until Docker is turned on again.",
		DE: "Docker beim Hochfahren abzuschalten lässt Docker und alle Container nach dem nächsten Neustart aus, und der Deploy-Dienst von Qatlas Host schlägt fehl, bis Docker wieder eingeschaltet wird.",
	},
}

// Consequence returns the note a confirmation shows for a verb on a unit, and whether there is one. The unit
// "sshd.service", the name of SSH on other distributions, counts as ssh.service.
func Consequence(unit, verb string) (Note, bool) {
	if unit == "sshd.service" {
		unit = "ssh.service"
	}
	n, ok := notes[noteKey{unit, verb}]
	return n, ok
}
