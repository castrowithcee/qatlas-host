package packaging

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/hostvault"
	"github.com/castrowithcee/qatlas-host/internal/release"
	"github.com/castrowithcee/qatlas-kit/release/installer"
	"github.com/castrowithcee/qatlas-kit/release/releasebuild"
	"github.com/castrowithcee/qatlas-kit/sysservice"
	"golang.org/x/crypto/ssh"
)

const (
	program   = "qhost"
	namespace = "qhost-release"
	repoRoot  = ".."
)

func readFile(t *testing.T, name string) []byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(repoRoot, filepath.FromSlash(name)))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func loadConfig(t *testing.T) releasebuild.Config {
	t.Helper()
	c, err := releasebuild.LoadConfig(filepath.Join(repoRoot, "release.json"))
	if err != nil {
		t.Fatal(err)
	}
	if c.Service == nil {
		t.Fatal("release.json has no service section")
	}
	return c
}

const deployService = "qhost-deploy"

func TestHostUnitPassesKitValidation(t *testing.T) {
	c := loadConfig(t)
	unit := readFile(t, c.Service.Unit)
	rules := sysservice.UnitRules{Program: program, Groups: c.Service.Groups, WritableConfig: c.Service.WritableConfig}
	if err := sysservice.ValidateUnit(unit, rules); err != nil {
		t.Fatal(err)
	}
}

func TestEmbeddedDeployUnitIsTheShippedFile(t *testing.T) {
	if string(DeployUnit) != string(readFile(t, "packaging/qhost-deploy.service")) {
		t.Fatal("the embedded deploy unit differs from packaging/qhost-deploy.service")
	}
}

func unitLines(unit []byte) map[string]bool {
	lines := map[string]bool{}
	for _, l := range strings.Split(string(unit), "\n") {
		lines[strings.TrimSpace(l)] = true
	}
	return lines
}

// The host service refuses to start unless /run/qhost belongs to qhost:qhost without access for others, so the
// unit must ask systemd for exactly that. It never has the container engine's group.
func TestHostUnitMeetsRuntimeDirectoryContract(t *testing.T) {
	lines := unitLines(readFile(t, loadConfig(t).Service.Unit))
	for _, want := range []string{
		"ExecStart=/usr/local/bin/qhost run",
		"User=qhost",
		"Group=qhost",
		"RuntimeDirectory=qhost",
		"RuntimeDirectoryMode=0750",
		"StateDirectory=qhost",
		"StateDirectoryMode=0700",
		"NoNewPrivileges=yes",
		"ProtectSystem=strict",
		// The parent of the drop folders of the instances: the host service removes the events it picked up.
		"ReadWritePaths=-/var/spool",
		// The channels of the control stations; each directory exists only once its account is set up.
		"ReadWritePaths=-/run/qhost-control",
		"ReadWritePaths=-/run/qhost-control-propose",
	} {
		if !lines[want] {
			t.Errorf("host unit lacks the line %q", want)
		}
	}
	for l := range lines {
		if strings.HasPrefix(l, "ReadWritePaths=") && l != "ReadWritePaths=-/var/spool" && l != "ReadWritePaths=-/run/qhost-control" &&
			l != "ReadWritePaths=-/run/qhost-control-propose" {
			t.Errorf("host unit names a writable path: %q", l)
		}
		if strings.HasPrefix(l, "SupplementaryGroups=") || strings.Contains(l, "docker.service") {
			t.Errorf("host unit has the line %q", l)
		}
	}
}

// The helper writes the key files of the control stations and nothing else.
func TestHelperUnitOpensOnlyTheKeyFoldersOfTheControlStations(t *testing.T) {
	var got []string
	for _, l := range strings.Split(string(HelperServiceUnit), "\n") {
		if strings.HasPrefix(l, "ReadWritePaths=") {
			got = append(got, l)
		}
	}
	if want := []string{"ReadWritePaths=-/var/lib/qhost-control/.ssh", "ReadWritePaths=-/var/lib/qhost-control-propose/.ssh"}; !slices.Equal(got, want) {
		t.Fatalf("writable paths %q, want %q", got, want)
	}
}

