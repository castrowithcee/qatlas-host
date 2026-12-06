package doctor

import (
	"strings"
	"testing"

	kit "github.com/castrowithcee/qatlas-kit/doctor"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

const machineKeyFile = "/var/lib/qhost-host/vault/machine-key"

func (a *asks) vault(res control.VaultStatusResult) {
	a.answers["host vault.status"] = func(result any) error { *result.(*control.VaultStatusResult) = res; return nil }
}

func TestLockedVaultIsAWarningWithTheWayToOpenIt(t *testing.T) {
	for reason, want := range map[string]string{
		control.VaultReasonStrict:          "only by a person",
		control.VaultReasonNoMachineKey:    "no machine key",
		control.VaultReasonWrongMachineKey: "does not open it",
		control.VaultReasonFailed:          "log of the host service",
	} {
		f := newFixture(t)
		a := f.asAdmin()
		a.vault(control.VaultStatusResult{State: control.VaultLocked, Reason: reason})
		got := f.want("host-vault.locked", kit.SeverityWarning)
		if !strings.Contains(got.Cause, want) || !strings.Contains(got.NextStep, "qhost vault unlock") {
			t.Errorf("%s: %+v", reason, got)
		}
	}
}

func TestCredentialsWithoutAVaultAreAnInfoAndAnOpenVaultIsOk(t *testing.T) {
	f := newFixture(t)
	a := f.asAdmin()
	a.vault(control.VaultStatusResult{State: control.VaultNone, Plain: 2})
	if got := f.want("host-vault.plain", kit.SeverityInfo); !strings.Contains(got.NextStep, "sudo qhost vault setup") {
		t.Errorf("finding %+v", got)
	}
	a.vault(control.VaultStatusResult{State: control.VaultNone})
	f.want("host-vault", kit.SeverityOK)
	a.vault(control.VaultStatusResult{State: control.VaultOpen})
	f.want("host-vault", kit.SeverityOK)
}

func TestMachineKeyFolderAndFileMustBeRootsAlone(t *testing.T) {
	f := newFixture(t)
	f.dir("/var/lib/qhost-host", 0o700)
	f.dir("/var/lib/qhost-host/vault", 0o700)
	f.write(machineKeyFile, []byte("key"), 0o600)
	f.want("host-vault-key", kit.SeverityOK)

	f.write(machineKeyFile, []byte("key"), 0o644)
	if got := f.want("host-vault-key.file", kit.SeverityError); !strings.Contains(got.Cause, "mode is 0644, want 0600") {
		t.Errorf("cause %q", got.Cause)
	}
	f.write(machineKeyFile, []byte("key"), 0o600)
	f.dir("/var/lib/qhost-host/vault", 0o755)
	f.want("host-vault-key.dir", kit.SeverityError)
}

func TestVaultCheckIsUncheckedWhenTheServiceCannotAnswer(t *testing.T) {
	f := newFixture(t)
	f.env.Ask = nil
	f.want("host-vault", kit.SeverityUnchecked)
}
