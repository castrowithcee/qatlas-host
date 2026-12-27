package tui

import (
	"context"
	"errors"
	"net/netip"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/i18n"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/netshow"
)

var netNow = time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)

func demoNetReport() netshow.Report {
	return netshow.Report{
		Interfaces: []netshow.Interface{{Name: "eth0", Up: true, Addrs: []netip.Prefix{netip.MustParsePrefix("192.0.2.10/24"), netip.MustParsePrefix("2001:db8::10/64")}}},
		Routes:     []netshow.Route{{Dest: netip.MustParsePrefix("0.0.0.0/0"), Gateway: netip.MustParseAddr("192.0.2.1"), Iface: "eth0", Default: true}},
		Public:     netshow.Public{URL: netshow.DefaultPublicURL},
		Domains: []netshow.Domain{
			{Name: "app.example.org", Sources: []string{netshow.SourceRoute}, DNS: netshow.DNSHere, Cert: netshow.CertOK, NotAfter: netNow.Add(60 * 24 * time.Hour)},
			{Name: "blog.example.org", Sources: []string{netshow.SourceManual}, DNS: netshow.DNSElsewhere, Cert: netshow.CertNone},
		},
	}
}

// netModel is a model on the tab Addresses whose read returns r.
func addrModel(t *testing.T, lang i18n.Lang, r netshow.Report) (*Model, *fakeRoot) {
	t.Helper()
	m := newTestModel(t, lang, demoBackend(), wideWidth, 45)
	m.euid = func() int { return 1000 }
	m.now = func() time.Time { return netNow }
	f := &fakeRoot{root: false}
	m.root = f.hook()
	m.ts.nw.src = func(context.Context) (netshow.Report, error) { return r, nil }
	m.ts.nw.page = netAddresses
	drain(m, m.enter(areaNetwork))
	return m, f
}

func TestAddressesTabShowsInterfacesDomainsAndTheirChecks(t *testing.T) {
	m, _ := addrModel(t, i18n.English, demoNetReport())
	s := flat(m.render())
	for _, w := range []string{"eth0 (up): 192.0.2.10/24, 2001:db8::10/64", "everything else goes via 192.0.2.1 on eth0", "does not ask for the public address",
		"app.example.org", "points here", "valid until 2030-03-02", "blog.example.org", "by hand", "points elsewhere", "none served", "add domain", "ask public address"} {
		if !strings.Contains(s, w) {
			t.Errorf("the tab lacks %q:\n%s", w, s)
		}
	}
	m, _ = addrModel(t, i18n.German, demoNetReport())
	if s := flat(m.render()); !strings.Contains(s, "zeigt woandershin") || !strings.Contains(s, "gültig bis 2030-03-02") || !strings.Contains(s, "Domain eintragen") {
		t.Errorf("no German text:\n%s", s)
	}
}

func TestAddressesTabNamesTheServiceWhenTheLookupIsOn(t *testing.T) {
	r := demoNetReport()
	r.Public = netshow.Public{Enabled: true, URL: "https://ip.example.com", Addr: netip.MustParseAddr("203.0.113.5")}
	m, _ := addrModel(t, i18n.English, r)
	if s := flat(m.render()); !strings.Contains(s, "203.0.113.5") || !strings.Contains(s, "https://ip.example.com") || !strings.Contains(s, "stop asking") {
		t.Errorf("public address:\n%s", s)
	}
	r.Public.Err = "the service answered 503"
	m, _ = addrModel(t, i18n.English, r)
	if s := flat(m.render()); !strings.Contains(s, "gave no address") {
		t.Errorf("failure:\n%s", s)
	}
}

func TestAddressesTabKeepsTheLastReportOnAFailedRead(t *testing.T) {
	m, _ := addrModel(t, i18n.English, demoNetReport())
	netShowMsg{gen: m.ts.nw.gen, err: errors.New("boom")}.step(m)
	if s := flat(m.render()); !strings.Contains(s, "app.example.org") || !strings.Contains(s, "What is shown is from the last time it worked.") {
		t.Errorf("stale:\n%s", s)
	}
}