// The station runner is root for orders that come from outside: it writes its two folders only, has no capability and
// no network, and nobody but the host service and root may connect.
func TestStationRunnerUnitsOpenAsLittleAsTheRunnerNeeds(t *testing.T) {
	socket, service := unitLines(StationRunnerSocketUnit), unitLines(StationRunnerServiceUnit)
	for _, want := range []string{"Accept=yes", "SocketUser=qhost", "SocketGroup=qhost", "SocketMode=0600"} {
		if !socket[want] {
			t.Errorf("the socket has no %s", want)
		}
	}
	for _, want := range []string{"StandardInput=socket", "StandardError=journal", "CapabilityBoundingSet=", "NoNewPrivileges=yes", "ProtectSystem=strict",
		"PrivateNetwork=yes", "RestrictAddressFamilies=AF_UNIX", "StateDirectory=qhost-host/journal qhost-host/station-orders", "StateDirectoryMode=0700"} {
		if !service[want] {
			t.Errorf("the service has no %s", want)
		}
	}
	for l := range service {
		if strings.HasPrefix(l, "ReadWritePaths=") || strings.HasPrefix(l, "User=") || strings.HasPrefix(l, "AmbientCapabilities=") {
			t.Errorf("the service has %s", l)
		}
	}
}

// The reaction is root for a suspicion that a service without root names. It reaches nothing but this host, writes the jail
// of the block and the database of CrowdSec beside its own two folders, and keeps the one capability nft needs to read.
func TestBreakInReactionUnitsOpenAsLittleAsTheBlockingToolsAllow(t *testing.T) {
	socket, service := unitLines(BreakInReactionSocketUnit), unitLines(BreakInReactionServiceUnit)
	for _, want := range []string{"ListenStream=/run/qhost-break-in-reaction.sock", "Accept=yes", "SocketUser=qhost", "SocketGroup=qhost", "SocketMode=0600"} {
		if !socket[want] {
			t.Errorf("the socket has no %s", want)
		}
	}
	for _, want := range []string{"ExecStart=/usr/local/bin/qhost break-in-reaction", "StandardInput=socket", "StandardError=journal", "CapabilityBoundingSet=CAP_NET_ADMIN",
		"NoNewPrivileges=yes", "ProtectSystem=strict", "ProtectHome=yes", "IPAddressDeny=any", "IPAddressAllow=localhost", "SupplementaryGroups=qhost",
		"StateDirectory=qhost-host/journal qhost-host/break-in-reactions", "StateDirectoryMode=0700", "SystemCallFilter=@system-service"} {
		if !service[want] {
			t.Errorf("the service has no %s", want)
		}
	}
	var paths []string
	for l := range service {
		if strings.HasPrefix(l, "ReadWritePaths=") {
			paths = append(paths, l)
		}
		if strings.HasPrefix(l, "User=") || strings.HasPrefix(l, "AmbientCapabilities=") {
			t.Errorf("the service has %s", l)
		}
	}
	slices.Sort(paths)
	if want := []string{"ReadWritePaths=-/etc/fail2ban", "ReadWritePaths=-/var/lib/crowdsec/data"}; !slices.Equal(paths, want) {
		t.Errorf("writable paths %q", paths)
	}
}

// The runner with network runs package scripts as root, so what it keeps is little; what it leaves out has its reason in
// the unit. A package run must not be ended in the middle, neither by needrestart nor by a shutdown.
func TestStationRunnerWithNetworkKeepsWhatPackagesAllow(t *testing.T) {
	socket, service := unitLines(StationRunnerNetSocketUnit), unitLines(StationRunnerNetServiceUnit)
	for _, want := range []string{"ListenStream=/run/qhost-station-runner-net.sock", "Accept=yes", "SocketUser=qhost", "SocketGroup=qhost", "SocketMode=0600"} {
		if !socket[want] {
			t.Errorf("the socket has no %s", want)
		}
	}
	for _, want := range []string{"ExecStart=/usr/local/bin/qhost station-runner --network", "StandardInput=socket", "StandardError=journal", "UMask=0022",
		"StateDirectory=qhost-host/journal qhost-host/station-orders", "StateDirectoryMode=0700", "RefuseManualStop=yes", "KillMode=mixed", "OOMPolicy=continue",
		"CapabilityBoundingSet=~CAP_SYS_BOOT CAP_SYS_TIME", "SystemCallErrorNumber=EPERM", "PrivateTmp=yes", "ProtectControlGroups=yes"} {
		if !service[want] {
			t.Errorf("the service has no %s", want)
		}
	}
	text := string(StationRunnerNetServiceUnit)
	for l := range unitLines(StationRunnerServiceUnit) {
		name, _, _ := strings.Cut(l, "=")
		if strings.HasPrefix(l, "[") || strings.HasPrefix(l, "#") || strings.Contains(text, "\n"+name+"=") {
			continue
		}
		if !strings.Contains(text, name) {
			t.Errorf("the unit drops %s of the runner without network and says no reason", name)
		}
	}
}

