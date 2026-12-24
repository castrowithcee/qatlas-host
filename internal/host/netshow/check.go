package netshow

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/netip"
	"slices"
	"time"
)

// Resolver looks up the addresses of a name; network is "ip4" or "ip6". *net.Resolver is one; tests use a fake.
type Resolver interface {
	LookupNetIP(ctx context.Context, network, host string) ([]netip.Addr, error)
}

// CertInfo is what a TLS connection to this host showed for a name.
type CertInfo struct {
	NotAfter time.Time
	// ForName says the certificate is made for the name.
	ForName bool
}

// CertProbe connects to this host over TLS asking for the name and reports the certificate it served; tests use a fake.
type CertProbe func(ctx context.Context, name string) (CertInfo, error)

// LocalTLSAddr is where the probe connects: the reverse proxy of this host, which answers for every route.
const LocalTLSAddr = "127.0.0.1:443"

const probeTimeout = 5 * time.Second

// dnsTimeout bounds the lookup of one name. It has room for a first name server that does not answer.
const dnsTimeout = 10 * time.Second

// TLSProbe connects to this host on port 443 with the name as server name. It reads the certificate and does not
// trust it: the check is whether and until when one is served, so an expired or foreign certificate shows up instead
// of failing the connection. No data is sent beyond the handshake.
func TLSProbe(ctx context.Context, name string) (CertInfo, error) {
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	d := tls.Dialer{Config: &tls.Config{ServerName: name, InsecureSkipVerify: true}} // #nosec G402 -- only the certificate is read, nothing is sent
	conn, err := d.DialContext(ctx, "tcp", LocalTLSAddr)
	if err != nil {
		return CertInfo{}, err
	}
	defer conn.Close()
	certs := conn.(*tls.Conn).ConnectionState().PeerCertificates
	if len(certs) == 0 {
		return CertInfo{}, errors.New("the server sent no certificate")
	}
	return CertInfo{NotAfter: certs[0].NotAfter, ForName: certs[0].VerifyHostname(name) == nil}, nil
}

// DNSState is where the DNS records of a domain point.
type DNSState string

// The states of a DNS check; it is empty before the check.
const (
	DNSHere      DNSState = "here"      // an A or AAAA record holds an address of this host
	DNSElsewhere DNSState = "elsewhere" // there are records, none of this host
	DNSNone      DNSState = "none"      // the name has no A or AAAA record
	DNSFailed    DNSState = "failed"    // the lookup itself failed
)

// CertState is what the certificate of a domain is.
type CertState string

// The states of a certificate check; it is empty before the check.
const (
	CertOK        CertState = "ok"
	CertExpired   CertState = "expired"
	CertOtherName CertState = "other-name" // the proxy serves a certificate that is not made for the domain
	CertNone      CertState = "none"       // nothing answers on port 443 of this host, or without a certificate
)

// Domain is one domain with the result of its checks.
type Domain struct {
	Name string
	// Sources say where the domain comes from: "route" and or "manual".
	Sources  []string
	Addrs    []netip.Addr
	DNS      DNSState
	Cert     CertState
	NotAfter time.Time
}

// Checker checks domains against the addresses of this host.
type Checker struct {
	Resolver Resolver
	Probe    CertProbe
	// Here are the addresses of this host: those of its interfaces and the public one.
	Here []netip.Addr
	Now  func() time.Time
}

// Check looks up the A and AAAA records of the name and the certificate this host serves for it.
func (c Checker) Check(ctx context.Context, name string) Domain {
	d := Domain{Name: name}
	d.Addrs, d.DNS = c.dns(ctx, name)
	info, err := c.Probe(ctx, name)
	switch {
	case err != nil:
		d.Cert = CertNone
	case !info.ForName:
		d.Cert, d.NotAfter = CertOtherName, info.NotAfter
	case !info.NotAfter.After(c.Now()):
		d.Cert, d.NotAfter = CertExpired, info.NotAfter
	default:
		d.Cert, d.NotAfter = CertOK, info.NotAfter
	}
	return d
}

func (c Checker) dns(ctx context.Context, name string) ([]netip.Addr, DNSState) {
	ctx, cancel := context.WithTimeout(ctx, dnsTimeout)
	defer cancel()
	type answer struct {
		addrs []netip.Addr
		err   error
	}
	// Side by side, so a name server that is silent holds a name only once.
	four := make(chan answer, 1)
	go func() {
		a, err := c.Resolver.LookupNetIP(ctx, "ip4", name)
		four <- answer{a, err}
	}()
	a, err := c.Resolver.LookupNetIP(ctx, "ip6", name)
	var addrs []netip.Addr
	var failed error
	for _, got := range []answer{<-four, {a, err}} {
		var dnsErr *net.DNSError
		if got.err != nil && !(errors.As(got.err, &dnsErr) && dnsErr.IsNotFound) {
			failed = got.err
		}
		addrs = append(addrs, got.addrs...)
	}
	for i := range addrs {
		addrs[i] = addrs[i].Unmap()
	}
	slices.SortFunc(addrs, netip.Addr.Compare)
	addrs = slices.Compact(addrs)
	switch {
	case len(addrs) == 0 && failed != nil:
		return nil, DNSFailed
	case len(addrs) == 0:
		return nil, DNSNone
	case slices.ContainsFunc(addrs, func(a netip.Addr) bool { return slices.Contains(c.Here, a) }):
		return addrs, DNSHere
	}
	return addrs, DNSElsewhere
}
