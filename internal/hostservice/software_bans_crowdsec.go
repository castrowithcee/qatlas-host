package hostservice

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"net/http"
	"net/netip"
	"net/url"
	"os"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/credentials"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// The host service reads the decisions of CrowdSec from its local API (LAPI) as the bouncer qhost-reader, with the
// read key in its vault. The answer is data of another service: its size is bounded, every field is checked, and
// what cannot be read is left out and counted.
const (
	crowdsecReadTimeout = 5 * time.Second
	// maxCrowdSecAnswer bounds the bytes read of one answer; a list cut there counts as not complete.
	maxCrowdSecAnswer = 2 << 20
)

// crowdsecOrigins are the decisions listed: those CrowdSec made from the logs of this host and those made by hand
// with cscli. The shared block list of the central service (origin CAPI) and subscribed lists hold thousands of
// addresses that this host never saw, so they are left out, as cscli decisions list leaves them out by default.
var crowdsecOrigins = []string{"crowdsec", "cscli"}

// crowdsecScenario is the form of a scenario shown in the column Jail, such as crowdsecurity/ssh-bf.
var crowdsecScenario = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}(/[A-Za-z0-9][A-Za-z0-9_.-]{0,63})?$`)

// lapiDecision is the part of a decision of GET /v1/decisions that is read. The local API gives no start of a
// decision, only the time it has left as a Go duration.
type lapiDecision struct {
	Origin   string `json:"origin"`
	Scenario string `json:"scenario"`
	Scope    string `json:"scope"`
	Type     string `json:"type"`
	Value    string `json:"value"`
	Duration string `json:"duration"`
}

type crowdsecRead struct {
	state     string
	bans      []control.SoftwareBan
	skipped   int
	truncated bool
}

// crowdsecBans reads at most limit bans of CrowdSec. The read key never leaves this function except in the header
// of the request to the loopback address of the local API.
func (s *server) crowdsecBans(limit int) crowdsecRead {
	entry, ok := s.crowdsecEntry()
	if !ok {
		if _, err := os.Stat(s.cscliPath); err == nil {
			return crowdsecRead{state: control.BanStateNoReadKey}
		}
		return crowdsecRead{state: control.BanStateNotInstalled}
	}
	address := entry.Settings[recipes.CrowdSecLAPISetting]
	if recipes.ValidCrowdSecLAPIAddress(address) != nil {
		s.log.Warn("the recipe state holds no local address of the local API of CrowdSec")
		return crowdsecRead{state: control.BanStateNotRunning}
	}
	key, err := s.crowdsecKey()
	switch {
	case errors.Is(err, credentials.ErrLocked):
		return crowdsecRead{state: control.BanStateVaultLocked}
	case err != nil:
		return crowdsecRead{state: control.BanStateNoReadKey}
	}
	ctx, cancel := context.WithTimeout(context.Background(), crowdsecReadTimeout)
	defer cancel()
	q := url.Values{"type": {"ban"}, "origins": {strings.Join(crowdsecOrigins, ",")}, "limit": {strconv.Itoa(limit + 1)}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+address+"/v1/decisions?"+q.Encode(), nil)
	if err != nil {
		return crowdsecRead{state: control.BanStateNotRunning}
	}
	req.Header.Set("X-Api-Key", key)
	req.Header.Set("User-Agent", "qhost")
	resp, err := crowdsecClient.Do(req)
	if err != nil {
		return crowdsecRead{state: control.BanStateNotRunning}
	}
	defer func() { _ = resp.Body.Close() }()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return crowdsecRead{state: control.BanStateNoReadKey}
	case resp.StatusCode != http.StatusOK:
		s.log.Warn("the local API of CrowdSec refused the list of decisions", "status", resp.StatusCode)
		return crowdsecRead{state: control.BanStateNotRunning}
	}
	out, err := s.readDecisions(io.LimitReader(resp.Body, maxCrowdSecAnswer), limit)
	if err != nil {
		s.log.Warn("the local API of CrowdSec answered no list of decisions")
		return crowdsecRead{state: control.BanStateNotRunning}
	}
	return out
}

// crowdsecClient never uses a proxy and never follows a redirect, so the read key goes to the local API only.
var crowdsecClient = &http.Client{
	Transport:     &http.Transport{Proxy: nil, DisableKeepAlives: true, ResponseHeaderTimeout: crowdsecReadTimeout},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// crowdsecEntry is the entry of CrowdSec in the state of the recipes; without one qhost does not lead CrowdSec and
// has no read key for it.
func (s *server) crowdsecEntry() (recipe.Entry, bool) {
	data, err := os.ReadFile(s.recipeState)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			s.log.Warn("the recipe state cannot be read", "error", err)
		}
		return recipe.Entry{}, false
	}
	st, err := recipe.ParseState(data)
	if err != nil {
		s.log.Warn("the recipe state cannot be read", "error", err)
		return recipe.Entry{}, false
	}
	e, ok := st.Recipes[recipes.CrowdSecRecipeName]
	return e, ok
}

func (s *server) crowdsecKey() (string, error) {
	store, err := s.vaultStore()
	if err != nil {
		return "", err
	}
	return store.Value(recipe.SecretName(recipes.CrowdSecRecipeName, recipe.CrowdSecReaderKey))
}

// readDecisions reads the JSON list of decisions one by one; null is an empty list. A decision that cannot be read
// is counted in skipped; a list that breaks off is truncated, an answer that is no list an error.
func (s *server) readDecisions(r io.Reader, limit int) (crowdsecRead, error) {
	out := crowdsecRead{state: control.BanStateOK}
	dec := json.NewDecoder(r)
	switch tok, err := dec.Token(); {
	case err != nil:
		return out, err
	case tok == nil:
		return out, nil
	case tok != json.Delim('['):
		return out, errors.New("not a list")
	}
	now := s.now().UTC().Truncate(time.Second)
	for dec.More() {
		if len(out.bans) == limit {
			out.truncated = true
			break
		}
		var d lapiDecision
		var typeErr *json.UnmarshalTypeError
		if err := dec.Decode(&d); errors.As(err, &typeErr) {
			out.skipped++
			continue
		} else if err != nil {
			out.truncated = true
			break
		}
		if b, ok, unreadable := crowdsecBan(d, now); ok {
			out.bans = append(out.bans, b)
		} else if unreadable {
			out.skipped++
		}
	}
	return out, nil
}

// crowdsecBan turns a decision into a row. A decision of another type or origin, which the query left out
// already, and one that has expired are no ban and not unreadable.
func crowdsecBan(d lapiDecision, now time.Time) (b control.SoftwareBan, ok, unreadable bool) {
	jail := ""
	switch {
	case d.Type != "ban":
		return b, false, false
	case d.Origin == "cscli":
		jail = "cscli"
	case d.Origin != "crowdsec":
		return b, false, false
	case crowdsecScenario.MatchString(d.Scenario):
		jail = d.Scenario
	default:
		jail = "crowdsec"
	}
	var address string
	switch {
	case strings.EqualFold(d.Scope, "ip"):
		a, err := netip.ParseAddr(d.Value)
		if err != nil || a.Zone() != "" {
			return b, false, true
		}
		address = a.String()
	case strings.EqualFold(d.Scope, "range"):
		p, err := netip.ParsePrefix(d.Value)
		if err != nil {
			return b, false, true
		}
		address = p.Masked().String()
	default:
		// A country, an AS or a user name is no address the firewall bouncer blocks.
		return b, false, true
	}
	left, err := time.ParseDuration(d.Duration)
	switch {
	case err != nil:
		return b, false, true
	case left <= 0:
		return b, false, false
	}
	until := now.Add(left.Round(time.Second))
	return control.SoftwareBan{Tool: control.BanToolCrowdSec, Jail: jail, Address: address, Until: &until}, true, false
}
