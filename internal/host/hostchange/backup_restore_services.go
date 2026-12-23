package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
)

// ActionBackupRestoreServices brings the parts of /etc that run services and jobs, and the crontabs of the accounts,
// back from a snapshot: <target> <snapshot> <path>..., each path an entry of the step.
const ActionBackupRestoreServices = "backup.restore-services"

const stepRestoreServices = "backup-restore-services"

const (
	etcDir    = "/etc"
	cronSpool = "/var/spool/cron"
	// replacedDir keeps what a restore replaced, below the snapshot it came from.
	replacedDir = "/var/lib/qhost-host/replaced"
)

// The groups of the entries of the step, in the order in which the step runs them.
const (
	ServiceGroupCron      = "scheduled jobs"
	ServiceGroupKernel    = "kernel values"
	ServiceGroupLocale    = "time zone and language"
	ServiceGroupSudo      = "admin rights"
	ServiceGroupHosts     = "own host lines"
	ServiceGroupHostname  = "host name"
	ServiceGroupPackaged  = "packaged service"
	ServiceGroupWireGuard = "WireGuard"
	ServiceGroupUnit      = "own unit"
	ServiceGroupCrontab   = "crontab"
	ServiceGroupCA        = "certificate authority"
	// ServiceGroupInfo marks what the step never takes over; it is no entry that can be chosen.
	ServiceGroupInfo = "not taken over"
)

// packagedServices are the folders of /etc whose files come back by choice, after their package.
var packagedServices = []string{"apache2", "dovecot", "fail2ban", "haproxy", "httpd", "letsencrypt", "mosquitto", "mysql",
	"nginx", "php", "postfix", "postgresql", "redis", "samba", "unbound"}

var cronFolders = []string{"cron.d", "cron.hourly", "cron.daily", "cron.weekly", "cron.monthly", "cron.yearly"}

// unitSuffixes are the units that come back; mounts and swaps name the disks of the old server.
var unitSuffixes = []string{".service", ".timer", ".socket", ".path", ".target", ".slice"}

// otherSteps are parts of /etc that another step or the last one brings.
var otherSteps = map[string]string{
	"apt": "restore-packages", "yum.repos.d": "restore-packages", "pki": "restore-packages", "docker": "restore-recipes",
	"qhost": "restore-qhost", "qhost-deploy": "restore-qhost",
	"ssh": "SSH comes last", "ufw": "firewall comes last", "firewalld": "firewall comes last", "nftables.conf": "firewall comes last",
}

// qhostName reports a name that qhost writes itself, with or without the number that orders it.
var qhostName = regexp.MustCompile(`^(\d+-?)?qhost($|[-.@])`).MatchString

// servicesEntry is the entry and group of a file of the old server, both empty when it belongs to none.
func servicesEntry(p string) (entry, group string) {
	if certEntry(p) {
		return p, ServiceGroupCA
	}
	if rel, ok := strings.CutPrefix(p, cronSpool+"/"); ok {
		rel = strings.TrimPrefix(rel, "crontabs/")
		if rel != "crontabs" && !strings.ContainsAny(rel, "/.") {
			return p, ServiceGroupCrontab
		}
		return "", ""
	}
	rel, ok := strings.CutPrefix(p, etcDir+"/")
	if !ok || foreignReason(p) != "" || qhostName(path.Base(p)) {
		return "", ""
	}
	if group := fileGroup(rel); group != "" {
		return p, group
	}
	return partOfEntry(strings.Split(rel, "/"))
}

// singleFiles are the files of /etc that are an entry each, by their group.
var singleFiles = map[string]string{"crontab": ServiceGroupCron, "cron.allow": ServiceGroupCron, "hosts": ServiceGroupHosts,
	"hostname": ServiceGroupHostname, "timezone": ServiceGroupLocale, "localtime": ServiceGroupLocale, "locale.conf": ServiceGroupLocale,
	"default/locale": ServiceGroupLocale}

// fileGroup is the group of a file below /etc that is an entry of its own, empty when it is none.
func fileGroup(rel string) string {
	dir, _ := path.Split(rel)
	dir = strings.TrimSuffix(dir, "/")
	switch {
	case singleFiles[rel] != "":
		return singleFiles[rel]
	case slices.Contains(cronFolders, dir):
		return ServiceGroupCron
	case dir == "sysctl.d" || dir == "security/limits.d":
		return ServiceGroupKernel
	case dir == "sudoers.d":
		return ServiceGroupSudo
	}
	return ""
}

