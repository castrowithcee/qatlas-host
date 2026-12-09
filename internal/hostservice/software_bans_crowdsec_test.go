package hostservice

import (
	"crypto/rand"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/host/roothelper"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// crowdsecEnv is a host service with fail2ban behind a fake root helper, an invented local API of CrowdSec and
// the files where the service looks for CrowdSec.
type crowdsecEnv struct {
	env
	state, cscli string
	key          string
	answer       func(w http.ResponseWriter, r *http.Request)
	lapi         *httptest.Server
}

func startCrowdSec(t *testing.T) *crowdsecEnv {
	t.Helper()
	socket, seen := fakeHelper(t, result(t, roothelper.Fail2banBans{State: roothelper.Fail2banOK, Bans: []roothelper.Ban{
		{Jail: "sshd", Address: "198.51.100.2", Since: time.Unix(1767312000, 0).UTC()}}}))
	go func() {
		for range seen { // the helper blocks once its channel is full
		}
	}()
	dir := t.TempDir()
	c := &crowdsecEnv{state: filepath.Join(dir, "recipes.json"), cscli: filepath.Join(dir, "cscli"), key: rand.Text()}
	c.lapi = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { c.answer(w, r) }))
	t.Cleanup(c.lapi.Close)
	c.env = startCfg(t, func(net.Conn) (uint32, error) { return 0, nil }, func(_ string, cfg *Config) {
		cfg.helperSocket, cfg.vaultWorkFactor, cfg.recipeState, cfg.cscliPath = socket, 10, c.state, c.cscli
	})
	return c
}

// lead writes the state of the recipes with CrowdSec at the address of the invented local API.
func (c *crowdsecEnv) lead(t *testing.T) {
	t.Helper()
	st := recipe.NewState().With(recipes.CrowdSecRecipeName, &recipe.Entry{Origin: recipe.OriginTakenOver,
		Settings: map[string]string{recipes.CrowdSecLAPISetting: strings.TrimPrefix(c.lapi.URL, "http://")}})
	data, err := st.Marshal()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(c.state, data, 0o600); err != nil {
		t.Fatal(err)
	}
}

func (c *crowdsecEnv) storeKey(t *testing.T) {
	t.Helper()
	if err := c.do(control.SoftwareSecretsSetCommand, control.SoftwareSecretsSetArgs{Recipe: recipes.CrowdSecRecipeName,
		Secrets: map[string]string{recipe.CrowdSecReaderKey: c.key}}, nil); err != nil {
		t.Fatal(err)
	}
}

func (c *crowdsecEnv) bans(t *testing.T) (control.SoftwareBansResult, string) {
	t.Helper()
	var raw json.RawMessage
	if err := c.do(control.HostSoftwareBansCommand, nil, &raw); err != nil {
		t.Fatal(err)
	}
	var res control.SoftwareBansResult
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatal(err)
	}
	return res, string(raw)
}

func crowdsecState(res control.SoftwareBansResult) string {
	for _, tool := range res.Tools {
		if tool.Tool == control.BanToolCrowdSec {
			return tool.State
		}
	}
	return ""
}

func TestCrowdSecBansAreReadWithTheKeyAndCheckedOneByOne(t *testing.T) {
	c := startCrowdSec(t)
	c.lead(t)
	c.storeKey(t)
	var query string
	c.answer = func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/decisions" || r.Header.Get("X-Api-Key") != c.key {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		query = r.URL.RawQuery
		_, _ = w.Write([]byte(`[
			{"origin":"crowdsec","scenario":"crowdsecurity/ssh-bf","scope":"Ip","type":"ban","value":"192.0.2.7","duration":"3h59m50.4s"},
			{"origin":"cscli","scenario":"manual 'ban' from 'x'","scope":"Ip","type":"ban","value":"2001:DB8::1","duration":"10m"},
			{"origin":"crowdsec","scenario":"evil\u001b[31m","scope":"Range","type":"ban","value":"203.0.113.9/24","duration":"1h"},
			{"origin":"crowdsec","scenario":"a/b","scope":"Ip","type":"ban","value":"-not-an-address","duration":"1h"},
			{"origin":"crowdsec","scenario":"a/b","scope":"Country","type":"ban","value":"XX","duration":"1h"},
			{"origin":"crowdsec","scenario":"a/b","scope":"Ip","type":"ban","value":"192.0.2.8","duration":"soon"},
			{"origin":"crowdsec","scenario":"a/b","scope":"Ip","type":"ban","value":42,"duration":"1h"},
			{"origin":"crowdsec","scenario":"a/b","scope":"Ip","type":"ban","value":"192.0.2.9","duration":"-3s"},
			{"origin":"CAPI","scenario":"a/b","scope":"Ip","type":"ban","value":"192.0.2.10","duration":"1h"},
			{"origin":"crowdsec","scenario":"a/b","scope":"Ip","type":"captcha","value":"192.0.2.11","duration":"1h"}
		]`))
	}
	res, raw := c.bans(t)
	if crowdsecState(res) != control.BanStateOK || res.Skipped != 4 || res.Truncated {
		t.Fatalf("result %s", raw)
	}
	wantCrowdSecRows(t, res, raw)
	if !strings.Contains(query, "type=ban") || !strings.Contains(query, "origins=crowdsec%2Ccscli") || !strings.Contains(query, "limit=") {
		t.Errorf("query %q", query)
	}
	noSecret(t, "the answer", raw, c.key)
	noSecretInLog(t, c.env, c.key)
}

