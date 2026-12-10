package routes

import "fmt"

// RenderCaddy returns the file of Caddy for one route: a site block with the domain, a certificate from Caddy's own
// authority for the internal kind (the ACME default needs no line), and the proxy to the target. The route must be
// valid; RenderCaddy checks it again, because its values are written into the Caddyfile.
func RenderCaddy(r Route, gateway Gateway) ([]byte, error) {
	r, err := r.Check()
	if err != nil {
		return nil, err
	}
	url, err := upstream(r.Target, gateway)
	if err != nil {
		return nil, err
	}
	tls := ""
	if r.Cert == CertInternal {
		tls = "\ttls internal\n"
	}
	return []byte(fmt.Sprintf("%s\n%s {\n%s\treverse_proxy %s\n}\n", fileMarker, r.Domain, tls, url)), nil
}
