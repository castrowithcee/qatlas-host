package netshow

import (
	"context"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/routes"
)

// Source names of a domain.
const (
	SourceRoute  = "route"
	SourceManual = "manual"
)

// ExpirySoon is how long before its end a certificate is called out.
const ExpirySoon = 14 * 24 * time.Hour

// Sources is where a report reads from. System is the real host; tests replace the fields.
type Sources struct {
	StatePath    string
	Interfaces   func() ([]Interface, error)
	Routes       func() ([]Route, error)
	RouteDomains func() ([]string, error)
	Fetch        Fetcher
	Resolver     Resolver
	Probe        CertProbe
	Now          func() time.Time
}

// System reads the real host: the state file, the interfaces, /proc, the list of routes of the reverse proxy, and for
// the checks the DNS of the host and its port 443.
func System() Sources {
	return Sources{
		StatePath:  StatePath,
		Interfaces: ReadInterfaces,
		Routes:     func() ([]Route, error) { return ReadRoutes(os.DirFS("/")) },
		RouteDomains: func() ([]string, error) {
			data, err := routes.ReadFile(filepath.Join(recipe.StackRoot, routes.ListRel))
			if err != nil {
				return nil, err
			}
			l, err := routes.Decode(data)
			if err != nil {
				return nil, err
			}
			out := make([]string, len(l.Routes))
			for i, r := range l.Routes {
				out[i] = r.Domain
			}
			return out, nil
		},
		Fetch: HTTPFetcher(), Resolver: net.DefaultResolver, Probe: TLSProbe, Now: time.Now,
	}
}

// Public is the public address and how it was found.
type Public struct {
	// Enabled says the lookup is on; URL is the service it asks.
	Enabled bool
	URL     string
	Addr    netip.Addr
	// Err is why the lookup failed.
	Err string
}

// Report is what one read of the network found. A part that could not be read is empty and named in Problems, so the
// rest still shows.
type Report struct {
	State      State
	Interfaces []Interface
	Routes     []Route
	Public     Public
	Domains    []Domain
	Problems   []string
}

// Collect reads and checks everything. Each check of a domain has a time limit of its own, so the whole takes as long as
// the number of domains needs: seconds for a few, minutes for a thousand on a host whose name server is silent.
func (s Sources) Collect(ctx context.Context) (Report, error) {
	r, err := s.Read(ctx)
	if err != nil {
		return r, err
	}
	return s.Check(ctx, r), nil
}

// Read reads everything and names the domains without checking them. Only the state file is required: a file that cannot
// be read is the error, because the setting of the lookup decides whether a request leaves the host.
func (s Sources) Read(ctx context.Context) (Report, error) {
	st, err := Read(s.StatePath)
	if err != nil {
		return Report{}, err
	}
	r := Report{State: st}
	problem := func(what string, err error) { r.Problems = append(r.Problems, what+": "+err.Error()) }
	if r.Interfaces, err = s.Interfaces(); err != nil {
		problem("interfaces", err)
	}
	if r.Routes, err = s.Routes(); err != nil {
		problem("routes", err)
	}
	r.Public = s.public(ctx, st)
	names, sources := map[string][]string{}, []string{}
	routed, err := s.RouteDomains()
	if err != nil {
		problem("routes of the reverse proxy", err)
	}
	for _, d := range routed {
		sources = addSource(names, sources, d, SourceRoute)
	}
	for _, d := range st.Domains {
		sources = addSource(names, sources, d, SourceManual)
	}
	slices.Sort(sources)
	for _, name := range sources {
		r.Domains = append(r.Domains, Domain{Name: name, Sources: names[name]})
	}
	return r, nil
}

// Check is r with its domains checked.
func (s Sources) Check(ctx context.Context, r Report) Report {
	r.Domains = s.checkAll(ctx, r.Domains, r.hereAddrs())
	return r
}

// public asks for the public address only when the state says the lookup is on.
func (s Sources) public(ctx context.Context, st State) Public {
	p := Public{Enabled: st.PublicLookup, URL: st.LookupURL()}
	if st.PublicLookup {
		var err error
		if p.Addr, err = PublicAddress(ctx, s.Fetch, p.URL); err != nil {
			p.Err = err.Error()
		}
	}
	return p
}

func addSource(names map[string][]string, order []string, domain, source string) []string {
	if _, ok := names[domain]; !ok {
		order = append(order, domain)
	}
	if !slices.Contains(names[domain], source) {
		names[domain] = append(names[domain], source)
	}
	return order
}

// hereAddrs are the addresses of this host: the unicast ones of its interfaces, and the public one.
func (r Report) hereAddrs() []netip.Addr {
	var out []netip.Addr
	for _, i := range r.Interfaces {
		if i.Loopback {
			continue
		}
		for _, p := range i.Addrs {
			if a := p.Addr(); !a.IsLinkLocalUnicast() {
				out = append(out, a)
			}
		}
	}
	if r.Public.Addr.IsValid() {
		out = append(out, r.Public.Addr)
	}
	return out
}

// maxParallel bounds the checks that run at once.
const maxParallel = 32

func (s Sources) checkAll(ctx context.Context, named []Domain, here []netip.Addr) []Domain {
	c := Checker{Resolver: s.Resolver, Probe: s.Probe, Here: here, Now: s.Now}
	out := make([]Domain, len(named))
	var wg sync.WaitGroup
	slot := make(chan struct{}, maxParallel)
	for i, d := range named {
		wg.Add(1)
		slot <- struct{}{}
		go func() {
			defer wg.Done()
			out[i] = c.Check(ctx, d.Name)
			out[i].Sources = d.Sources
			<-slot
		}()
	}
	wg.Wait()
	return out
}

// Kind is the kind of a deviation.
type Kind string

// The deviations a report can name; each is a thing an admin should look at.
const (
	DevDNSElsewhere  Kind = "dns-elsewhere"
	DevDNSNone       Kind = "dns-none"
	DevDNSFailed     Kind = "dns-failed"
	DevCertExpired   Kind = "cert-expired"
	DevCertSoon      Kind = "cert-soon"
	DevCertOtherName Kind = "cert-other-name"
	DevCertNone      Kind = "cert-none"
)

// Deviation is a domain that is not as it should be.
type Deviation struct {
	Domain string
	Kind   Kind
}

// Deviations lists what is wrong with the domains, in the order of the domains. A certificate that is not served is
// only called out for a domain that points here: for any other the DNS record is the first thing to look at.
func (r Report) Deviations(now time.Time) []Deviation {
	var out []Deviation
	for _, d := range r.Domains {
		add := func(k Kind) { out = append(out, Deviation{d.Name, k}) }
		switch d.DNS {
		case DNSElsewhere:
			add(DevDNSElsewhere)
		case DNSNone:
			add(DevDNSNone)
		case DNSFailed:
			add(DevDNSFailed)
		}
		switch {
		case d.Cert == CertExpired:
			add(DevCertExpired)
		case d.Cert == CertOtherName:
			add(DevCertOtherName)
		case d.Cert == CertNone && d.DNS == DNSHere:
			add(DevCertNone)
		case d.Cert == CertOK && d.NotAfter.Sub(now) < ExpirySoon:
			add(DevCertSoon)
		}
	}
	return out
}
