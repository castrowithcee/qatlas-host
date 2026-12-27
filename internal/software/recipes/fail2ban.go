package recipes

import (
	"io/fs"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// Fail2banRecipeName is the name of the fail2ban recipe.
const Fail2banRecipeName = "fail2ban"

var fail2banCorrections = []recipe.Correction{{Revision: 1, Backend: "dnf", What: recipe.Text{
	EN: "The SSH protection bans with an action of its own that works without grep -P, because SELinux denies fail2ban what that needs.",
	DE: "Der SSH-Schutz sperrt mit einer eigenen Aktion, die ohne grep -P auskommt, weil SELinux fail2ban verweigert, was grep -P braucht.",
}}}

// Fail2ban installs fail2ban and writes two files of its own, jail.d/qhost.local and fail2ban.d/qhost.local, so that the files and jails
// that are there stay as they are; even the ban action is set for the jail sshd only. nftables is installed
// itself, since apt may be set to skip the recommendations of fail2ban. The RHEL family gets fail2ban-server of EPEL: the
// package fail2ban there brings fail2ban-firewalld, which makes firewalld the ban action of every other jail. python3-systemd and backend = systemd are used on every system, not only on
// Debian 12 (which has no auth.log): the recipe has no way to tell systems apart, and the journal exists
// everywhere the recipe runs.
func Fail2ban() recipe.Recipe {
	sub, err := fs.Sub(templates, "templates")
	if err != nil {
		panic(err)
	}
	return recipe.Recipe{
		Name:  Fail2banRecipeName,
		Title: recipe.Text{EN: "fail2ban", DE: "fail2ban"},
		Summary: recipe.Text{
			EN: "Blocks addresses that fail to log in again and again. The blocks of its SSH protection are kept in their own nftables table, not among the rules of ufw or firewalld. Jails and files of an existing fail2ban stay as they are, Qatlas Host only adds its own files. On RHEL, Rocky Linux and AlmaLinux it comes from EPEL, which Qatlas Host sets up after your confirmation if the host has none.",
			DE: "Sperrt Adressen, die immer wieder falsche Anmeldungen versuchen. Die Sperren seines SSH-Schutzes stehen in einer eigenen nftables-Tabelle, nicht zwischen den Regeln von ufw oder firewalld. Jails und Dateien eines vorhandenen fail2ban bleiben, Qatlas Host ergänzt nur eigene Dateien. Auf RHEL, Rocky Linux und AlmaLinux kommt es aus EPEL, das Qatlas Host nach Ihrer Bestätigung einrichtet, wenn der Host es nicht hat.",
		},
		Clashes: []recipe.Clash{{Packages: []string{"crowdsec"}, Notice: recipe.Text{
			EN: "CrowdSec is installed on this host. fail2ban and CrowdSec both read the logins of this host, so with both running an address can be blocked twice, and lifting the block in one leaves the block of the other. Qatlas Host changes neither of them because of the other.",
			DE: "CrowdSec ist auf diesem Host installiert. fail2ban und CrowdSec werten beide die Anmeldungen dieses Hosts aus. Laufen beide, kann eine Adresse doppelt gesperrt werden, und wer die Sperre im einen aufhebt, lässt die Sperre im anderen stehen. Qatlas Host ändert keines der beiden wegen des anderen.",
		}}},
		Together: recipe.CheckBanTimes,
		Settings: append([]recipe.Setting{
			{Key: "sshd", Kind: tui.FieldChoice, Choices: []string{"on", "off"}, Default: "on",
				Label: recipe.Text{EN: "Protect SSH", DE: "SSH schützen"},
				Help: recipe.Text{
					EN: "Blocks addresses with too many failed SSH logins (jail sshd). Reads the system journal, so it also works where there is no auth.log.",
					DE: "Sperrt Adressen mit zu vielen fehlgeschlagenen SSH-Anmeldungen (Jail sshd). Liest das Journal des Systems und funktioniert deshalb auch ohne auth.log."}},
			{Key: "findtime", Kind: tui.FieldText, Default: "10m", Valid: validDuration,
				Label: recipe.Text{EN: "Counting window", DE: "Zählzeitraum"},
				Help: recipe.Text{
					EN: "Failed logins within this time count together, for example 10m.",
					DE: "Fehlgeschlagene Anmeldungen in diesem Zeitraum werden zusammengezählt, zum Beispiel 10m."}},
			{Key: "maxretry", Kind: tui.FieldText, Default: "5", Valid: validCount,
				Label: recipe.Text{EN: "Failed logins allowed", DE: "Erlaubte Fehlversuche"},
				Help: recipe.Text{
					EN: "An address is blocked after this many failed logins within the counting window.",
					DE: "Eine Adresse wird nach so vielen Fehlversuchen im Zählzeitraum gesperrt."}},
			{Key: "ignoreip", Kind: tui.FieldText, Valid: validAddresses,
				Label: recipe.Text{EN: "Never block", DE: "Nie sperren"},
				Help: recipe.Text{
					EN: "IP addresses or ranges that are never blocked, separated by spaces, for example 192.0.2.10 2001:db8::/32. The own host (127.0.0.1/8 and ::1) is always included.",
					DE: "IP-Adressen oder Bereiche, die nie gesperrt werden, durch Leerzeichen getrennt, zum Beispiel 192.0.2.10 2001:db8::/32. Der eigene Host (127.0.0.1/8 und ::1) gehört immer dazu."}},
		}, banSettings("10m", recipe.Text{}, recipe.Text{
			EN: "fail2ban keeps them in its database in /var/lib/fail2ban. The value (dbpurgeage in /etc/fail2ban/fail2ban.d/qhost.local) counts for all jails of fail2ban. A longer memory needs more disk space: Qatlas Host refuses a value that could take more than half of the free space there, at 1000 blocks a day.",
			DE: "fail2ban hält sie in seiner Datenbank in /var/lib/fail2ban. Der Wert (dbpurgeage in /etc/fail2ban/fail2ban.d/qhost.local) gilt für alle Jails von fail2ban. Ein längeres Gedächtnis braucht mehr Platz: Qatlas Host lehnt einen Wert ab, der dort bei 1000 Sperren am Tag mehr als die Hälfte des freien Platzes belegen könnte.",
		})...),
		Steps: []recipe.Step{
			// About 2 KB for one block in the database of fail2ban, with the log lines it keeps, at 1000 blocks a day.
			recipe.Space{Dir: "/var/lib/fail2ban", Setting: recipe.BanMemory, BytesPerDay: 2 << 20},
			epelStep(),
			recipe.Package{Names: []string{"fail2ban", "python3-systemd", "nftables"}, RPMNames: []string{"fail2ban-server", "python3-systemd", "nftables"}},
			// The jail of qhost names its own action on the RHEL family, where SELinux denies fail2ban what grep -P needs.
			recipe.File{Path: "/etc/fail2ban/action.d/qhost-nftables.conf", Template: "fail2ban-nftables.conf.tmpl", Backend: "dnf"},
			recipe.File{Path: "/etc/fail2ban/jail.d/qhost.local", Template: "fail2ban-qhost.local.tmpl"},
			recipe.File{Path: "/etc/fail2ban/fail2ban.d/qhost.local", Template: "fail2ban-memory.local.tmpl"},
			recipe.Service{Unit: "fail2ban.service"},
			recipe.Verify{Units: []string{"fail2ban.service"}, Files: []string{"/etc/fail2ban/jail.d/qhost.local"}},
		},
		Templates: sub, Revision: 1, Corrections: fail2banCorrections,
	}
}
