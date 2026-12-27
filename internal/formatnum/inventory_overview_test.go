package formatnum

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// overview says where the storage overview of a service shows each store of the inventory: the service that
// reports it, the key it reports it under (a file or folder below its state folder), and the packages whose
// sources hold the key. A store that no overview shows has a Reason instead.
var overview = map[string]struct {
	Service, Key, Reason string
	Dirs                 []string
}{
	"notify.json":         {Service: "deploy", Key: "notify.json", Dirs: []string{"service"}},
	"notify-updates.json": {Service: "deploy", Key: "notify-updates.json", Dirs: []string{"service"}},
	"sources.json":        {Service: "deploy", Key: "sources.json", Dirs: []string{"service"}},
	"window.json":         {Service: "deploy", Key: "window.json", Dirs: []string{"service"}},
	"stack-limits.json":   {Service: "deploy", Key: "stack-limits.json", Dirs: []string{"service"}},
	"sizes.json":          {Service: "deploy", Key: "sizes.json", Dirs: []string{"service"}},
	"grants.json":         {Service: "deploy", Key: "grants.json", Dirs: []string{"service"}},
	"deploy/state.json":   {Service: "deploy", Key: "deploy/state.json", Dirs: []string{"service"}},

	"deploy/runs/<run>.log (first line)":               {Service: "deploy", Key: "deploy/runs", Dirs: []string{"service"}},
	"<stack>/<id>/meta.json":                           {Service: "deploy", Key: "backups", Dirs: []string{"service"}},
	"<owner>_<repo>.json":                              {Service: "deploy", Key: "changelog-cache", Dirs: []string{"service"}},
	"service-log/<id>.jsonl (first line)":              {Service: "deploy", Key: "service-log", Dirs: []string{"service"}},
	"deploylog <state>/audit/<day>.jsonl (every line)": {Service: "deploy", Key: "audit", Dirs: []string{"service"}},
	"auditlog <state>/audit/<day>.jsonl (every line)":  {Service: "host", Key: "logs", Dirs: []string{"hostservice"}},

	"proposals/<id>.json":                     {Service: "host", Key: "proposals", Dirs: []string{"hostservice"}},
	"proposal-commands.json":                  {Service: "host", Key: "proposal-commands.json", Dirs: []string{"hostservice"}},
	"handover/<id>/record.json":               {Service: "deploy", Key: "handover", Dirs: []string{"handover"}},
	"station-access.json":                     {Service: "deploy", Key: "station-access.json", Dirs: []string{"service"}},
	"notify-follow.json":                      {Service: "deploy", Key: "notify-follow.json", Dirs: []string{"notifier"}},
	"notify-follow-allow.json (host service)": {Service: "host", Key: "notify-follow-allow.json", Dirs: []string{"notifier"}},
	"notify-channels.json (host service)":     {Service: "host", Key: "notify-channels.json", Dirs: []string{"notifier"}},
	"usage-history.json":                      {Service: "host", Key: "usage-history.json", Dirs: []string{"hostservice", "host/usagehistory"}},
	"container-metrics.json":                  {Service: "deploy", Key: "container-metrics.json", Dirs: []string{"service", "containermetrics"}},
	"metrics.db (SQLite: application_id, then the migration history)": {Service: "host", Key: "metrics.db", Dirs: []string{"hostservice"}},
	"runtime.db (SQLite: application_id, then the migration history)": {Service: "deploy", Key: "runtime.db", Dirs: []string{"service", "runtimedb"}},
	"security.db (SQLite: the migration history)":                     {Service: "host", Key: "security.db", Dirs: []string{"hostservice", "host/securitystore"}},

	"/etc/qhost-deploy/window.json":                                                     {Reason: "a file below /etc, which no service keeps data in"},
	"/etc/qhost-deploy/display-name.json":                                               {Reason: "a file below /etc, which no service keeps data in"},
	"/etc/qhost-deploy/backup.json":                                                     {Reason: "a file below /etc, which no service keeps data in"},
	"/etc/qhost/profile/<layer>.origin.json":                                            {Reason: "a file below /etc, which no service keeps data in"},
	"profile-source.json":                                                               {Reason: "the one profile source with its last state, which its own commands show, not a store to size or trim"},
	"/etc/qhost/break-in-reaction.json":                                                 {Reason: "a file below /etc, which no service keeps data in"},
	"/var/lib/qhost-host/break-in-reactions/runs.json":                                  {Reason: "root alone reads it, and it holds the answered suspicions of one day"},
	"/run/qhost/known-origins.json (host service)":                                      {Reason: "a list below /run of the known addresses, which the storage of the security watch counts"},
	"/etc/qhost/areas.json":                                                             {Reason: "a file below /etc, which no service keeps data in"},
	"/etc/qhost-deploy/station-couplings.json":                                          {Reason: "a file below /etc, which no service keeps data in"},
	"/etc/qhost/station-permissions.json":                                               {Reason: "a file below /etc, which no service keeps data in"},
	"/etc/qhost/schedule.json":                                                          {Reason: "a file below /etc, which no service keeps data in"},
	"/var/spool/qhost-events/<instance>/<time>-<id>.json":                               {Reason: "events a deploy instance hands to the host service, removed once read; no state folder"},
	"notify-import.json (host service, handed over by the update)":                      {Reason: "handed over once by an update and removed by the host service when it took the channels"},
	"networks/<source>/<stack>.yml (a compose file; the number is its top-level field)": {Reason: "one small file per joined stack, shown with the join of that stack, not as storage"},
	"/etc/qhost-hook/config.json":                                                       {Reason: "a file below /etc, which no service keeps data in"},
	".qatlas/qhost/<stack>.yaml":                                                        {Reason: "the settings of a stack live in its stack folder, not in a state folder"},
	".qatlas/qhost/<stack>.yaml (format 1, read and upgraded)":                          {Reason: "the settings of a stack live in its stack folder, not in a state folder"},
	"reboot-notified (host service)":                                                    {Reason: "one boot ID, a marker that holds no data to size or trim"},
	"host-alerts.json (host service)":                                                   {Reason: "the services reported as failed and the second of the last kill, a few lines that no list or storage view shows"},
	"backup-notified.json (host service)":                                               {Reason: "the end of the last backup result reported, one number that no list or storage view shows"},
	"backup-check-notified.json (host service)":                                         {Reason: "the end of the last result of the weekly check reported, one number that no list or storage view shows"},
	"resource-alerts.json":                                                              {Reason: "the thresholds of the resource alerts, a few numbers that the commands show, not a store to size or trim"},
	"resource-alerts-state.json":                                                        {Reason: "the situations already reported, a few lines that no list or storage view shows"},
	"station-orders/<number>.json":                                                      {Service: "deploy", Key: "station-orders", Dirs: []string{"service"}},
	"station-orders/removed-until.json":                                                 {Service: "deploy", Key: "station-orders", Dirs: []string{"service"}},
	"journal/<id>.json":                                                                 {Reason: "the journal is below /var/lib/qhost-host, root 0700, which no service may read"},
	"restore-host/progress.json":                                                        {Reason: "the progress of one restore in the folder of the host changes, which only root reads"},
	"restore-accounts/<snapshot>.json":                                                  {Reason: "in the folder of the host changes, which only root reads"},
	"stacks-repo.json (earlier format, read for the transition)":                        {Reason: "a format of an earlier release that is only read"},
	"control-pairings.json":                                                             {Reason: "the hosts this instance is coupled to; no list or storage view shows them yet"},
	"removals/<stack>.json":                                                             {Reason: "the record of an unfinished removal, a few lines that go when the removal is complete"},
	"dumps/result.json":                                                                 {Reason: "the last dump of each database and the result of the run, replaced by the next run; no storage view lists it yet"},
	"/var/lib/qhost-backup/dumps (host service)":                                        {Reason: "a summary of the last dumps that the backup unit hands to the host service, a few lines that no list or storage view shows"},
	"engines.json of the last backup and of the running one":                            {Reason: "a record of a few lines for the restore on another host, which the regular backup keeps for root only and no service can read"},
	"<file>.tar.age (manifest.json, its first entry)":                                   {Reason: "a file the admin names and carries to another host, not in a state folder"},
	"control-key.json":                                                                  {Reason: "the permanent SSH key of this instance as a control station; it is never listed or measured"},
	"control-moves.json":                                                                {Reason: "the last moves of stacks between coupled hosts, at most 20; no storage view shows them"},
	"control-backup-keys.json":                                                          {Reason: "the backup keys of the coupled hosts, encrypted; nothing trims them, because a key is needed just when its host is lost"},
	"~/.qatlas/qhost/control/document (encrypted)":                                      {Reason: "the own control station of a person, in the home folder, which no service reads"},
	"/etc/qhost/backup-keys.json":                                                       {Reason: "a file below /etc, which no service keeps data in"},
	"/var/lib/qhost-aide/result.json (host service)":                                    {Reason: "the last result of a unit of the system, one file that each run replaces, which the host service only reads"},
	"/var/lib/qhost-aide/open.json":                                                     {Reason: "one file for root only, which each run of a unit of the system replaces and no service can read"},
	"/var/lib/qhost-aide/known.json.gz":                                                 {Reason: "one file for root only, which each run of a unit of the system replaces and no service can read"},
	"/var/lib/qhost-program-check/result.json (host service)":                           {Reason: "the last result of a unit of the system, one file that each run replaces, which the host service only reads"},
	"control-escrow-key.json":                                                           {Reason: "the key this instance reads the backup keys of its coupled hosts with; it is never listed or measured"},
}

