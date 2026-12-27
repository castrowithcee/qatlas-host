package recipe

import (
	"errors"
	"net/netip"
	"strings"
	"text/template"
)

// maxAddresses bounds an address list.
const maxAddresses = 64

// AddressList reads IP addresses and CIDR ranges separated by spaces or commas and returns each as a range: an
// address is a range of one. Host names, IPv6 zones and IPv4 addresses written as IPv6 are refused, so a tool
// never has to look up a name or guess which family is meant. Its errors never hold the value.
func AddressList(v string) ([]netip.Prefix, error) {
	entries := strings.FieldsFunc(v, func(r rune) bool { return r == ' ' || r == ',' })
	if len(entries) == 0 || len(entries) > maxAddresses {
		return nil, errors.New("the value must hold 1 to 64 IP addresses or ranges")
	}
	out := make([]netip.Prefix, 0, len(entries))
	for _, e := range entries {
		var p netip.Prefix
		var err error
		if strings.Contains(e, "/") {
			p, err = netip.ParsePrefix(e)
		} else {
			var a netip.Addr
			if a, err = netip.ParseAddr(e); err == nil && a.Zone() == "" {
				p = netip.PrefixFrom(a, a.BitLen())
			}
		}
		if err != nil || !p.IsValid() || p.Addr().Is4In6() {
			return nil, errors.New("the value has an entry that is no IP address or range such as 192.0.2.10 or 192.0.2.0/24")
		}
		out = append(out, p.Masked())
	}
	return out, nil
}

// templateFuncs are the functions a template of a recipe may call.
var templateFuncs = template.FuncMap{"prefixes": prefixes, "seconds": goDuration, "banExpr": banDurationExpr, "pathRegexps": pathRegexps}

// prefixes renders an address list as ranges in their canonical form. Values are checked before they are
// rendered; a value that is no address list renders no entry, so no text of a value reaches the file as it is.
func prefixes(v string) []string {
	list, err := AddressList(v)
	if err != nil {
		return nil
	}
	out := make([]string, len(list))
	for i, p := range list {
		out[i] = p.String()
	}
	return out
}