// partOfEntry is the entry of a file that comes with a folder or a unit; parts are its names below /etc.
func partOfEntry(parts []string) (entry, group string) {
	switch {
	case parts[0] == "wireguard":
		return etcDir + "/wireguard", ServiceGroupWireGuard
	case len(parts) > 1 && slices.Contains(packagedServices, parts[0]):
		return etcDir + "/" + parts[0], ServiceGroupPackaged
	case len(parts) > 2 && parts[0] == "systemd" && parts[1] == "system":
		if unit := unitOf(parts[2:]); unit != "" {
			return unitDir + "/" + unit, ServiceGroupUnit
		}
	}
	return "", ""
}

// unitOf is the unit of a unit file or of a file in its drop-in folder, empty when it does not come back.
func unitOf(names []string) string {
	unit := names[0]
	if len(names) == 2 {
		var dropIn bool
		if unit, dropIn = strings.CutSuffix(unit, ".d"); !dropIn {
			return ""
		}
	}
	if len(names) > 2 || qhostName(unit) || !slices.Contains(unitSuffixes, path.Ext(unit)) {
		return ""
	}
	return unit
}

// servicesGroup is the group of an entry as the step takes it as an argument, empty when p is none.
func servicesGroup(p string) string {
	probe := p
	switch {
	case p == etcDir+"/wireguard" || path.Dir(p) == etcDir && slices.Contains(packagedServices, path.Base(p)):
		probe = p + "/x"
	}
	entry, group := servicesEntry(probe)
	if entry != p {
		return ""
	}
	return group
}

// ServiceCheck is one entry of the step: Problem is why it never comes back, Off that it is left out unless chosen, and
// Notes what to know before. ServiceGroupInfo entries only name what stays out.
type ServiceCheck struct {
	Path, Group, Problem string
	Off, Here            bool
	Notes                []string
}

// CheckRestoreServices lists the services and jobs of a snapshot of a backup target and says what a restore does with
// each. All of it is foreign input. It decrypts the key of the target, so only root may call it, and it changes nothing.
// It refuses while the accounts of the snapshot are not restored.
func CheckRestoreServices(ctx context.Context, target, snapshot string) ([]ServiceCheck, error) {
	f, err := newRestoreFrom(ActionBackupRestoreServices, target, snapshot)
	if err != nil {
		return nil, err
	}
	listed, err := f.listServices(ctx)
	if err != nil {
		return nil, err
	}
	admins, err := readSetupAdmins()
	if err != nil {
		return nil, err
	}
	var out []ServiceCheck
	for _, p := range slices.Sorted(maps.Keys(listed.entries)) {
		c := checkServiceEntry(ctx, p, listed, admins)
		if c.Group == ServiceGroupCA {
			if err := f.checkCert(ctx, &c, pkgmgr.BackendName(restoreEnv()), !listed.notPlain[p]); err != nil {
				return nil, err
			}
		}
		out = append(out, c)
	}
	return append(out, listed.info()...), nil
}

// offByDefault are the groups that are left out unless chosen, with why.
var offByDefault = map[string]string{
	ServiceGroupSudo:     "gives admin rights: only on your choice, and only for accounts that are here",
	ServiceGroupHostname: "the name of this server stays unless you want the old one",
	ServiceGroupWireGuard: "only while the old server is off, because two hosts with one key disturb each other; adapt address and DNS " +
		"name of the hub",
	ServiceGroupCA:       reasonCA,
	ServiceGroupPackaged: "files that differ from the package may stop the service: only on your choice; a file changed here stays",
}

func checkServiceEntry(ctx context.Context, p string, listed servicesListing, admins setupAdmins) ServiceCheck {
	c := ServiceCheck{Path: p, Group: listed.entries[p]}
	if err := checkRestorePath(p); err != nil {
		c.Problem = "its name has a character that a restore does not take"
		return c
	}
	_, err := os.Lstat(path.Join(restoreRoot, p))
	c.Here = err == nil
	if why := offByDefault[c.Group]; why != "" {
		c.Off, c.Notes = true, []string{why}
	}
	c.checkHere(ctx, listed, admins)
	return c
}