// stringLiterals returns every string literal of the non-test sources in the packages below internal/.
func stringLiterals(t *testing.T, dirs []string) map[string]bool {
	t.Helper()
	out := map[string]bool{}
	for _, dir := range dirs {
		files, err := filepath.Glob(filepath.Join("..", filepath.FromSlash(dir), "*.go"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range files {
			if strings.HasSuffix(path, "_test.go") {
				continue
			}
			f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			ast.Inspect(f, func(n ast.Node) bool {
				if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					out[strings.Trim(lit.Value, "\"`")] = true
				}
				return true
			})
		}
	}
	return out
}

// Every store of the inventory shows in the storage overview of the service that keeps it, or is named here
// with the reason no overview can show it. A new store needs a line in overview.
func TestEveryStoreOfTheInventoryIsInAnOverviewOrExcused(t *testing.T) {
	seen := map[string]bool{}
	for _, s := range stores {
		// The two action logs share a file name, so they are told apart by their package.
		name := s.File
		if _, ok := overview[s.Package+" "+s.File]; ok {
			name = s.Package + " " + s.File
		}
		seen[name] = true
		o, ok := overview[name]
		switch {
		case !ok:
			t.Errorf("%s is neither in a storage overview nor excused", s.File)
		case o.Reason != "" && o.Key != "":
			t.Errorf("%s has a key and a reason", s.File)
		case o.Reason == "" && !stringLiterals(t, o.Dirs)[o.Key]:
			t.Errorf("%s: the key %q is not in the sources of %s", s.File, o.Key, strings.Join(o.Dirs, ", "))
		case o.Reason == "" && !slices.Contains([]string{"host", "deploy"}, o.Service):
			t.Errorf("%s: unknown service %q", s.File, o.Service)
		}
	}
	for file := range overview {
		if !seen[file] {
			t.Errorf("overview names %s, which is not in the inventory", file)
		}
	}
}
