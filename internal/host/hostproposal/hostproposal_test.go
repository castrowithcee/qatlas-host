package hostproposal

import (
	"crypto/ed25519"
	"crypto/rand"
	"encoding/json"
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/host/hostadmin"
	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostservices"
	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// checker builds the production actions on a host whose files do not exist, so any read of the host would fail.
func checker(t *testing.T) Checker {
	t.Helper()
	missing := filepath.Join(t.TempDir(), "missing")
	accounts := hostadmin.NewHost(true)
	accounts.PasswdPath, accounts.GroupPath, accounts.ShadowPath = missing+"/passwd", missing+"/group", missing+"/shadow"
	r := hostchange.NewRegistry()
	if err := hostchange.RegisterUserActions(r, hostchange.UserHost{Accounts: accounts, GShadow: missing + "/gshadow",
		HomeBase: "/home", MailDir: missing + "/mail", Proc: missing + "/proc"}); err != nil {
		t.Fatal(err)
	}
	if err := hostchange.RegisterFolderActions(r, hostchange.FolderHost{Accounts: accounts}); err != nil {
		t.Fatal(err)
	}
	if err := hostchange.RegisterFileActions(r); err != nil {
		t.Fatal(err)
	}
	if err := hostchange.RegisterServiceActions(r, hostservices.Reader{}); err != nil {
		t.Fatal(err)
	}
	if err := hostchange.RegisterSSHActions(r, hostchange.SSHHost{Accounts: accounts}); err != nil {
		t.Fatal(err)
	}
	if err := hostchange.RegisterFirewallActions(r, hostchange.FirewallHost{}); err != nil {
		t.Fatal(err)
	}
	if err := hostchange.RegisterSSHExternalActions(r, hostchange.VPNHost{Firewall: hostchange.FirewallHost{}}); err != nil {
		t.Fatal(err)
	}
	debian := pkgmgr.Env{FS: fstest.MapFS{"etc/os-release": {Data: []byte("ID=debian\n")}}}
	if err := hostchange.RegisterPackageActions(r, debian); err != nil {
		t.Fatal(err)
	}
	reg, err := recipes.NewRegistry("demo-package")
	if err != nil {
		t.Fatal(err)
	}
	if err := hostchange.RegisterRecipeActions(r, hostchange.RecipeHost{Env: debian, Recipes: reg}); err != nil {
		t.Fatal(err)
	}
	if err := hostchange.RegisterAutoUpdateActions(r, hostchange.AutoHost{Env: debian}); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(hostchange.RegisterSessionActions(r, hostchange.LoginHost{}), hostchange.RegisterAddressActions(r, hostchange.AddressHost{})); err != nil {
		t.Fatal(err)
	}
	if err := errors.Join(hostchange.RegisterRouteActions(r), hostchange.RegisterBackupRunActions(r, hostchange.BackupHost{Root: missing, Env: debian})); err != nil {
		t.Fatal(err)
	}
	return New(r)
}

// at keeps an address-like key comment out of the source as a literal.
const at = "@"

func testKey(t *testing.T, comment string) string {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	key, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return strings.TrimSpace(string(ssh.MarshalAuthorizedKey(key))) + " " + comment
}

func TestProposableActionsPass(t *testing.T) {
	c := checker(t)
	key := testKey(t, "demo"+at+"example.test")
	for name, tc := range map[string]struct {
		action     string
		args, keys []string
	}{
		"create with docker, group and key": {hostchange.ActionUserCreate, []string{"demo-new", "docker", "group=demo-team"}, []string{"  " + key + "  "}},
		"create without key":                {hostchange.ActionUserCreate, []string{"demo-new"}, nil},
		"add key":                           {hostchange.ActionUserAddKey, []string{"demo-user"}, []string{key}},
		"enable":                            {hostchange.ActionUserEnable, []string{"demo-user"}, nil},
		"docker":                            {hostchange.ActionUserSetDocker, []string{"demo-user", "on"}, nil},
		"members of another group":          {hostchange.ActionGroupSetMembers, []string{"docker", "+demo-user", "-demo-old"}, nil},
		"folder":                            {hostchange.ActionFolderSetPermissions, []string{"/srv/demo", "demo-user", "demo-team", "read-write", "read", "nothing"}, nil},
		"folder acl":                        {hostchange.ActionFolderSetACL, []string{"/srv/demo", "access:user:demo-user=r-x", "default:group:demo-team=remove", "recursive"}, nil},
		"service start":                     {hostchange.ActionServiceStart, []string{"demo-web.service"}, nil},
		"service restart":                   {hostchange.ActionServiceRestart, []string{"demo-web.service"}, nil},
		"packages refresh":                  {hostchange.ActionPackagesRefresh, nil, nil},
		"packages upgrade":                  {hostchange.ActionPackagesUpgrade, nil, nil},
		"packages upgrade security":         {hostchange.ActionPackagesUpgradeSecurity, []string{"demo-lib"}, nil},
		"recipe install":                    {hostchange.ActionRecipeInstall, []string{"test-tool", "greeting=hi", "mode=loud"}, nil},
		"recipe configure":                  {hostchange.ActionRecipeConfigure, []string{"test-tool", "mode=quiet"}, nil},
		"recipe remove":                     {hostchange.ActionRecipeRemove, []string{"test-tool"}, nil},
		"ssh hardening":                     {hostchange.ActionSSHHarden, nil, nil},
		"ssh port":                          {hostchange.ActionSSHPort, []string{"23456"}, nil},
		"ssh port finish":                   {hostchange.ActionSSHPortFinish, []string{"23456"}, nil},
		"ssh open external":                 {hostchange.ActionSSHOpenExternal, []string{"10.99.0.0/24"}, nil},
		"firewall open":                     {hostchange.ActionFirewallOpen, []string{"8080", "tcp", "web server of the demo shop"}, nil},
		"firewall close":                    {hostchange.ActionFirewallClose, []string{"8080", "tcp"}, nil},
		"route add":                         {hostchange.ActionRouteAdd, []string{"app.example.org", "acme", "stack", "shop", "web", "8080"}, nil},
		"route remove":                      {hostchange.ActionRouteRemove, []string{"app.example.org"}, nil},
		"firewall for containers":           {hostchange.ActionFirewallContainers, nil, nil},
		"netbird install":                   {hostchange.ActionRecipeInstall, []string{"netbird", "management-url=https://netbird.example.org"}, nil},
		"tailscale install":                 {hostchange.ActionRecipeInstall, []string{"tailscale", "login-server=https://headscale.example.org"}, nil},
		"crowdsec collections":              {hostchange.ActionRecipeConfigure, []string{"crowdsec", "collections=ssh"}, nil},
		"automatic updates without restart": {hostchange.ActionUpdatesAutoSetup, []string{"security", "no-reboot", "mon,tue", "03:00", "local", "install"}, nil},
		"regular backup on":                 {hostchange.ActionBackupEnable, []string{"disk", "mon,tue", "01:00", "local"}, nil},
		"end of a session":                  {hostchange.ActionSessionEnd, []string{"demo-user", "42", "2026-01-02T15:04:05.123456Z"}, nil},
		"block of an address":               {hostchange.ActionAddressBlock, []string{"192.0.2.7", "24h"}, nil},
		"regular backup now":                {hostchange.ActionBackupRun, nil, nil},
	} {
		keys, err := c.Check(tc.action, tc.args, tc.keys)
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		if len(tc.keys) > 0 && (len(keys) != 1 || keys[0] != key) {
			t.Errorf("%s: keys %q, want the canonical line", name, keys)
		}
	}
}

func TestHandingTheBackupKeysToControlStationsIsNoProposal(t *testing.T) {
	if _, err := checker(t).Check(hostchange.ActionBackupKeepKeys, nil, nil); err == nil || !strings.Contains(err.Error(), "cannot be proposed") {
		t.Fatalf("err %v", err)
	}
}

func TestAProposalNeverGivesUpAChangeMadeByHand(t *testing.T) {
	option := hostchange.FileChange{Path: "/etc/demo.conf", Version: strings.Repeat("0", 32)}.Option()
	for action, args := range map[string][]string{
		hostchange.ActionRecipeConfigure: {"fail2ban", option}, hostchange.ActionRecipeRemove: {"fail2ban", option},
		hostchange.ActionRecipeInstall: {"fail2ban", option}, hostchange.ActionProxySwitch: {"caddy", option},
	} {
		if _, err := checker(t).Check(action, args, nil); err == nil || !strings.Contains(err.Error(), "cannot be proposed with the option --replace-changed") {
			t.Errorf("%s: %v", action, err)
		}
	}
}

func TestRefusedProposals(t *testing.T) {
	c := checker(t)
	key := testKey(t, "demo"+at+"example.test")
	for name, tc := range map[string]struct {
		action     string
		args, keys []string
		want       string
	}{
		"firewall open without a reason": {hostchange.ActionFirewallOpen, []string{"8080", "tcp"}, nil, "needs a port, a protocol"},
		"firewall open blank reason":     {hostchange.ActionFirewallOpen, []string{"8080", "tcp", " "}, nil, "reason is required"},
		"ssh close external":             {hostchange.ActionSSHCloseExternal, []string{"10.99.0.0/24"}, nil, "cannot be proposed"},
		"set-admin":                      {hostchange.ActionUserSetAdmin, []string{"demo-user", "on"}, nil, "cannot be proposed"},
		"set-password":                   {hostchange.ActionUserSetPassword, []string{"demo-user"}, nil, "cannot be proposed"},
		"backup add target":              {hostchange.ActionBackupAddTarget, []string{"disk", "local", "path=/srv/backup"}, nil, "cannot be proposed"},
		"backup show key":                {hostchange.ActionBackupShowKey, []string{"disk"}, nil, "cannot be proposed"},
		"backup check target":            {hostchange.ActionBackupCheckTarget, []string{"disk"}, nil, "cannot be proposed"},
		"backup remove target":           {hostchange.ActionBackupRemoveTarget, []string{"disk"}, nil, "cannot be proposed"},
		"end-processes":                  {hostchange.ActionUserEndProcesses, []string{"demo-user"}, nil, "cannot be proposed"},
		"file write":                     {hostchange.ActionFileWrite, []string{"/srv/demo/app.conf"}, nil, "cannot be proposed"},
		"file create folder":             {hostchange.ActionFileCreateFolder, []string{"/srv/demo/data"}, nil, "cannot be proposed"},
		"file rename":                    {hostchange.ActionFileRename, []string{"/srv/demo/a", "/srv/demo/b"}, nil, "cannot be proposed"},
		"file copy":                      {hostchange.ActionFileCopy, []string{"/srv/demo/a", "/srv/demo/b"}, nil, "cannot be proposed"},
		"file remove":                    {hostchange.ActionFileRemove, []string{"/srv/demo/a"}, nil, "cannot be proposed"},
		"folder acl with permanent":      {hostchange.ActionFolderSetACL, []string{"/srv/demo", "access:user:demo-user=r-x", "permanent"}, nil, "option permanent"},
		"folder acl with a key":          {hostchange.ActionFolderSetACL, []string{"/srv/demo", "access:user:demo-user=r-x"}, []string{key}, "takes no SSH key"},
		"service stop":                   {hostchange.ActionServiceStop, []string{"demo-web.service"}, nil, "cannot be proposed"},
		"host reboot":                    {hostchange.ActionHostReboot, nil, nil, "cannot be proposed"},
		"service enable":                 {hostchange.ActionServiceEnable, []string{"demo-web.service"}, nil, "cannot be proposed"},
		"service disable":                {hostchange.ActionServiceDisable, []string{"demo-web.service"}, nil, "cannot be proposed"},
		"service of qhost":               {hostchange.ActionServiceRestart, []string{"qhost.service"}, nil, "managed by qhost itself"},
		"create with admin switch":       {hostchange.ActionUserCreate, []string{"demo-new", "admin"}, nil, "admin switch"},
		"create with admin later":        {hostchange.ActionUserCreate, []string{"demo-new", "docker", "admin"}, nil, "admin switch"},
		"delete with permanent":          {hostchange.ActionUserDelete, []string{"demo-user", "permanent"}, nil, "option permanent"},
		"lock with permanent":            {hostchange.ActionUserLock, []string{"demo-user", "permanent"}, nil, "option permanent"},
		"group delete permanent":         {hostchange.ActionGroupDelete, []string{"demo-group", "permanent"}, nil, "option permanent"},
		"automatic updates with restart": {hostchange.ActionUpdatesAutoSetup, []string{"all", "reboot", "mon", "03:00", "local"}, nil, "automatic restart"},
		"unknown action":                 {"user.make-root", []string{"demo-user"}, nil, "unknown action"},
		"argument outside schema":        {hostchange.ActionUserCreate, []string{"demo-new", "--shell=/bin/sh"}, nil, "do not fit"},
		"invalid name":                   {hostchange.ActionUserLock, []string{"Demo;rm"}, nil, "do not fit"},
		"too many arguments":             {hostchange.ActionUserEnable, []string{"demo-user", "demo-other"}, nil, "do not fit"},
		"sudo members added":             {hostchange.ActionGroupSetMembers, []string{hostadmin.GroupAdmin, "+demo-user"}, nil, "members of sudo"},
		"sudo members removed":           {hostchange.ActionGroupSetMembers, []string{hostadmin.GroupAdmin, "-demo-user"}, nil, "members of sudo"},
		"qhost members added":            {hostchange.ActionGroupSetMembers, []string{hostadmin.GroupQhost, "+demo-user"}, nil, "members of qhost"},
		"qhost members removed":          {hostchange.ActionGroupSetMembers, []string{hostadmin.GroupQhost, "-demo-user"}, nil, "members of qhost"},
		"sudo as further group":          {hostchange.ActionUserAddGroups, []string{"demo-user", hostadmin.GroupAdmin}, nil, "do not fit"},
		"key that is no key":             {hostchange.ActionUserAddKey, []string{"demo-user"}, []string{"demo-not-a-key"}, "public key"},
		"private key text":               {hostchange.ActionUserAddKey, []string{"demo-user"}, []string{"-----BEGIN OPENSSH " + "PRIVATE KEY-----"}, "public key"},
		"key with options":               {hostchange.ActionUserAddKey, []string{"demo-user"}, []string{`command="/bin/sh" ` + key}, "options"},
		"add-key without key":            {hostchange.ActionUserAddKey, []string{"demo-user"}, nil, "exactly one"},
		"add-key with two keys":          {hostchange.ActionUserAddKey, []string{"demo-user"}, []string{key, testKey(t, "two")}, "exactly one"},
		"key on an action without":       {hostchange.ActionUserLock, []string{"demo-user"}, []string{key}, "takes no SSH key"},
		"same key twice":                 {hostchange.ActionUserCreate, []string{"demo-new"}, []string{key, key}, "twice"},
		"system path unacknowledged":     {hostchange.ActionFolderSetPermissions, []string{"/etc/demo", "root", "root", "read-write", "read", "nothing"}, nil, "system path"},
	} {
		_, err := c.Check(tc.action, tc.args, tc.keys)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err %v, want %q", name, err, tc.want)
		}
	}
}