// The machine key reaches the service through a drop-in that exists only while the key does: LoadCredential= on a
// missing file stops the start of the unit, and a fresh host or one without a vault has no key. The key lies apart
// from the state, the configuration and the channel of the service, which backups and copies take along, and
// below the folder of root that neither service reaches.
func TestHostUnitNamesNoCredentialAndTheKeyLiesApart(t *testing.T) {
	for l := range unitLines(readFile(t, loadConfig(t).Service.Unit)) {
		if strings.Contains(l, "Credential") {
			t.Errorf("host unit names a credential: %q", l)
		}
	}
	if want := "[Service]\nLoadCredential=vault-machine-key:/var/lib/qhost-host/vault/machine-key\n"; hostvault.DropInContent != want {
		t.Errorf("drop-in content %q", hostvault.DropInContent)
	}
	for _, kept := range []string{"/etc/", "/var/lib/qhost/", "/run/qhost/"} {
		if strings.HasPrefix(hostvault.MachineKeyPath, kept) {
			t.Errorf("the machine key %s lies below %s", hostvault.MachineKeyPath, kept)
		}
	}
	if !strings.HasPrefix(hostvault.MachineKeyPath, "/var/lib/qhost-host/") {
		t.Errorf("the machine key %s lies outside the folder of root", hostvault.MachineKeyPath)
	}
}

// systemWritable are the only writable paths of the deploy unit, as instanceWritable for the template.
var systemWritable = map[string]bool{"ReadWritePaths=/run/qhost-deploy": true, "ReadWritePaths=-/run/qhost-hook/system": true,
	"ReadWritePaths=-/var/spool/qhost-events/system": true, "ReadWritePaths=-/run/qhost-stations/read/system": true,
	"ReadWritePaths=-/run/qhost-stations/propose/system": true, "ReadWritePaths=-/run/qhost-traefik": true}

// The deploy service's channel directory is made by the setup, not by systemd, so the unit only releases it
// for writing. The stack folders are the host's choice and reach the unit only through a drop-in.
func TestDeployUnitMeetsChannelContract(t *testing.T) {
	lines := unitLines(readFile(t, "packaging/qhost-deploy.service"))
	for _, want := range []string{
		"ExecStartPre=+/usr/local/bin/qhost deploy-service prepare",
		"ExecStart=/usr/local/bin/qhost deploy-service run",
		"ExecStartPost=-+/usr/local/bin/qhost deploy-service started",
		"ReadWritePaths=/run/qhost-deploy",
		"ReadWritePaths=-/run/qhost-hook/system",
		"ReadWritePaths=-/var/spool/qhost-events/system",
		"ReadWritePaths=-/run/qhost-stations/read/system",
		"ReadWritePaths=-/run/qhost-stations/propose/system",
		"ReadWritePaths=-/run/qhost-traefik",
		"InaccessiblePaths=-/run/qhost",
		"InaccessiblePaths=-/var/lib/qhost",
		"StateDirectory=qhost-deploy",
		"StateDirectoryMode=0700",
		"NoNewPrivileges=yes",
		"ProtectSystem=strict",
	} {
		if !lines[want] {
			t.Errorf("deploy unit lacks the line %q", want)
		}
	}
	for l := range lines {
		for _, f := range []string{"User=", "Group=", "SupplementaryGroups=", "AmbientCapabilities=", "DynamicUser="} {
			if strings.HasPrefix(l, f) {
				t.Errorf("deploy unit has the line %q; it runs as root, locked down", l)
			}
		}
		if strings.HasPrefix(l, "ExecStartPre=") && l != "ExecStartPre=+/usr/local/bin/qhost deploy-service prepare" {
			t.Errorf("deploy unit has the start step %q; a + step runs outside the sandbox and the lock", l)
		}
		if strings.HasPrefix(l, "ExecStartPost=") && l != "ExecStartPost=-+/usr/local/bin/qhost deploy-service started" {
			t.Errorf("deploy unit has the step after the start %q; a + step runs outside the sandbox", l)
		}
		if strings.HasPrefix(l, "RuntimeDirectory") {
			t.Errorf("deploy unit lets systemd create its runtime directory: %q", l)
		}
		if strings.HasPrefix(l, "ReadWritePaths=") && !systemWritable[l] {
			t.Errorf("deploy unit names a writable path: %q", l)
		}
	}
}

