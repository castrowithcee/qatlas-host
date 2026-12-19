package deploysetup

import (
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/packaging"
)

func TestShippedDeployUnitPassesItsValidation(t *testing.T) {
	if err := ValidateDeployUnit(packaging.DeployUnit); err != nil {
		t.Fatal(err)
	}
}

// Dropping any line of the sandbox is refused, one line at a time.
func TestDeployUnitWithoutALineOfTheSandboxIsRefused(t *testing.T) {
	for _, line := range deployUnitLines() {
		unit := strings.Replace(string(packaging.DeployUnit), line+"\n", "", 1)
		if unit == string(packaging.DeployUnit) {
			t.Fatalf("the shipped unit lacks %q", line)
		}
		if err := ValidateDeployUnit([]byte(unit)); err == nil || !strings.Contains(err.Error(), line) {
			t.Errorf("without %q: err = %v", line, err)
		}
	}
}

func TestDeployUnitWithAnAccountOrGroupIsRefused(t *testing.T) {
	for _, extra := range []string{"User=root", "User=qhost-deploy", "Group=root", "Group=qhost-deploy",
		"SupplementaryGroups=docker", "AmbientCapabilities=CAP_CHOWN", "DynamicUser=yes"} {
		unit := strings.Replace(string(packaging.DeployUnit), "[Service]\n", "[Service]\n"+extra+"\n", 1)
		if err := ValidateDeployUnit([]byte(unit)); err == nil {
			t.Errorf("a unit with %q passed", extra)
		}
	}
}

func TestDeployUnitWithMoreCapabilitiesIsRefused(t *testing.T) {
	const caps = "CapabilityBoundingSet=CAP_DAC_OVERRIDE CAP_DAC_READ_SEARCH CAP_FOWNER CAP_CHOWN"
	for name, replacement := range map[string]string{
		"widened": caps + " CAP_SYS_ADMIN",
		"second":  caps + "\nCapabilityBoundingSet=CAP_SYS_ADMIN",
		"empty":   caps + "\nCapabilityBoundingSet=",
	} {
		unit := strings.Replace(string(packaging.DeployUnit), caps, replacement, 1)
		if err := ValidateDeployUnit([]byte(unit)); err == nil {
			t.Errorf("%s capability set passed", name)
		}
	}
}

func TestDeployUnitWithAnotherWritablePathOrHomeIsRefused(t *testing.T) {
	for _, extra := range []string{"ReadWritePaths=/etc", "ProtectHome=no", "ProtectSystem=full"} {
		unit := strings.Replace(string(packaging.DeployUnit), "[Service]\n", "[Service]\n"+extra+"\n", 1)
		if err := ValidateDeployUnit([]byte(unit)); err == nil {
			t.Errorf("a unit with %q passed", extra)
		}
	}
}

func TestDeployUnitRefusesAnyStartStepButThePreparation(t *testing.T) {
	const prepare = "ExecStartPre=+/usr/local/bin/qhost deploy-service prepare\n"
	if !strings.Contains(string(packaging.DeployUnit), prepare) {
		t.Fatal("the shipped unit lacks the start step")
	}
	for _, extra := range []string{"ExecStartPre=+/bin/sh -c id", "ExecStartPre=/bin/true", "ExecStartPre=", "ExecStartPre=-/usr/local/bin/qhost deploy-service prepare"} {
		unit := strings.Replace(string(packaging.DeployUnit), prepare, prepare+extra+"\n", 1)
		if err := ValidateDeployUnit([]byte(unit)); err == nil {
			t.Errorf("a unit with %q passed", extra)
		}
	}
}

func TestDeployUnitAllowsOnlyTheStepAfterTheStartAsItsOneExecStartPost(t *testing.T) {
	const started = "ExecStartPost=-+/usr/local/bin/qhost deploy-service started\n"
	if !strings.Contains(string(packaging.DeployUnit), started) {
		t.Fatal("the shipped unit lacks the step after the start")
	}
	if err := ValidateDeployUnit([]byte(strings.Replace(string(packaging.DeployUnit), started, "", 1))); err != nil {
		t.Fatalf("a unit of an earlier release without the step is refused: %v", err)
	}
	for _, extra := range []string{"ExecStartPost=+/bin/sh -c id", "ExecStartPost=/usr/local/bin/qhost deploy-service started", "ExecStartPost="} {
		unit := strings.Replace(string(packaging.DeployUnit), started, started+extra+"\n", 1)
		if err := ValidateDeployUnit([]byte(unit)); err == nil {
			t.Errorf("a unit with %q passed", extra)
		}
	}
}

// The system instance may write only its own drop folder for events: not the root folder, not another instance's,
// and the lock on the paths of the host service stays.
func TestDeployUnitAllowsOnlyItsOwnDropFolderAndKeepsTheLock(t *testing.T) {
	const own = "ReadWritePaths=-/var/spool/qhost-events/system\n"
	if !strings.Contains(string(packaging.DeployUnit), own) {
		t.Fatal("the shipped unit lacks its drop folder")
	}
	for _, extra := range []string{"ReadWritePaths=-/var/spool/qhost-events", "ReadWritePaths=-/var/spool/qhost-events/alice",
		"ReadWritePaths=-/run/qhost-stations", "ReadWritePaths=-/run/qhost-stations/read/rootless-alice",
		"ReadWritePaths=/run/qhost", "ReadWritePaths=/var/lib/qhost", "ReadWritePaths=-/var/spool/qhost-events/system/.."} {
		unit := strings.Replace(string(packaging.DeployUnit), own, own+extra+"\n", 1)
		if err := ValidateDeployUnit([]byte(unit)); err == nil {
			t.Errorf("a unit with %q passed", extra)
		}
	}
	for _, loosened := range []string{"InaccessiblePaths=", "ReadOnlyPaths=", "BindPaths=/run/qhost", "TemporaryFileSystem=/run/qhost"} {
		unit := strings.Replace(string(packaging.DeployUnit), "[Service]\n", "[Service]\n"+loosened+"\n", 1)
		if err := ValidateDeployUnit([]byte(unit)); err == nil {
			t.Errorf("a unit with %q passed", loosened)
		}
	}
	for _, line := range []string{"InaccessiblePaths=-/run/qhost", "InaccessiblePaths=-/var/lib/qhost"} {
		unit := strings.Replace(string(packaging.DeployUnit), line+"\n", "", 1)
		if err := ValidateDeployUnit([]byte(unit)); err == nil {
			t.Errorf("a unit without %q passed", line)
		}
	}
}