// checkHere fills in what this server says about the entry.
func (c *ServiceCheck) checkHere(ctx context.Context, listed servicesListing, admins setupAdmins) {
	switch c.Group {
	case ServiceGroupCron:
		if c.Here && path.Dir(c.Path) != etcDir && packageOwns(ctx, c.Path) {
			c.Problem = "it belongs to a package here, which brings its own"
		}
	case ServiceGroupLocale:
		if c.Here {
			c.Notes = append(c.Notes, "replaces the one here, which is kept below "+replacedDir)
		}
	case ServiceGroupHosts:
		// The template of cloud-init says so in the file it makes.
		if here, _ := hostFile(c.Path); strings.Contains(string(here), "'manage_etc_hosts'") {
			c.Notes = append(c.Notes, "cloud-init writes this file anew at every start here: add the lines to its template in /etc/cloud/templates too, or they are gone after a restart")
		}
	case ServiceGroupPackaged:
		if !c.Here || !packageOwns(ctx, c.Path) {
			c.Problem = "its package is not installed here: install it, then run the step again"
		}
	case ServiceGroupUnit:
		if listed.enabled(c.Path) != nil {
			c.Notes = append(c.Notes, "was enabled there: it is enabled and started here when its program is here")
		}
	case ServiceGroupCrontab:
		c.checkCrontab(admins)
	}
}

// servicesListing is what a listing of a snapshot holds for the step.
type servicesListing struct {
	entries map[string]string
	// wants are the units that were enabled on the old server, by the names of the links.
	wants []string
	// units are the unit files of the old server by their entry; drop-ins alone are no file.
	units            map[string]bool
	never, elsewhere map[string]bool
	unknown          map[string]bool
	// notPlain are the entries that are a link or a special file.
	notPlain map[string]bool
}

func (f restoreFrom) listServices(ctx context.Context) (servicesListing, error) {
	l := servicesListing{entries: map[string]string{}, units: map[string]bool{}, never: map[string]bool{},
		elsewhere: map[string]bool{}, unknown: map[string]bool{}, notPlain: map[string]bool{}}
	roots := []string{etcDir, cronSpool, certStores["apt"].folder}
	err := walkSnapshot(ctx, f.name, f.target, f.snapshot, roots, func(e snapshotEntry) {
		if !e.Dir {
			l.add(e)
		}
	})
	return l, err
}

func (l *servicesListing) add(e snapshotEntry) {
	if enablementLink(e.Path) {
		l.wants = append(l.wants, path.Base(e.Path))
		return
	}
	if entry, group := servicesEntry(e.Path); entry != "" {
		l.entries[entry] = group
		l.notPlain[entry] = !e.File
		if entry == e.Path && group == ServiceGroupUnit {
			l.units[entry] = true
		}
		return
	}
	rel, ok := strings.CutPrefix(e.Path, etcDir+"/")
	if !ok || qhostName(path.Base(e.Path)) || strings.HasPrefix(rel, "systemd/system/qhost") {
		return
	}
	top, _, _ := strings.Cut(rel, "/")
	switch {
	case foreignReason(e.Path) != "":
		for _, lock := range foreignLocks {
			if lexicallyUnder(lock.path, e.Path) {
				l.never[lock.path] = true
			}
		}
	case otherSteps[top] != "":
		l.elsewhere[etcDir+"/"+top+" ("+otherSteps[top]+")"] = true
	case top == "systemd" || top == "cron.d":
		l.unknown[e.Path] = true
	default:
		l.unknown[etcDir+"/"+top] = true
	}
}

// info are the rows that name what the step leaves.
func (l servicesListing) info() []ServiceCheck {
	var out []ServiceCheck
	for _, row := range []struct {
		id, why string
		names   map[string]bool
	}{
		{"never-taken-over", "never taken over, they belong to the old server", l.never},
		{"other-steps", "not part of this step", l.elsewhere},
		{"not-covered", "not taken over, no step of the restore covers them", l.unknown},
	} {
		if len(row.names) > 0 {
			out = append(out, ServiceCheck{Path: row.id, Group: ServiceGroupInfo,
				Problem: row.why + ": " + strings.Join(slices.Sorted(maps.Keys(row.names)), ", ")})
		}
	}
	return out
}

func restoreServiceEntries(args []string) ([]string, error) {
	if len(args) == 0 || len(args) > maxRestoreEntries {
		return nil, Argf("name 1 to %d entries", maxRestoreEntries)
	}
	for _, p := range args {
		if err := checkRestorePath(p); err != nil {
			return nil, err
		}
		if servicesGroup(p) == "" {
			return nil, Argf("%s is no entry of this step", p)
		}
	}
	return unique(args), nil
}

