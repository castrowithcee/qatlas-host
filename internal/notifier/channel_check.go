package notifier

import (
	"errors"
	"net"
	"net/mail"
	"net/url"

	"github.com/castrowithcee/qatlas-host/internal/credentials"
)

func checkAddress(s string) error {
	a, err := mail.ParseAddress(s)
	if err != nil || a.Address != s || len(s) > 254 {
		return errors.New("address")
	}
	return nil
}

// checkURL accepts an absolute http or https address without user information. The kit decides at delivery
// which hosts may use plain http. A base URL may not carry a query or fragment.
func checkURL(raw, what string, base bool) error {
	bad := invalid(what + " must be an absolute https address without user information")
	if raw == "" || len(raw) > credentials.MaxValueBytes || !plain(raw) {
		return bad
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || u.User != nil || u.Fragment != "" {
		return bad
	}
	// The kit sends plain http only to the local machine; refusing it here keeps a channel from being stored
	// that could never deliver.
	if u.Scheme != "https" && (u.Scheme != "http" || !loopback(u.Hostname())) {
		return bad
	}
	if base && (u.RawQuery != "" || len(raw) > maxFieldLen) {
		return bad
	}
	return nil
}

func loopback(host string) bool {
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