func TestRefusedRegularBackupProposals(t *testing.T) {
	c := checker(t)
	for name, tc := range map[string]struct {
		action string
		args   []string
		want   string
	}{
		"settings": {hostchange.ActionBackupSettings, []string{"include=/data", "keep-daily=7", "keep-weekly=4", "keep-monthly=12"}, "cannot be proposed"},
		"off":      {hostchange.ActionBackupDisable, nil, "cannot be proposed"},
		"adopt": {hostchange.ActionBackupAdopt, []string{"0123456789ab", "restic", "cron", "/etc/crontab", "disk", "mon", "01:00", "UTC",
			"local", "path=/srv/backup"}, "cannot be proposed"},
		"bad time": {hostchange.ActionBackupEnable, []string{"disk", "mon", "25:00", "local"}, "do not fit"},
	} {
		if _, err := c.Check(tc.action, tc.args, nil); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err %v, want %q", name, err, tc.want)
		}
	}
}

func TestRefusedRecipeProposals(t *testing.T) {
	c := checker(t)
	for name, tc := range map[string]struct {
		action string
		args   []string
		want   string
	}{
		"recipe take-over":            {hostchange.ActionRecipeTakeOver, []string{"test-tool"}, "cannot be proposed"},
		"recipe tmux config":          {hostchange.ActionRecipeTmuxConfig, []string{"system", "base"}, "cannot be proposed"},
		"recipe secret setting":       {hostchange.ActionRecipeInstall, []string{"test-tool", "token=demo-secret-value"}, "vault"},
		"tailscale auth key":          {hostchange.ActionRecipeInstall, []string{"tailscale", "auth-key=tskey-auth-example0123456789"}, "vault"},
		"netbird setup key":           {hostchange.ActionRecipeInstall, []string{"netbird", "setup-key=example-setup-key-0123456789"}, "vault"},
		"tailscale plain http server": {hostchange.ActionRecipeConfigure, []string{"tailscale", "login-server=http://hs.example.org"}, "do not fit"},
		"recipe unknown":              {hostchange.ActionRecipeInstall, []string{"no-such-recipe"}, "not a recipe"},
		"recipe bad choice":           {hostchange.ActionRecipeConfigure, []string{"test-tool", "mode=--force"}, "do not fit"},
		"recipe remove with setting":  {hostchange.ActionRecipeRemove, []string{"test-tool", "mode=loud"}, "do not fit"},
		"crowdsec install":            {hostchange.ActionRecipeInstall, []string{"crowdsec"}, "key in the vault"},
		"crowdsec remove":             {hostchange.ActionRecipeRemove, []string{"crowdsec"}, "key in the vault"},
	} {
		_, err := c.Check(tc.action, tc.args, nil)
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err %v, want %q", name, err, tc.want)
		}
	}
}

