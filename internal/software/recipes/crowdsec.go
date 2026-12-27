package recipes

import (
	_ "embed"
	"errors"
	"io/fs"
	"net/netip"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// crowdsecKey is the public key that signs the package source of CrowdSec on packagecloud. Its fingerprint is
// 6A89 E3C2 303A 901A 8899 71D3 376E D532 6E93 CD0C, with the signing subkey 9EB2753BF09DFB77.
//
//go:embed keys/crowdsec.asc
var crowdsecKey string

// crowdsecRPMKey is the public key that signs the RPM packages of CrowdSec themselves, as their package source
// publishes it. Its fingerprint is 9082 D8CA CBBE B0DA B218 BAB0 4C3D 386C 3CDF 0DB4.
//
//go:embed keys/crowdsec-rpm.asc
var crowdsecRPMKey string

// CrowdSecRecipeName is the name of the CrowdSec recipe, and CrowdSecLAPISetting its setting of the address of
// the local API.
const (
	CrowdSecRecipeName  = "crowdsec"
	CrowdSecLAPISetting = "lapi-address"
)

// CrowdSecProfilesPath is the profile of qhost, which sets how long CrowdSec blocks an address. CrowdSec reads it
// before its profiles.yaml, which stays as it is and still decides about everything but single addresses.
const CrowdSecProfilesPath = "/etc/crowdsec/profiles.yaml.local"

// crowdsecRecipe installs CrowdSec and its firewall bouncer for nftables from the package source of CrowdSec. The
// packages create the files that hold secrets (the login of the local API, the key of the bouncer); qhost
// never writes them and sets its values in the .local files that CrowdSec and the bouncer merge over them. The
// detection of the logs to watch, SSH included, is the setup that the package runs when it is installed.
func crowdsecRecipe() recipe.Recipe {
	sub, err := fs.Sub(templates, "templates")
	if err != nil {
		panic(err)
	}
	return recipe.Recipe{
		Name:  CrowdSecRecipeName,
		Title: recipe.Text{EN: "CrowdSec", DE: "CrowdSec"},
		Summary: recipe.Text{
			EN: "Watches the logs of this host for attacks such as guessed SSH passwords and blocks the addresses of attackers in the firewall (nftables). " +
				"Installs CrowdSec and its firewall bouncer from the package source of CrowdSec. Its local API answers only on this host. " +
				"Like every CrowdSec, it registers with the central service of CrowdSec, reports the addresses it blocks there and receives the shared block list. " +
				"Qatlas Host registers a read access of its own (the bouncer qhost-reader) and keeps its key in the vault of the host service, never in a file. " +
				"A CrowdSec that is already there is taken over, not changed, except that Qatlas Host adds its read access.",
			DE: "Überwacht die Protokolle dieses Hosts auf Angriffe wie erratene SSH-Passwörter und sperrt die Adressen der Angreifer in der Firewall (nftables). " +
				"Installiert CrowdSec und seinen Firewall-Bouncer aus der Paketquelle von CrowdSec. Seine lokale Schnittstelle antwortet nur auf diesem Host. " +
				"Wie jedes CrowdSec meldet es sich beim zentralen Dienst von CrowdSec an, meldet dort die gesperrten Adressen und erhält die gemeinsame Sperrliste. " +
				"Qatlas Host richtet einen eigenen Lesezugang ein (den Bouncer qhost-reader) und bewahrt dessen Schlüssel im Tresor des Host-Dienstes auf, nie in einer Datei. " +
				"Ein vorhandenes CrowdSec wird übernommen und nicht verändert, nur der Lesezugang von Qatlas Host kommt hinzu.",
		},
		Settings: crowdsecSettings(),
		Together: recipe.CheckBanTimes,
		// Any CrowdSec or bouncer that is there, also the distribution's packages, counts as there and is taken over:
		// installing next to it would point its bouncer at another local API.
		Others: [][]string{{"crowdsec"}, {"crowdsec-firewall-bouncer-nftables"}, {"crowdsec-firewall-bouncer-iptables"}, {"crowdsec-firewall-bouncer"}},
		Clashes: []recipe.Clash{{Packages: []string{"fail2ban", "fail2ban-server"}, Notice: recipe.Text{
			EN: "fail2ban is installed on this host. CrowdSec and fail2ban both read the logins of this host, so with both running an address can be blocked twice, and lifting the block in one leaves the block of the other. Qatlas Host changes neither of them because of the other.",
			DE: "fail2ban ist auf diesem Host installiert. CrowdSec und fail2ban werten beide die Anmeldungen dieses Hosts aus. Laufen beide, kann eine Adresse doppelt gesperrt werden, und wer die Sperre im einen aufhebt, lässt die Sperre im anderen stehen. Qatlas Host ändert keines der beiden wegen des anderen.",
		}}},
		Steps: []recipe.Step{
			// For dnf CrowdSec has one path for every release of the RHEL family, which its own installer uses too; the path
			// of release 10 is empty.
			recipe.Source{Name: "crowdsec", URIs: []string{"https://packagecloud.io/crowdsec/crowdsec/{distro}"},
				Suites: []string{"{codename}"}, Components: []string{"main"}, Key: crowdsecKey,
				RPMBaseURL: "https://packagecloud.io/crowdsec/crowdsec/rpm_any/rpm_any/$basearch", RPMKey: crowdsecRPMKey},
			// The bouncer gets its key from the cscli of crowdsec while it is installed.
			recipe.Package{Names: []string{"crowdsec", "crowdsec-firewall-bouncer-nftables"}, RPMOrdered: true},
			recipe.File{Path: "/etc/crowdsec/config.yaml.local", Template: "crowdsec-config.yaml.local.tmpl"},
			recipe.File{Path: CrowdSecProfilesPath, Template: "crowdsec-profiles.yaml.local.tmpl"},
			recipe.File{Path: "/etc/crowdsec/local_api_credentials.yaml.local", Template: "crowdsec-credentials.yaml.local.tmpl"},
			recipe.File{Path: "/etc/crowdsec/bouncers/crowdsec-firewall-bouncer.yaml.local", Template: "crowdsec-bouncer.yaml.local.tmpl"},
			recipe.File{Path: "/etc/crowdsec/parsers/s02-enrich/qhost-whitelist.yaml", Template: "crowdsec-whitelist.yaml.tmpl"},
			recipe.Service{Unit: "crowdsec.service"},
			recipe.Service{Unit: "crowdsec-firewall-bouncer.service"},
			recipe.CrowdSecCollections{Setting: "collections"},
			recipe.CrowdSecReader{},
			recipe.Verify{Units: []string{"crowdsec.service", "crowdsec-firewall-bouncer.service"}},
		},
		Templates: sub,
	}
}

func crowdsecSettings() []recipe.Setting {
	return append([]recipe.Setting{
		{Key: "collections", Kind: tui.FieldChoice, Choices: []string{"ssh"}, Default: "ssh",
			Label: recipe.Text{EN: "What to watch", DE: "Was überwacht wird"},
			Help: recipe.Text{
				EN: "ssh: logins over SSH, with the collection crowdsecurity/sshd of the CrowdSec Hub. An address that fails too often is blocked for a while. " +
					"Qatlas Host runs 'cscli collections install crowdsecurity/sshd' and reloads CrowdSec. The package of CrowdSec usually has it already, as part of crowdsecurity/linux. " +
					"Otherwise cscli fetches it from the CrowdSec Hub on the internet.",
				DE: "ssh: Anmeldungen über SSH, mit der Sammlung crowdsecurity/sshd aus dem CrowdSec Hub. Eine Adresse, die zu oft scheitert, wird eine Zeit lang gesperrt. " +
					"Qatlas Host führt 'cscli collections install crowdsecurity/sshd' aus und lädt CrowdSec neu. Meist bringt das Paket von CrowdSec sie schon mit, als Teil von crowdsecurity/linux. " +
					"Sonst lädt cscli sie aus dem CrowdSec Hub im Internet.",
			}},
		{Key: CrowdSecLAPISetting, Kind: tui.FieldText, Default: "127.0.0.1:8080", Valid: ValidCrowdSecLAPIAddress,
			Label: recipe.Text{EN: "Local API address", DE: "Adresse der lokalen Schnittstelle"},
			Help: recipe.Text{
				EN: "Where the local API (LAPI) of CrowdSec listens. CrowdSec, the command cscli and the firewall bouncer talk to it, so Qatlas Host sets it for all three. " +
					"Only an address of this host itself (127.0.0.1 to 127.255.255.255 or [::1]) with a port is accepted, so the API is never reachable from outside. " +
					"Change the port only if another program uses 8080.",
				DE: "Wo die lokale Schnittstelle (LAPI) von CrowdSec lauscht. CrowdSec, der Befehl cscli und der Firewall-Bouncer sprechen mit ihr, daher stellt Qatlas Host sie für alle drei ein. " +
					"Nur eine Adresse dieses Hosts selbst (127.0.0.1 bis 127.255.255.255 oder [::1]) mit Port wird angenommen, damit die Schnittstelle nie von außen erreichbar ist. " +
					"Ändern Sie den Port nur, wenn ein anderes Programm 8080 belegt.",
			}},
		{Key: "ignore", Kind: tui.FieldText, Valid: validAddressList,
			Label: recipe.Text{EN: "Never block", DE: "Nie sperren"},
			Help: recipe.Text{
				EN: "IP addresses and ranges that CrowdSec never blocks, separated by spaces or commas, for example 192.0.2.10 198.51.100.0/24 2001:db8::/32. " +
					"Add the addresses you administer this host from, so a few mistyped passwords cannot lock you out. Host names are not accepted. " +
					"This host itself is never blocked. Qatlas Host writes them as a whitelist into /etc/crowdsec/parsers/s02-enrich/qhost-whitelist.yaml.",
				DE: "IP-Adressen und Bereiche, die CrowdSec nie sperrt, getrennt durch Leerzeichen oder Kommas, zum Beispiel 192.0.2.10 198.51.100.0/24 2001:db8::/32. " +
					"Tragen Sie die Adressen ein, von denen Sie diesen Host verwalten, damit Sie sich mit ein paar Tippfehlern im Passwort nicht aussperren. Hostnamen werden nicht angenommen. " +
					"Dieser Host selbst wird nie gesperrt. Qatlas Host schreibt sie als Whitelist nach /etc/crowdsec/parsers/s02-enrich/qhost-whitelist.yaml.",
			}},
	}, banSettings("4h", recipe.Text{
		EN: " Qatlas Host writes the duration as a profile of its own into /etc/crowdsec/profiles.yaml.local. CrowdSec uses it for single addresses instead of the profiles in profiles.yaml, also instead of notifications or captchas set there.",
		DE: " Qatlas Host schreibt die Dauer als eigenes Profil nach /etc/crowdsec/profiles.yaml.local. CrowdSec nutzt es für einzelne Adressen anstelle der Profile in profiles.yaml, auch anstelle dort eingestellter Benachrichtigungen oder Captchas.",
	}, recipe.Text{
		EN: "CrowdSec keeps them in its database as alerts (max_age in /etc/crowdsec/config.yaml.local) and, whatever is set here, at most the newest 5000 alerts unless its own configuration says otherwise. An attack that several scenarios of CrowdSec notice counts once for each, so the next block can grow by more than one step.",
		DE: "CrowdSec hält sie als Alarme in seiner Datenbank (max_age in /etc/crowdsec/config.yaml.local), unabhängig von diesem Wert aber höchstens die neuesten 5000 Alarme, wenn seine eigene Konfiguration nichts anderes sagt. Ein Angriff, den mehrere Szenarien von CrowdSec bemerken, zählt für jedes einmal, die nächste Sperre kann also um mehr als eine Stufe wachsen.",
	})...)
}

// ValidCrowdSecLAPIAddress accepts a loopback address with a port in its canonical form, so the value is safe in
// the YAML files, the local API cannot be opened to the network and the host service never sends its read key
// off the host.
func ValidCrowdSecLAPIAddress(v string) error {
	ap, err := netip.ParseAddrPort(v)
	if err != nil || ap.String() != v || ap.Port() == 0 || !(ap.Addr().Is4() && ap.Addr().IsLoopback() || ap.Addr() == netip.IPv6Loopback()) {
		return errors.New("the value must be an address of this host with a port, such as 127.0.0.1:8080 or [::1]:8080")
	}
	return nil
}

func validAddressList(v string) error {
	_, err := recipe.AddressList(v)
	return err
}