func TestAddDomainAsksWithTheActionAndNothingElse(t *testing.T) {
	m, f := addrModel(t, i18n.English, demoNetReport())
	reg := hostchange.NewRegistry()
	if err := hostchange.RegisterNetworkActions(reg); err != nil {
		t.Fatal(err)
	}
	m.hostReg = reg
	send(m, seq(keys("n"), typed("Shop.Example.org"), keys("ctrl+s"))...)
	s := flat(m.render())
	if m.modal == nil || !strings.Contains(s, "Add shop.example.org") || !strings.Contains(s, "file-write /etc/qhost/network.json") {
		t.Fatalf("no question:\n%s", s)
	}
	send(m, "y")
	if !askedApply(f, hostchange.ActionNetworkDomainAdd) {
		t.Fatalf("no request: %v", f.reqs)
	}
}

func TestAddDomainRefusesWhatIsNoDomainAtTheField(t *testing.T) {
	m, _ := addrModel(t, i18n.English, demoNetReport())
	send(m, seq(keys("n"), typed("192.0.2.4"), keys("ctrl+s"))...)
	if s := flat(m.render()); m.modal != nil || !strings.Contains(s, "an IP address is not a domain") {
		t.Fatalf("not refused:\n%s", s)
	}
}

func TestOnlyADomainEnteredByHandCanBeRemoved(t *testing.T) {
	m, _ := addrModel(t, i18n.English, demoNetReport())
	if _, ok := m.markedNetDomain(); !ok {
		t.Fatal("nothing marked")
	}
	if s := flat(m.render()); strings.Contains(s, "remove domain") {
		t.Errorf("removal offered for a route:\n%s", s)
	}
	send(m, "down")
	if s := flat(m.render()); !strings.Contains(s, "remove domain") {
		t.Errorf("removal not offered for a domain by hand:\n%s", s)
	}
}

func TestPublicLookupIsTurnedOnOnlyAfterAQuestionThatNamesTheService(t *testing.T) {
	m, f := addrModel(t, i18n.English, demoNetReport())
	reg := hostchange.NewRegistry()
	if err := hostchange.RegisterNetworkActions(reg); err != nil {
		t.Fatal(err)
	}
	m.hostReg = reg
	send(m, "e")
	s := flat(m.render())
	if m.modal == nil || !strings.Contains(s, netshow.DefaultPublicURL) || !strings.Contains(s, "learns the") {
		t.Fatalf("no question:\n%s", s)
	}
	if len(f.reqs) != 0 {
		t.Fatal("ran before the answer")
	}
	send(m, "y")
	if !askedApply(f, hostchange.ActionNetworkPublic) {
		t.Fatalf("no request: %v", f.reqs)
	}
}

func TestOverviewNamesADomainThatIsNotAsItShouldBe(t *testing.T) {
	m, _ := addrModel(t, i18n.English, demoNetReport())
	m.area = areaOverview
	s := flat(m.render())
	for _, w := range []string{"blog.example.org", "DNS elsewhere"} {
		if !strings.Contains(s, w) {
			t.Errorf("the overview lacks %q:\n%s", w, s)
		}
	}
	if strings.Contains(s, "app.example.org") {
		t.Errorf("the overview names a domain that is fine:\n%s", s)
	}
}

func TestAddressesTabShowsTheDomainsBeforeTheirChecksEnd(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 45)
	reads := 0
	named := demoNetReport()
	for i := range named.Domains {
		named.Domains[i].DNS, named.Domains[i].Cert = "", ""
	}
	m.ts.nw.src = func(context.Context) (netshow.Report, error) { reads++; return named, nil }
	m.ts.nw.check = func(context.Context, netshow.Report) netshow.Report { return demoNetReport() }
	m.ts.nw.page = netAddresses
	cmd := m.enter(areaNetwork)
	_, checks := m.Update(cmd())
	contains(t, m, "eth0 (up)", "app.example.org", "being checked")
	if len(m.ts.nw.rep.Deviations(netNow)) != 0 {
		t.Error("a domain counts as deviating before its check")
	}
	// Another visit waits for the checks under way, and a change in between is read after them.
	if m.enter(areaNetwork) != nil {
		t.Error("a second read began beside the first")
	}
	m.netShowDone(true)
	drain(m, checks)
	contains(t, m, "app.example.org", "points here")
	if reads != 2 || m.ts.nw.reading {
		t.Errorf("%d reads, reading %v", reads, m.ts.nw.reading)
	}
}