func TestPlanCarriesThePasswordAndTheProposedKeys(t *testing.T) {
	c := checker(t)
	key := testKey(t, "demo"+at+"example.test")
	plan, secret, err := c.Plan(hostchange.ActionUserCreate, []string{"demo-new", "docker"}, []string{key}, "demo-initial-1")
	if err != nil {
		t.Fatal(err)
	}
	var in hostchange.CreateInput
	if err := json.Unmarshal(secret, &in); err != nil || in.Password != "demo-initial-1" || len(in.Keys) != 1 || in.Keys[0] != key {
		t.Fatalf("secret %+v, %v", in, err)
	}
	shown := plan.Sentence
	for _, cmd := range plan.Commands {
		shown += cmd.Display()
	}
	if strings.Contains(shown, "demo-initial-1") || !strings.Contains(shown, "<password>") || !strings.Contains(shown, "SHA256:") {
		t.Fatalf("shown %q", shown)
	}
	view, err := c.View(hostchange.ActionUserAddKey, []string{"demo-user"}, []string{key})
	if err != nil || len(view.Commands) != 1 || !strings.Contains(view.Sentence, "SHA256:") {
		t.Fatalf("view %+v, %v", view, err)
	}
	if !NeedsPassword(hostchange.ActionUserCreate) || NeedsPassword(hostchange.ActionUserAddKey) {
		t.Fatal("NeedsPassword")
	}
}

