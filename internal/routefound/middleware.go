package routefound

import (
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// middlewareChecks are the settings of the common middlewares that qhost can judge, each with what Traefik accepts. A
// router with a middleware that Traefik refuses is not served, so any other setting leaves its state open.
var middlewareChecks = map[string]func(string) bool{
	"compress":                 isTrue,
	"stripprefix.prefixes":     filled,
	"stripprefix.forceslash":   isBool,
	"addprefix.prefix":         filled,
	"redirectscheme.scheme":    filled,
	"redirectscheme.port":      filled,
	"redirectscheme.permanent": isBool,
	"redirectregex.regex":      isRegexp,

	"redirectregex.replacement": filled,
	"redirectregex.permanent":   isBool,
	"basicauth.users":           areUsers,
	"basicauth.realm":           filled,
	"basicauth.removeheader":    isBool,
	"ratelimit.average":         isNumber,
	"ratelimit.burst":           isNumber,
	"ipallowlist.sourcerange":   areRanges,

	"headers.framedeny":               isBool,
	"headers.browserxssfilter":        isBool,
	"headers.contenttypenosniff":      isBool,
	"headers.stsseconds":              isNumber,
	"headers.stsincludesubdomains":    isBool,
	"headers.stspreload":              isBool,
	"headers.forcestsheader":          isBool,
	"headers.customframeoptionsvalue": filled,
	"headers.referrerpolicy":          filled,
	"headers.permissionspolicy":       filled,
	"headers.contentsecuritypolicy":   filled,
}

// middlewareNeeds are the settings without which Traefik refuses the middleware.
var middlewareNeeds = map[string]string{
	"addprefix": "addprefix.prefix", "redirectscheme": "redirectscheme.scheme", "redirectregex": "redirectregex.regex",
	"basicauth": "basicauth.users", "ipallowlist": "ipallowlist.sourcerange",
}

var customHeader = regexp.MustCompile(`^headers\.custom(request|response)headers\.[^.]+$`)

// acceptedMiddleware says that qhost knows Traefik accepts a middleware with these settings.
func acceptedMiddleware(settings []entry) bool {
	var kind string
	var keys []string
	for _, e := range settings {
		key := e.key(0)
		this, _, _ := strings.Cut(key, ".")
		check, known := middlewareChecks[key]
		if kind != "" && this != kind || opaque(e.value) || !customHeader.MatchString(key) && (!known || !check(e.value)) {
			return false
		}
		kind, keys = this, append(keys, key)
	}
	need := middlewareNeeds[kind]
	return kind != "" && (need == "" || slices.Contains(keys, need))
}

func filled(v string) bool { return v != "" }
func isTrue(v string) bool { return v == "" || strings.EqualFold(v, "true") }
func isBool(v string) bool { _, err := strconv.ParseBool(v); return err == nil }
func isNumber(v string) bool {
	n, err := strconv.Atoi(v)
	return err == nil && n >= 0
}
func isRegexp(v string) bool { _, err := regexp.Compile(v); return err == nil && v != "" }

func areUsers(v string) bool {
	return v != "" && !slices.ContainsFunc(list(v), func(u string) bool {
		name, hash, ok := strings.Cut(u, ":")
		return !ok || name == "" || hash == "" || strings.Contains(hash, ":")
	})
}

func areRanges(v string) bool {
	return v != "" && !slices.ContainsFunc(list(v), func(r string) bool {
		_, perr := netip.ParsePrefix(r)
		_, aerr := netip.ParseAddr(r)
		return perr != nil && aerr != nil
	})
}
