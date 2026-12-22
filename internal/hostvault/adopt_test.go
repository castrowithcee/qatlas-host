package hostvault

import (
	"errors"
	"testing"

	"github.com/castrowithcee/qatlas-kit/vault"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestAdoptMakesANewMachineKeyForTheVaultOfAnotherHost(t *testing.T) {
	const phrase = "made-up passphrase for a test"
	for _, strict := range []bool{false, true} {
		dir := stateDir(t)
		s, _, err := open(t, dir, nil)
		if err != nil {
			t.Fatal(err)
		}
		keys, err := s.Setup(phrase, strict)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := adopt(dir, "", "", testWorkFactor); !errors.Is(err, ErrNoSecret) {
			t.Errorf("strict %v without a secret: %v", strict, err)
		}
		if _, err := adopt(dir, "another passphrase", "", testWorkFactor); !errors.Is(err, vault.ErrWrongPassphrase) {
			t.Errorf("strict %v with a wrong passphrase: %v", strict, err)
		}
		for _, in := range [][2]string{{phrase, ""}, {"", keys.Recovery}} {
			machine, err := adopt(dir, in[0], in[1], testWorkFactor)
			if err != nil || (machine == nil) != strict {
				t.Fatalf("strict %v: key %v, %v", strict, machine != nil, err)
			}
			started, _, err := open(t, dir, machine)
			if err != nil {
				t.Fatal(err)
			}
			if !strict {
				old, _, _ := open(t, dir, keys.Machine)
				if st, _ := old.Status(); st.State == control.VaultOpen {
					t.Error("the machine key of the old host still opens the vault")
				}
			}
			if st, err := started.Status(); err != nil || (st.State == control.VaultOpen) == strict {
				t.Errorf("strict %v after a start with the new key: %+v, %v", strict, st, err)
			}
		}
	}
}

func TestAdoptOfAStateWithoutAVaultNeedsNothing(t *testing.T) {
	if key, err := adopt(stateDir(t), "", "", testWorkFactor); key != nil || err != nil {
		t.Errorf("%v %v", key != nil, err)
	}
}