// wantCrowdSecRows checks the rows of the decisions that TestCrowdSecBansAreReadWithTheKeyAndCheckedOneByOne serves,
// next to the one ban of fail2ban.
func wantCrowdSecRows(t *testing.T, res control.SoftwareBansResult, raw string) {
	t.Helper()
	now := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	got := map[string]control.SoftwareBan{}
	for _, b := range res.Bans {
		got[b.Tool+" "+b.Address] = b
	}
	want := map[string]struct {
		jail string
		left time.Duration
	}{
		"crowdsec 192.0.2.7":      {"crowdsecurity/ssh-bf", 3*time.Hour + 59*time.Minute + 50*time.Second},
		"crowdsec 2001:db8::1":    {"cscli", 10 * time.Minute},
		"crowdsec 203.0.113.0/24": {"crowdsec", time.Hour},
	}
	if len(got) != len(want)+1 || got["fail2ban 198.51.100.2"].Since == nil {
		t.Fatalf("bans %s", raw)
	}
	for k, w := range want {
		b := got[k]
		if b.Jail != w.jail || b.Since != nil || b.Until == nil || !b.Until.Equal(now.Add(w.left)) {
			t.Errorf("%s: %+v", k, b)
		}
	}
}

func TestCrowdSecBansNameWhyTheyCannotBeRead(t *testing.T) {
	c := startCrowdSec(t)
	if res, raw := c.bans(t); crowdsecState(res) != control.BanStateNotInstalled || len(res.Bans) != 1 {
		t.Fatalf("no CrowdSec: %s", raw)
	}
	if err := os.WriteFile(c.cscli, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if res, raw := c.bans(t); crowdsecState(res) != control.BanStateNoReadKey {
		t.Fatalf("a CrowdSec qhost does not lead: %s", raw)
	}
	c.lead(t)
	if res, raw := c.bans(t); crowdsecState(res) != control.BanStateNoReadKey {
		t.Fatalf("no key in the vault: %s", raw)
	}
	c.storeKey(t)
	for name, tc := range map[string]struct {
		answer func(w http.ResponseWriter, r *http.Request)
		state  string
	}{
		"key refused": {func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusForbidden) }, control.BanStateNoReadKey},
		"failure":     {func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusInternalServerError) }, control.BanStateNotRunning},
		"no list":     {func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(`{"message":"x"}`)) }, control.BanStateNotRunning},
		"redirect": {func(w http.ResponseWriter, r *http.Request) {
			http.Redirect(w, r, "http://192.0.2.1/", http.StatusFound)
		}, control.BanStateNotRunning},
		"no decisions": {func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("null")) }, control.BanStateOK},
	} {
		c.answer = tc.answer
		if res, raw := c.bans(t); crowdsecState(res) != tc.state || len(res.Bans) != 1 {
			t.Errorf("%s: %s", name, raw)
		}
	}
	c.lapi.Close()
	if res, raw := c.bans(t); crowdsecState(res) != control.BanStateNotRunning || len(res.Bans) != 1 {
		t.Fatalf("not running: %s", raw)
	}
	noSecretInLog(t, c.env, c.key)
}

func TestCrowdSecBansStopAtTheLimitAndAtABrokenList(t *testing.T) {
	s := &server{now: func() time.Time { return time.Unix(0, 0) }}
	one := `{"origin":"cscli","scope":"Ip","type":"ban","value":"192.0.2.7","duration":"1m"}`
	out, err := s.readDecisions(strings.NewReader("["+one+","+one+","+one+"]"), 2)
	if err != nil || len(out.bans) != 2 || !out.truncated {
		t.Fatalf("limit: %+v %v", out, err)
	}
	out, err = s.readDecisions(strings.NewReader("["+one+","+one[:20]), 5)
	if err != nil || len(out.bans) != 1 || !out.truncated {
		t.Fatalf("broken: %+v %v", out, err)
	}
}
