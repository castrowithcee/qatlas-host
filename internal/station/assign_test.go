package station

import (
	"encoding/json"
	"strings"
	"sync"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/pairclient/pairclienttest"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
	"github.com/castrowithcee/qatlas-host/internal/stationquery"
)

const (
	permitsProfiles = `{"v":1,"ok":true,"result":{"groups":[{"group":"profiles","actions":["profile.receive"]}]}}`
	permitsNothing  = `{"v":1,"ok":true,"result":{"groups":[]}}`
)

// assignHost is a coupled host that takes profiles, says permits about its permissions and answers an order with order,
// the number of which replaces NUMBER.
type assignHost struct {
	name string
	mu   sync.Mutex
	// orders and proposals are the lines of those the host read.
	orders, proposals []string
}

func newAssignHost(t *testing.T, files pairings.Folder, permits, order string) *assignHost {
	t.Helper()
	key, err := pairings.LoadOrCreateKey(files)
	if err != nil {
		t.Fatal(err)
	}
	a := &assignHost{}
	h := pairclienttest.Start(t, pairclienttest.Options{Invite: key.PublicKey(), Role: control.StationRolePropose, Answer: func(line string) []byte {
		a.mu.Lock()
		defer a.mu.Unlock()
		switch {
		case strings.Contains(line, `"`+control.StationPermissionsCommand+`"`):
			return []byte(permits + "\n")
		case strings.Contains(line, `"`+control.StationOrderCommand+`"`):
			a.orders = append(a.orders, line)
			return []byte(strings.ReplaceAll(order, "NUMBER", numberOf(t, line)) + "\n")
		case strings.Contains(line, `"`+control.StationProfileCommand+`"`):
			a.proposals = append(a.proposals, line)
			return []byte(keptProfile + "\n")
		}
		return []byte(takesProfiles + "\n")
	}})
	p := pairings.Pairing{Address: h.Address, Port: h.Port, HostKeyType: h.KeyType, HostKeyFingerprint: h.Fingerprint, ID: strings.Repeat("o", 32),
		Role: control.StationRolePropose}
	if err := pairings.Open(files).Add(p); err != nil {
		t.Fatal(err)
	}
	a.name = stationquery.Name(p)
	return a
}

func numberOf(t *testing.T, line string) string {
	var req struct{ Args control.StationOrderArgs }
	var signed struct{ Order []byte }
	var order struct{ Number string }
	if err := json.Unmarshal([]byte(line), &req); err != nil {
		t.Error(err)
	}
	if err := json.Unmarshal(req.Args.Order, &signed); err != nil {
		t.Error(err)
	}
	if err := json.Unmarshal(signed.Order, &order); err != nil {
		t.Error(err)
	}
	return order.Number
}

func assignTo(t *testing.T, files pairings.Folder, a control.ProfileProposeArgs) control.ProfileHost {
	t.Helper()
	res, err := moveStation(t, files).ProposeProfile(a, 1)
	if err != nil || len(res.Hosts) != 1 {
		t.Fatalf("%+v, %v", res, err)
	}
	return res.Hosts[0]
}

func TestAProfileIsAssignedOnlyAsShownAndSentOnce(t *testing.T) {
	const done = `{"v":1,"ok":true,"result":{"number":"NUMBER","state":"done","profile":{"aligned":2,"waiting":1,"open":0,"proposal":"h-0123456789abcdef"}}}`
	refused := func(code string) string {
		return `{"v":1,"ok":false,"error":{"code":"` + code + `","message":"x"}}`
	}
	for name, c := range map[string]struct {
		permits, order    string
		shown             bool
		way, state        string
		orders, proposals int
	}{
		"permitted":       {permitsProfiles, done, true, control.ProfileWayDirect, control.ProfileHostDone, 1, 0},
		"gained":          {permitsProfiles, done, false, control.ProfileWayProposal, control.ProfileHostSubmitted, 0, 1},
		"lost":            {permitsNothing, refused(control.CodeOrderNotPermitted), true, control.ProfileWayProposal, control.ProfileHostSubmitted, 1, 1},
		"no runner":       {permitsProfiles, refused(control.CodeOrderUnavailable), true, control.ProfileWayProposal, control.ProfileHostSubmitted, 1, 1},
		"busy":            {permitsProfiles, refused(control.CodeOrderBusy), true, control.ProfileWayDirect, control.ProfileHostRefused, 1, 0},
		"no answer":       {permitsProfiles, "nonsense", true, control.ProfileWayDirect, control.ProfileHostUnclear, 1, 0},
		"number was used": {permitsProfiles, refused(control.CodeOrderUsed), true, control.ProfileWayDirect, control.ProfileHostUnclear, 1, 0},
	} {
		files := pairings.Folder(t.TempDir())
		host := newAssignHost(t, files, c.permits, c.order)
		args := control.ProfileProposeArgs{Hosts: []string{host.name}, Layer: "role", Profile: "format: 1\n", Confirm: true}
		if c.shown {
			args.Direct = []string{host.name}
		}
		got := assignTo(t, files, args)
		if got.Way != c.way || got.State != c.state || len(host.orders) != c.orders || len(host.proposals) != c.proposals {
			t.Errorf("%s: %+v, %d orders, %d proposals", name, got, len(host.orders), len(host.proposals))
		}
		if c.state == control.ProfileHostDone && (got.Run == nil || got.Run.Aligned != 2 || got.Run.Waiting != 1 || got.Number == "") {
			t.Errorf("%s: %+v", name, got)
		}
		if c.state == control.ProfileHostUnclear && got.Number == "" {
			t.Errorf("%s: no number to ask with: %+v", name, got)
		}
	}
}

func TestALookSaysWhichWayEachHostGoes(t *testing.T) {
	for permits, way := range map[string]string{permitsProfiles: control.ProfileWayDirect, permitsNothing: control.ProfileWayProposal, "nonsense": control.ProfileWayProposal} {
		files := pairings.Folder(t.TempDir())
		host := newAssignHost(t, files, permits, "nonsense")
		got := assignTo(t, files, control.ProfileProposeArgs{Hosts: []string{host.name}, Layer: "role", Profile: "format: 1\n"})
		if got.State != control.ProfileHostReady || got.Way != way || len(host.orders)+len(host.proposals) != 0 {
			t.Errorf("%s: %+v", permits, got)
		}
	}
}

// An order carries the profile beside it, so both together must stay within what a host reads of one request.
func TestAnOrderWithTheLargestProfileFitsIntoOneRequest(t *testing.T) {
	files := pairings.Folder(t.TempDir())
	host := newAssignHost(t, files, permitsProfiles, `{"v":1,"ok":true,"result":{"number":"NUMBER","state":"done"}}`)
	args := control.ProfileProposeArgs{Hosts: []string{host.name}, Layer: "deviation", Profile: "format: 1\n#", Confirm: true}
	raw, err := json.Marshal(args)
	if err != nil {
		t.Fatal(err)
	}
	args.Profile += strings.Repeat("x", control.ProfileProposeMaxBytes-len(raw))
	args.Direct = []string{host.name}
	if err := args.Check(); err != nil {
		t.Fatal(err)
	}
	got := assignTo(t, files, args)
	if got.State != control.ProfileHostDone || len(host.orders) != 1 {
		t.Fatalf("%+v", got)
	}
	if size, limit := len(host.orders[0]), control.StationMaxRequest(control.StationRolePropose); size > limit {
		t.Errorf("the request has %d bytes, the host reads %d", size, limit)
	}
}