func planBackupRestoreServices(args []string, _ []byte) (Plan, error) {
	name, t, snapshot, err := restoreSource(ActionBackupRestoreServices, args)
	if err != nil {
		return Plan{}, err
	}
	entries, err := restoreServiceEntries(args[2:])
	if err != nil {
		return Plan{}, err
	}
	return Plan{
		Sentence: fmt.Sprintf("From the snapshot %s of the backup target %s at %s, bring back %s. What is here and differs stays and is named; "+
			"replaced are only files that a package here still has unchanged, the time zone and language files and, when chosen, the host name, "+
			"each kept below %s. Own units that were enabled are enabled and started when their program is here. Firewall, SSH and the parts "+
			"that belong to the old server are never written. A certificate authority is added to what this server trusts, and "+
			"update-ca-certificates or update-ca-trust rebuilds its trust store. One that fails does not hold back the others.",
			snapshot, name, t.Repository(), strings.Join(entries, ", "), path.Join(replacedDir, snapshot)),
		Commands:      []Command{{Argv: append([]string{stepRestoreServices, name, snapshot}, entries...), Builtin: true}},
		NotReversible: "what is added, enabled and started is not taken back automatically; replaced files are kept below " + replacedDir,
		Live:          true,
		Seal:          sealRestoreStage,
		Capture:       func(context.Context) (json.RawMessage, error) { return nil, requireListedTarget(name) },
	}, nil
}

// serviceRestore is one run of the step.
type serviceRestore struct {
	restoreFrom
	listed  servicesListing
	backend string
	out     []RestoreOutcome
}

func (s *serviceRestore) done(id, status, reason string) {
	s.out = append(s.out, RestoreOutcome{ID: id, Status: status, Reason: reason})
}

// runRestoreServicesStep brings back one entry after the other; each gets its outcome. The crontabs come last, since
// they are extracted on their own.
func runRestoreServicesStep(ctx context.Context, c Command) ([]byte, error) {
	if len(c.Argv) < 4 {
		return nil, fmt.Errorf("built-in step %s has the wrong arguments", c.Argv[0])
	}
	entries, err := restoreServiceEntries(c.Argv[3:])
	if err != nil {
		return nil, err
	}
	f, err := newRestoreFrom(ActionBackupRestoreServices, c.Argv[1], c.Argv[2])
	if err != nil {
		return nil, err
	}
	s := &serviceRestore{restoreFrom: f, backend: pkgmgr.BackendName(restoreEnv())}
	if s.listed, err = f.listServices(ctx); err != nil {
		return nil, err
	}
	byGroup := map[string][]string{}
	for _, p := range entries {
		byGroup[servicesGroup(p)] = append(byGroup[servicesGroup(p)], p)
	}
	if err := s.restoreEtc(ctx, byGroup); err != nil {
		return formatOutcomes(s.out), err
	}
	if err := s.restoreCerts(ctx, byGroup[ServiceGroupCA]); err != nil {
		return formatOutcomes(s.out), err
	}
	if err := s.restoreCrontabs(ctx, byGroup[ServiceGroupCrontab]); err != nil {
		return formatOutcomes(s.out), err
	}
	return formatOutcomes(s.out), because("remove the private folder of the restore", os.RemoveAll(unpackStage))
}

// restoreEtc extracts /etc once, without what never comes back, and places the chosen entries from there.
func (s *serviceRestore) restoreEtc(ctx context.Context, byGroup map[string][]string) error {
	others := maps.Clone(byGroup)
	delete(others, ServiceGroupCrontab)
	delete(others, ServiceGroupCA)
	if len(others) == 0 {
		return nil
	}
	rules := copyRules{
		leaveOut: func(p string, _ os.FileMode) string { return foreignReason(p) },
		noRights: func(string) bool { return true },
	}
	if _, err := s.fetch(ctx, etcDir, rules); err != nil {
		return err
	}
	for _, step := range []struct {
		group string
		run   func(context.Context, string)
	}{
		{ServiceGroupCron, s.restoreSetting}, {ServiceGroupKernel, s.restoreSetting}, {ServiceGroupLocale, s.restoreSetting},
		{ServiceGroupSudo, s.restoreSudo}, {ServiceGroupHosts, s.restoreHosts}, {ServiceGroupHostname, s.restoreHostname},
		{ServiceGroupPackaged, s.restorePackaged}, {ServiceGroupWireGuard, s.restoreWireGuard},
	} {
		for _, p := range byGroup[step.group] {
			if err := ctx.Err(); err != nil {
				return err
			}
			step.run(ctx, p)
		}
	}
	s.restoreUnits(ctx, byGroup[ServiceGroupUnit])
	return nil
}