// On a system whose admin group is wheel, a proposal that changes its members is refused, and sudo is an ordinary group.
func TestProposalRefusesTheAdminGroupOfTheSystem(t *testing.T) {
	old := hostadmin.GroupAdmin
	hostadmin.GroupAdmin = "wheel"
	t.Cleanup(func() { hostadmin.GroupAdmin = old })
	_, err := checker(t).Check(hostchange.ActionGroupSetMembers, []string{"wheel", "+demo-user"}, nil)
	if err == nil || !strings.Contains(err.Error(), "members of wheel") {
		t.Errorf("wheel members: %v", err)
	}
}

func TestSecurityAcceptActionsCanBeProposed(t *testing.T) {
	c := Default()
	if _, err := c.Check(hostchange.ActionSecurityAccept, []string{"ssh.password", "demo host is behind a VPN"}, nil); err != nil {
		t.Error(err)
	}
	if _, err := c.Check(hostchange.ActionSecurityUnaccept, []string{"ssh.password"}, nil); err != nil {
		t.Error(err)
	}
}

func TestARecipeForAnotherHostIsRefusedOnlyForWhatItNeeds(t *testing.T) {
	for _, name := range recipes.Default().Names() {
		_, err := Default().Check(hostchange.ActionRecipeInstall, []string{name}, nil)
		if got := recipes.CheckElsewhereSettings(name, nil, false); got == nil && err != nil {
			t.Errorf("%s passes here, but a host refuses it: %v", name, err)
		}
	}
	if err := recipes.CheckElsewhereSettings("crowdsec", nil, false); err == nil || !strings.Contains(err.Error(), "key in the vault") {
		t.Errorf("crowdsec: %v", err)
	}
	for _, name := range []string{"restic", "a-recipe-of-a-newer-version"} {
		if err := recipes.CheckElsewhereSettings(name, nil, false); err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestTheUpdateAndRecipeProposalsAControlStationSends(t *testing.T) {
	for _, c := range []struct {
		action string
		args   []string
		ok     bool
	}{
		{"packages.refresh", nil, true},
		{"packages.upgrade-security", nil, false},
		{"recipe.configure", []string{"caddy", "acme-email="}, true},
		{"recipe.configure", []string{"caddy", "colour=blue"}, false},
	} {
		if _, err := Default().Check(c.action, c.args, nil); (err == nil) != c.ok {
			t.Errorf("%s %q: %v", c.action, c.args, err)
		}
	}
}

func TestOnlyTheAskingStationProposesAnotherDevice(t *testing.T) {
	c := Default()
	blob := strings.Fields(testKey(t, ""))[1]
	args := hostchange.Admission{ID: "laptop", Role: hostchange.StationRoleRead, Key: blob, By: "office"}.Args()
	if a, err := c.CheckDevice("office", hostchange.ActionControlAdmit, args, nil); err != nil || a.ID != "laptop" || a.Key != blob {
		t.Fatalf("%+v, %v", a, err)
	}
	if _, err := c.Check(hostchange.ActionControlAdmit, args, nil); err == nil || !strings.Contains(err.Error(), "cannot be proposed") {
		t.Errorf("as a change of the host: %v", err)
	}
	for name, err := range map[string]error{
		"user of the host": second(c.CheckDevice("", hostchange.ActionControlAdmit, args, nil)),
		"other station":    second(c.CheckDevice("desk", hostchange.ActionControlAdmit, args, nil)),
		"other action":     second(c.CheckDevice("office", hostchange.ActionUserLock, []string{"demo-user"}, nil)),
		"keys":             second(c.CheckDevice("office", hostchange.ActionControlAdmit, args, []string{"x"})),
		"higher role":      second(c.CheckDevice("office", hostchange.ActionControlAdmit, []string{"laptop", "admin", blob, "office"}, nil)),
	} {
		if err == nil {
			t.Errorf("%s passed", name)
		}
	}
}

func second(_ hostchange.Admission, err error) error { return err }
