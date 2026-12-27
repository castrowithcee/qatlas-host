package hostchange

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
)

func newNetworkFixture(t *testing.T) *fileFixture {
	t.Helper()
	f := newFileFixture(t)
	if err := RegisterNetworkActions(f.runner.Registry); err != nil {
		t.Fatal(err)
	}
	old := networkRoot
	networkRoot = f.root
	t.Cleanup(func() { networkRoot = old })
	mkdir(t, filepath.Join(f.root, "etc"), 0o755)
	mkdir(t, filepath.Join(f.root, "etc/qhost"), 0o750)
	return f
}

func (f *fileFixture) network(t *testing.T) netshow.State {
	t.Helper()
	st, err := netshow.Read(filepath.Join(f.root, netshow.StatePath))
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func TestNetworkActionsEditOnlyTheStateFileAndUndo(t *testing.T) {
	f := newNetworkFixture(t)
	if got := f.network(t); got.PublicLookup || len(got.Domains) != 0 {
		t.Fatalf("default state: %+v", got)
	}
	for _, a := range [][]string{{ActionNetworkDomainAdd, "b.example.org"}, {ActionNetworkDomainAdd, "A.example.org"},
		{ActionNetworkPublic, "on", "https://ip.example.com"}} {
		res, err := f.runner.Apply(t.Context(), a[0], a[1:], nil)
		if err != nil || res.Entry.Result != ResultApplied || res.Entry.Check != CheckPassed || !res.Entry.Reversible {
			t.Fatalf("%v: %+v %v", a, res.Entry, err)
		}
	}
	st := f.network(t)
	if strings.Join(st.Domains, ",") != "a.example.org,b.example.org" || !st.PublicLookup || st.PublicURL != "https://ip.example.com" {
		t.Fatalf("state %+v", st)
	}
}

func TestNetworkActionsRemoveAndUndo(t *testing.T) {
	f := newNetworkFixture(t)
	for _, a := range [][]string{{ActionNetworkDomainAdd, "a.example.org"}, {ActionNetworkDomainAdd, "b.example.org"},
		{ActionNetworkPublic, "on", "https://ip.example.com"}} {
		if _, err := f.runner.Apply(t.Context(), a[0], a[1:], nil); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.runner.Apply(t.Context(), ActionNetworkDomainRemove, []string{"a.example.org"}, nil); err != nil {
		t.Fatal(err)
	}
	res, err := f.runner.Apply(t.Context(), ActionNetworkPublic, []string{"off"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if st := f.network(t); st.PublicLookup || st.PublicURL != "https://ip.example.com" || len(st.Domains) != 1 {
		t.Fatalf("state after off %+v", st)
	}
	if _, err := f.runner.Undo(t.Context(), res.Entry.ID); err != nil {
		t.Fatal(err)
	}
	if st := f.network(t); !st.PublicLookup {
		t.Errorf("undo did not turn the lookup on again: %+v", st)
	}
}

func TestNetworkActionsRefuseWhatIsNotValid(t *testing.T) {
	f := newNetworkFixture(t)
	for _, a := range [][]string{{ActionNetworkDomainAdd, "10.0.0.1"}, {ActionNetworkDomainAdd, "*.example.org"}, {ActionNetworkDomainAdd},
		{ActionNetworkDomainRemove, "x.example.org"}, {ActionNetworkPublic, "maybe"}, {ActionNetworkPublic, "on", "http://ip.example.com"}} {
		if _, err := f.runner.Registry.Describe(a[0], a[1:], nil); err == nil {
			t.Errorf("%v was accepted", a)
		}
	}
}

func TestNetworkPublicSentenceNamesTheService(t *testing.T) {
	f := newNetworkFixture(t)
	p, err := f.runner.Registry.Describe(ActionNetworkPublic, []string{"on"}, nil)
	if err != nil || !strings.Contains(p.Sentence, netshow.DefaultPublicURL) || !strings.Contains(p.Sentence, "address of this host") {
		t.Errorf("%q %v", p.Sentence, err)
	}
}

func TestNetworkPlanRefusesAFileThatChangedSinceThePlan(t *testing.T) {
	f := newNetworkFixture(t)
	p, err := f.runner.Registry.Describe(ActionNetworkDomainAdd, []string{"a.example.org"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	mkfile(t, filepath.Join(f.root, netshow.StatePath), `{"format":1,"domains":["x.example.org"]}`, 0o640)
	if _, err := p.Capture(t.Context()); err == nil {
		t.Error("a file that changed since the plan was overwritten")
	}
	_ = os.Remove(filepath.Join(f.root, netshow.StatePath))
}

func TestTheLongestNamesOfAllDomainsFitTheFileRootWrites(t *testing.T) {
	domain := strings.Repeat(strings.Repeat("d", 49)+".", 5) + "aaa"
	st := netshow.State{PublicURL: "https://" + strings.Repeat("u", 180) + ".example"}
	for range netshow.MaxDomains {
		st.Domains = append(st.Domains, domain)
	}
	if b, err := st.Marshal(); err != nil || len(domain) != 253 || len(b) > MaxFileContent {
		t.Errorf("%d bytes, %v", len(b), err)
	}
}

func TestAThousandDomainsAreKept(t *testing.T) {
	f := newNetworkFixture(t)
	var st netshow.State
	for i := range 999 {
		st.Domains = append(st.Domains, fmt.Sprintf("shop-%04d.example.org", i))
	}
	b, err := st.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	mkfile(t, filepath.Join(f.root, netshow.StatePath), string(b), 0o640)
	if _, err := f.runner.Apply(t.Context(), ActionNetworkDomainAdd, []string{"last.example.org"}, nil); err != nil {
		t.Fatal(err)
	}
	if got := f.network(t); len(got.Domains) != 1000 {
		t.Errorf("%d domains", len(got.Domains))
	}
}