func TestReleaseConfigSelectsTheSystemVariant(t *testing.T) {
	c := loadConfig(t)
	if got, want := strings.Join(c.Targets, " "), "linux/amd64 linux/arm64 darwin/amd64 darwin/arm64"; got != want {
		t.Errorf("targets = %q, want %q", got, want)
	}
	if c.VersionVariable != "github.com/castrowithcee/qatlas-host/internal/buildinfo.Version" {
		t.Errorf("version variable = %q", c.VersionVariable)
	}
	if c.UserInstall == nil {
		t.Fatal("release.json has no userInstall section")
	}
	if !c.Files[0].ServiceOnly || !c.Files[1].ServiceOnly {
		t.Errorf("release files = %+v, want both to belong to the system service", c.Files)
	}
	if _, err := c.Groups(); err != nil {
		t.Errorf("targets: %v", err)
	}
	if len(c.Service.Groups) != 0 {
		t.Errorf("service groups = %v, want none", c.Service.Groups)
	}
	if len(c.Files) != 2 || c.Files[0].Source != "packaging/qhost-deploy.service" || c.Files[0].Path != sysservice.UnitEntry(deployService) ||
		c.Files[1].Path != release.RequirementsEntry {
		t.Errorf("release files = %+v, want the deploy unit at %s and the update requirements", c.Files, sysservice.UnitEntry(deployService))
	}
	if !c.Service.AddInstallingUser {
		t.Error("an administrator in the service group reads without sudo, so the installing user joins the group")
	}
	if c.Service.WritableConfig {
		t.Error("the configuration stays read-only")
	}
}

