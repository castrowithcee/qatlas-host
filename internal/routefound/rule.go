package routefound

import (
	"go/ast"
	"go/parser"
	"go/token"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// answer is what a rule says to a request of which only the host and the path are known.
type answer int

const (
	no answer = iota
	maybe
	yes
)

// rule is a rule of Traefik, read with the parser of Go expressions as Traefik itself does.
type rule struct {
	expr ast.Expr
	// newest says the syntax is that of version 3, where every matcher can be judged.
	newest bool
}

// matchers are the matchers of version 3 with the least and most number of values.
var matchers = map[string][2]int{
	"host": {1, 1}, "hostregexp": {1, 1}, "path": {1, 1}, "pathprefix": {1, 1}, "pathregexp": {1, 1}, "method": {1, 1},
	"clientip": {1, 1}, "header": {2, 2}, "headerregexp": {2, 2}, "query": {1, 2}, "queryregexp": {1, 2},
}

var hostValue = regexp.MustCompile(`^(\*\*?\.)?[\w.:-]+$`)

const maxRuleBytes = 8 << 10

// parseRule reads a rule and reports whether Traefik 3 accepts it.
func parseRule(text string, newest bool) (rule, bool) {
	if len(text) > maxRuleBytes {
		return rule{}, false
	}
	expr, err := parser.ParseExpr(text)
	if err != nil || !validRule(expr) {
		return rule{}, false
	}
	return rule{expr, newest}, true
}

func validRule(e ast.Expr) bool {
	switch e := e.(type) {
	case *ast.ParenExpr:
		return validRule(e.X)
	case *ast.UnaryExpr:
		return e.Op == token.NOT && validRule(e.X)
	case *ast.BinaryExpr:
		return (e.Op == token.LAND || e.Op == token.LOR) && validRule(e.X) && validRule(e.Y)
	case *ast.CallExpr:
		name, values, ok := matcherOf(e)
		n, known := matchers[strings.ToLower(name)]
		if !ok || !known || !matcherName(name) || len(values) < n[0] || len(values) > n[1] || slices.Contains(values, "") {
			return false
		}
		return validValue(strings.ToLower(name), values)
	}
	return false
}

// matcherName accepts the four ways Traefik knows a name: HostRegexp, hostregexp, HOSTREGEXP and Hostregexp.
func matcherName(name string) bool {
	switch lower := strings.ToLower(name); lower {
	case "hostregexp", "pathregexp", "headerregexp", "queryregexp", "pathprefix", "clientip":
		return name == lower || name == strings.ToUpper(name) || name == strings.ToUpper(lower[:1])+lower[1:] ||
			slices.Contains([]string{"HostRegexp", "PathRegexp", "HeaderRegexp", "QueryRegexp", "PathPrefix", "ClientIP"}, name)
	default:
		return name == lower || name == strings.ToUpper(name) || name == strings.ToUpper(lower[:1])+lower[1:]
	}
}

func validValue(name string, values []string) bool {
	last := values[len(values)-1]
	switch name {
	case "host":
		return last == "*" || hostValue.MatchString(last)
	case "path", "pathprefix":
		return strings.HasPrefix(last, "/")
	case "hostregexp", "pathregexp", "headerregexp", "queryregexp":
		_, err := regexp.Compile(last)
		return err == nil
	}
	return true
}

func matcherOf(e *ast.CallExpr) (name string, values []string, ok bool) {
	fn, ok := e.Fun.(*ast.Ident)
	if !ok || e.Ellipsis.IsValid() {
		return "", nil, false
	}
	for _, a := range e.Args {
		lit, isLit := a.(*ast.BasicLit)
		if !isLit || lit.Kind != token.STRING {
			return "", nil, false
		}
		v, err := strconv.Unquote(lit.Value)
		if err != nil {
			return "", nil, false
		}
		values = append(values, v)
	}
	return fn.Name, values, true
}

// match answers for a request to host and path.
func (r rule) match(host, path string) answer { return r.eval(r.expr, host, path) }

func (r rule) eval(e ast.Expr, host, path string) answer {
	switch e := e.(type) {
	case *ast.ParenExpr:
		return r.eval(e.X, host, path)
	case *ast.UnaryExpr:
		return yes - r.eval(e.X, host, path)
	case *ast.BinaryExpr:
		x, y := r.eval(e.X, host, path), r.eval(e.Y, host, path)
		if e.Op == token.LAND {
			return min(x, y)
		}
		return max(x, y)
	case *ast.CallExpr:
		name, values, _ := matcherOf(e)
		return r.evalMatcher(strings.ToLower(name), values[0], host, path)
	}
	return maybe
}

func (r rule) evalMatcher(name, value, host, path string) answer {
	switch name {
	case "host":
		return truth(hostMatches(value, host))
	case "path":
		return truth(value == path)
	case "pathprefix":
		return truth(strings.HasPrefix(path, value))
	case "hostregexp", "pathregexp":
		re, err := regexp.Compile(value)
		if err != nil || !r.newest {
			return maybe
		}
		if name == "hostregexp" {
			return truth(re.MatchString(host))
		}
		return truth(re.MatchString(path))
	}
	return maybe
}

func truth(b bool) answer {
	if b {
		return yes
	}
	return no
}

func hostMatches(pattern, host string) bool {
	pattern = strings.TrimSuffix(strings.ToLower(pattern), ".")
	if pattern == "*" {
		return true
	}
	if suffix, ok := strings.CutPrefix(pattern, "**."); ok {
		return strings.HasSuffix(host, "."+suffix) && len(host) > len(suffix)+1
	}
	if suffix, ok := strings.CutPrefix(pattern, "*."); ok {
		_, rest, dotted := strings.Cut(host, ".")
		return dotted && rest == suffix
	}
	return host == pattern
}

// hosts are the domains the rule can answer, in lower case and without those it only excludes.
func (r rule) hosts() []string { return r.values(r.expr, "host") }

// paths are the paths the rule names, as probes: a request to one of them tells rules for the same domain apart.
func (r rule) paths() []string {
	return append(r.values(r.expr, "path"), r.values(r.expr, "pathprefix")...)
}

func (r rule) values(e ast.Expr, matcher string) []string {
	var out []string
	ast.Inspect(e, func(n ast.Node) bool {
		if not, ok := n.(*ast.UnaryExpr); ok && not.Op == token.NOT {
			return false
		}
		if call, ok := n.(*ast.CallExpr); ok {
			if name, values, _ := matcherOf(call); strings.EqualFold(name, matcher) {
				v := values[0]
				if matcher == "host" {
					v = strings.TrimSuffix(strings.ToLower(v), ".")
				}
				out = append(out, v)
			}
			return false
		}
		return true
	})
	slices.Sort(out)
	return slices.Compact(out)
}

// simple says the rule reads the same in every version of Traefik: only exact hosts and plain paths.
func (r rule) simple() bool {
	ok := true
	ast.Inspect(r.expr, func(n ast.Node) bool {
		if call, isCall := n.(*ast.CallExpr); isCall {
			name, values, _ := matcherOf(call)
			name = strings.ToLower(name)
			ok = ok && (name == "host" && !strings.Contains(values[0], "*") || name == "path" || name == "pathprefix") &&
				!strings.ContainsAny(values[0], "{}")
		}
		return true
	})
	return ok
}

// priority is the one Traefik gives a rule without a number of its own.
func (r rule) priority(text string) int {
	n := len(text)
	for _, h := range r.hosts() {
		if strings.HasPrefix(h, "**.") {
			n -= 2
		}
	}
	return n
}