func TestVersionReachesBothPrograms(t *testing.T) {
	const version = "v9.9.9-marker.1"
	variable := loadConfig(t).VersionVariable
	build := func(goos string) string {
		out := filepath.Join(t.TempDir(), "qhost")
		cmd := exec.Command("go", "build", "-ldflags", "-X "+variable+"="+version, "-o", out, ".")
		cmd.Dir = repoRoot
		cmd.Env = append(os.Environ(), "GOOS="+goos, "GOARCH="+runtime.GOARCH, "CGO_ENABLED=0")
		if msg, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("build for %s: %v\n%s", goos, err, msg)
		}
		return out
	}
	if got, err := exec.Command(build("linux"), "version", "--output", "json").Output(); err != nil || !strings.Contains(string(got), version) {
		t.Errorf("version of the linux program = %q, %v, want %s", got, err, version)
	}
	// The program for macOS cannot run here; the linker keeps the string only where the program uses the variable.
	darwin, err := os.ReadFile(build("darwin"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(darwin, []byte(version)) {
		t.Errorf("the program for macOS does not hold the version %s", version)
	}
}

func TestAllowedSignersListsTheReleaseKey(t *testing.T) {
	keys, err := releasebuild.ParseAllowedSigners(readFile(t, ".github/release-allowed-signers"), namespace)
	if err != nil {
		t.Fatal(err)
	}
	const fingerprint = "SHA256:mF2Jh6YNweMA/fy5TM/VjNiLRD512PReMHVoWP52iek"
	if len(keys) != 1 || ssh.FingerprintSHA256(keys[0]) != fingerprint {
		t.Fatalf("allowed signers hold %d keys, want exactly the key %s", len(keys), fingerprint)
	}
}

func TestInstallerRendersTheSystemVariant(t *testing.T) {
	c := loadConfig(t)
	keys, err := releasebuild.ParseAllowedSigners(readFile(t, ".github/release-allowed-signers"), namespace)
	if err != nil {
		t.Fatal(err)
	}
	script, err := installer.Shell(installer.Params{
		Program:        program,
		DisplayName:    c.Installer.DisplayName,
		ReleasesURL:    "https://github.com/castrowithcee/qatlas-host/releases",
		Namespace:      namespace,
		SignatureAsset: release.SignatureAsset,
		TrustedKeys:    keys,
		// releasebuild offers the system service on linux only.
		Targets:  slices.DeleteFunc(slices.Clone(c.Targets), func(t string) bool { return !strings.HasPrefix(t, "linux/") }),
		NextStep: c.Installer.NextStep,
		Service: &installer.Service{
			Groups:            c.Service.Groups,
			AddInstallingUser: c.Service.AddInstallingUser,
			WritableConfig:    c.Service.WritableConfig,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	text := string(script)
	for _, want := range []string{
		"unit_entry='" + sysservice.UnitEntry(program) + "'",
		"groups=''",
		"namespace='" + namespace + "'",
		"--uninstall",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("install.sh lacks %q", want)
		}
	}
}

// instanceWritable are the only writable paths of the template: the channels, the markers and the drop folder of the
// instance.
var instanceWritable = map[string]bool{"ReadWritePaths=/run/qhost-deploy-%i": true, "ReadWritePaths=-/run/qhost-hook/%i": true,
	"ReadWritePaths=-/var/spool/qhost-events/%i": true, "ReadWritePaths=-/run/qhost-stations/read/rootless-%i": true,
	"ReadWritePaths=-/run/qhost-stations/propose/rootless-%i": true}

const instanceTemplate = "packaging/qhost-deploy@.service"

func TestEmbeddedInstanceTemplateIsTheFile(t *testing.T) {
	if string(DeployInstanceUnit) != string(readFile(t, instanceTemplate)) {
		t.Fatal("the embedded instance template differs from " + instanceTemplate)
	}
}

// An instance runs as the owner of a rootless engine, who is in neither docker nor qhost. The kit's unit check
// does not apply to a service under an existing user, so this test holds the hardening of the template. %i keeps
// a '-' of the user name, which %I would turn into '/'.
func TestInstanceTemplateMeetsItsContract(t *testing.T) {
	lines := unitLines(DeployInstanceUnit)
	for _, want := range []string{
		"ExecStart=/usr/local/bin/qhost deploy-service run --instance %i",
		"User=%i",
		"ReadWritePaths=/run/qhost-deploy-%i",
		"ReadWritePaths=-/run/qhost-hook/%i",
		"ReadWritePaths=-/var/spool/qhost-events/%i",
		"ReadWritePaths=-/run/qhost-stations/read/rootless-%i",
		"ReadWritePaths=-/run/qhost-stations/propose/rootless-%i",
		"StateDirectory=qhost-deploy-%i",
		"StateDirectoryMode=0700",
		"ConfigurationDirectory=qhost-deploy-%i",
		"NoNewPrivileges=yes",
		"PrivateTmp=yes",
		"ProtectSystem=strict",
	} {
		if !lines[want] {
			t.Errorf("instance template lacks the line %q", want)
		}
	}
	forbidden := []string{"Group=", "SupplementaryGroups=", "DynamicUser=", "AmbientCapabilities=", "RuntimeDirectory",
		"PermissionsStartOnly=", "ProtectHome=", "User=root", "RootDirectory="}
	execs := 0
	for l := range lines {
		for _, f := range forbidden {
			if strings.HasPrefix(l, f) {
				t.Errorf("instance template has the line %q", l)
			}
		}
		if strings.Contains(l, "docker.service") || strings.Contains(l, "%I") {
			t.Errorf("instance template has the line %q", l)
		}
		if strings.HasPrefix(l, "ReadWritePaths=") && !instanceWritable[l] {
			t.Errorf("instance template names a writable path: %q", l)
		}
		if key, value, ok := strings.Cut(l, "="); ok && strings.HasPrefix(key, "Exec") {
			execs++
			if prefix := value[:len(value)-len(strings.TrimLeft(value, "@-:+!|"))]; strings.ContainsAny(prefix, "+!") {
				t.Errorf("instance template runs a command with elevated rights: %q", l)
			}
		}
	}
	if execs != 1 {
		t.Errorf("instance template has %d Exec lines, want only ExecStart", execs)
	}
}

// The template keeps every hardening line of the deploy unit of the system engine.
func TestInstanceTemplateKeepsTheHardeningOfTheDeployUnit(t *testing.T) {
	lines := unitLines(DeployInstanceUnit)
	for l := range unitLines(DeployUnit) {
		for _, key := range []string{"NoNewPrivileges=", "PrivateTmp=", "ProtectSystem=", "StateDirectoryMode=", "Restart="} {
			if strings.HasPrefix(l, key) && !lines[l] {
				t.Errorf("instance template lacks %q of the deploy unit", l)
			}
		}
	}
}

func TestInstanceTemplateStaysOutOfTheReleaseArchive(t *testing.T) {
	for _, f := range loadConfig(t).Files {
		if strings.Contains(f.Source, "@") || strings.Contains(f.Path, "@") {
			t.Errorf("release file %+v; the setup writes the instance template", f)
		}
	}
}

func TestEmbeddedHookUnitIsTheShippedFile(t *testing.T) {
	if string(HookUnit) != string(readFile(t, "packaging/qhost-hook.service")) {
		t.Fatal("the embedded hook unit differs from packaging/qhost-hook.service")
	}
}

// The receiver listens on the network, so its unit carries the narrow sandbox and none of the groups that reach
// the container engine or the host service.
func TestHookUnitMeetsItsSandboxContract(t *testing.T) {
	lines := unitLines(HookUnit)
	for _, want := range []string{
		"ExecStart=/usr/local/bin/qhost hook-service run",
		"User=qhost-hook",
		"Group=qhost-hook",
		"NoNewPrivileges=yes",
		"ProtectSystem=strict",
		"ProtectHome=yes",
		"PrivateTmp=yes",
		"PrivateDevices=yes",
		"CapabilityBoundingSet=",
		"RestrictAddressFamilies=AF_INET AF_INET6 AF_UNIX",
		"RestrictNamespaces=yes",
		"LockPersonality=yes",
		"SystemCallFilter=@system-service",
		"MemoryMax=64M",
		"ReadWritePaths=/run/qhost-hook",
		"Restart=on-failure",
	} {
		if !lines[want] {
			t.Errorf("hook unit lacks the line %q", want)
		}
	}
	for l := range lines {
		for _, f := range []string{"SupplementaryGroups=", "AmbientCapabilities=", "DynamicUser=", "RuntimeDirectory", "User=root", "Group=root"} {
			if strings.HasPrefix(l, f) {
				t.Errorf("hook unit has the line %q", l)
			}
		}
		if strings.HasPrefix(l, "ReadWritePaths=") && l != "ReadWritePaths=/run/qhost-hook" {
			t.Errorf("hook unit names a writable path: %q", l)
		}
	}
}

func TestHookUnitStaysOutOfTheReleaseArchive(t *testing.T) {
	for _, f := range loadConfig(t).Files {
		if strings.Contains(f.Source, "qhost-hook") {
			t.Errorf("release file %+v; the setup installs the hook unit", f)
		}
	}
}

func TestReleaseCarriesValidUpdateRequirements(t *testing.T) {
	var source string
	for _, f := range loadConfig(t).Files {
		if f.Path == release.RequirementsEntry {
			source = f.Source
		}
	}
	if source != "packaging/update.json" {
		t.Fatalf("release.json copies %q to %s, want packaging/update.json", source, release.RequirementsEntry)
	}
	if _, err := release.ParseRequirements(readFile(t, source)); err != nil {
		t.Fatal(err)
	}
}

func TestShippedUpdateRequirementsNameTheOldestInstallableVersion(t *testing.T) {
	req, err := release.ParseRequirements(readFile(t, "packaging/update.json"))
	if err != nil {
		t.Fatal(err)
	}
	if req.UpdatesFrom != "v0.1.0" || req.Reinstall != "" {
		t.Fatalf("requirements %+v, want updatesFrom v0.1.0 and no reinstall", req)
	}
}

func TestEmbeddedHeavyTurnUnitIsTheShippedFileAndRunsWithoutRootAndWithTheHostNetwork(t *testing.T) {
	if string(HeavyTurnUnit) != string(readFile(t, "packaging/qhost-heavy-turn@.service")) {
		t.Fatal("the embedded unit differs from packaging/qhost-heavy-turn@.service")
	}
	unit := string(HeavyTurnUnit)
	for _, want := range []string{"User=qhost\n", "Type=notify\n", "StopWhenUnneeded=yes\n", "ExecStart=/usr/local/bin/qhost heavy hold %i\n"} {
		if !strings.Contains(unit, want) {
			t.Errorf("the unit lacks %q", want)
		}
	}
	for _, no := range []string{"\nPrivateNetwork=yes", "\nUser=root", "\nIPAddressDeny"} {
		if strings.Contains(unit, no) {
			t.Errorf("the unit has %q, which would cut it off from the line or run it as root", no)
		}
	}
}
