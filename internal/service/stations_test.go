package service_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-kit/localipc"

	"github.com/castrowithcee/qatlas-host/internal/channeltest"
	"github.com/castrowithcee/qatlas-host/internal/client"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/deploylog"
	"github.com/castrowithcee/qatlas-host/internal/service"
	"github.com/castrowithcee/qatlas-host/internal/stationkeys"
)

// The invented user IDs of the accounts of the control stations.
const (
	exampleStation        = 4300
	exampleStationPropose = 4301
)

// stationRig is a service with its channels for the control stations; office is a station of each role.
type stationRig struct {
	*harness
	peers    *peers
	channels map[string]localipc.ServiceEndpoint
	homes    map[string]string
	group    string
}

func (r *stationRig) writeKeys(role string, lines ...string) {
	r.t.Helper()
	p := filepath.Join(r.homes[role], ".ssh", "authorized_keys")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *stationRig) writeGroups(sudo string) {
	r.t.Helper()
	if err := os.WriteFile(r.group, []byte("sudo:x:27:"+sudo+"\nqhost:x:990:example-admin\n"), 0o600); err != nil {
		r.t.Fatal(err)
	}
}

func stationLine(id string) string {
	return stationkeys.Key{ID: id, Type: "ssh-ed25519", Key: "AAAAC3NzaC1lZDI1NTE5AAAAIExampleExampleExample00"}.Line()
}

// startStations starts the service of engine with two deployed stacks, of which root is the peer of the harness.
func startStations(t *testing.T, engine string, opts ...func(*service.Config)) *stationRig {
	t.Helper()
	r := &stationRig{peers: &peers{}, channels: map[string]localipc.ServiceEndpoint{}, homes: map[string]string{}}
	passwd := filepath.Join(t.TempDir(), "passwd")
	users := "example-admin:x:4100:4100::/nonexistent:/usr/sbin/nologin\nexample-owner:x:4103:4103::/nonexistent:/bin/sh\n" +
		fmt.Sprintf("%s:x:%d:4300::/nonexistent:/bin/sh\n%s:x:%d:4301::/nonexistent:/bin/sh\n",
			control.StationUser, exampleStation, control.StationProposeUser, exampleStationPropose)
	if err := os.WriteFile(passwd, []byte(users), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, a := range control.StationAccounts() {
		r.channels[a.Role], r.homes[a.Role] = channeltest.Endpoint(t), t.TempDir()
	}
	var seen atomic.Pointer[control.Registry]
	base := withPeers(t, r.peers, &seen)
	r.harness = boundWith(t, &fakeDeployer{}, nil, append([]func(*service.Config){base, func(c *service.Config) {
		r.group = c.GroupFile
		c.PasswdFile, c.StationEndpoints, c.Engine = passwd, r.channels, engine
		service.StationsIn(c, r.homes, uint32(os.Getuid()))
	}}, opts...)...)
	r.writeGroups("example-admin")
	for role := range r.homes {
		r.writeKeys(role, stationLine("office"))
		channeltest.WaitReady(t, r.channels[role])
	}
	return r
}

// ask sends command as the user uid and the station id on the channel of role.
func (r *stationRig) ask(uid uint32, role, id, command string, args any) (json.RawMessage, error) {
	r.peers.as(uid)
	defer r.peers.as(0)
	var out json.RawMessage
	err := client.Do(client.WithStation(context.Background(), id), r.channels[role], 5*time.Second, command, args, &out)
	return out, err
}

func (r *stationRig) stacks(uid uint32, role, id string) error {
	_, err := r.ask(uid, role, id, control.StationStacksCommand, nil)
	return err
}

func TestAControlStationSeesTheStacksAndNothingElseOfThem(t *testing.T) {
	r := startStations(t, "")
	raw, err := r.ask(exampleStation, control.StationRoleRead, "office", control.StationStacksCommand, nil)
	if err != nil {
		t.Fatal(err)
	}
	var res control.StationStacksResult
	if err := json.Unmarshal(raw, &res); err != nil {
		t.Fatal(err)
	}
	var st control.StatusResult
	if err := r.call(control.StatusCommand, nil, &st); err != nil {
		t.Fatal(err)
	}
	if len(res.Stacks) != len(st.Engine.Stacks) || len(res.Stacks) == 0 || res.Unanswered || res.More {
		t.Fatalf("stacks %+v, status %+v", res, st.Engine.Stacks)
	}
	if i := slices.IndexFunc(res.Stacks, func(s control.StationStack) bool { return s.Engine != control.EngineSystem || s.State == "" }); i >= 0 {
		t.Errorf("stack %+v", res.Stacks[i])
	}
	hidden := []string{r.dir, r.url}
	for _, s := range st.Engine.Stacks {
		hidden = append(hidden, s.Deployed)
	}
	if i := slices.IndexFunc(hidden, func(v string) bool { return v != "" && strings.Contains(string(raw), v) }); i >= 0 {
		t.Errorf("the answer holds %q: %s", hidden[i], raw)
	}
	if i := slices.IndexFunc(res.Stacks, func(s control.StationStack) bool { return s.LastRun != nil && s.LastResult == "succeeded" }); i < 0 {
		t.Errorf("no stack with its last run: %s", raw)
	}
}

func TestTheRoleOfAControlStationComesFromItsUserIDAlone(t *testing.T) {
	r := startStations(t, "")
	for _, tc := range []struct {
		uid  uint32
		role string
		code string
	}{
		{exampleStation, control.StationRoleRead, ""}, {exampleStationPropose, control.StationRolePropose, ""},
		{exampleStation, control.StationRolePropose, control.CodeNoAccess}, {exampleStationPropose, control.StationRoleRead, control.CodeNoAccess},
		{0, control.StationRoleRead, control.CodeNoAccess}, {exampleAdmin, control.StationRoleRead, control.CodeNoAccess},
		{exampleOutsider, control.StationRolePropose, control.CodeNoAccess},
	} {
		err := r.stacks(tc.uid, tc.role, "office")
		if tc.code == "" && err != nil {
			t.Errorf("uid %d on %s: %v", tc.uid, tc.role, err)
		} else if tc.code != "" {
			wantCode(t, err, tc.code)
		}
	}
	// The channel for administrators refuses both accounts whatever they ask.
	for _, uid := range []uint32{exampleStation, exampleStationPropose} {
		r.peers.as(uid)
		for _, command := range []string{control.StationStacksCommand, control.StatusCommand, control.StationAccessShowCommand} {
			wantCode(t, r.call(command, nil, nil), control.CodeNoAccess)
		}
	}
	r.peers.as(exampleAdmin)
	wantCode(t, r.call(control.StationStacksCommand, nil, nil), control.CodeUnknownCommand)
}

func TestAControlStationNeedsItsLineInTheKeyFileAtEveryRequest(t *testing.T) {
	r := startStations(t, "")
	r.peers.as(exampleStation)
	ctx := client.WithStation(context.Background(), "office")
	c, err := client.Dial(ctx, r.channels[control.StationRoleRead])
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	if err := c.Call(ctx, control.StationStacksCommand, nil, nil); err != nil {
		t.Fatal(err)
	}
	r.writeKeys(control.StationRoleRead, stationLine("other"))
	wantCode(t, c.Call(ctx, control.StationStacksCommand, nil, nil), control.CodeNotAllowed)

	invitation := stationkeys.Invitation{ID: "guest", Key: "AAAAC3NzaC1lZDI1NTE5AAAAIExampleExampleExample00", Role: control.StationRoleRead, Expires: time.Now().Add(time.Hour)}
	r.writeKeys(control.StationRoleRead, invitation.Line())
	wantCode(t, r.stacks(exampleStation, control.StationRoleRead, "guest"), control.CodeNotAllowed)
	if err := os.Remove(filepath.Join(r.homes[control.StationRoleRead], ".ssh", "authorized_keys")); err != nil {
		t.Fatal(err)
	}
	wantCode(t, r.stacks(exampleStation, control.StationRoleRead, "office"), control.CodeNotAllowed)
}

func TestAControlStationGetsOnlyTheCommandsOfItsList(t *testing.T) {
	r := startStations(t, "")
	refusals := 0
	for _, command := range []string{control.StatusCommand, control.DeployCommand, control.StationAccessShowCommand, control.ProposalSubmitCommand, "no.such-command"} {
		for _, a := range control.StationAccounts() {
			uid := map[string]uint32{control.StationRoleRead: exampleStation, control.StationRolePropose: exampleStationPropose}[a.Role]
			_, err := r.ask(uid, a.Role, "office", command, nil)
			wantCode(t, err, control.CodeNotAllowed)
			refusals++
		}
	}
	_, err := r.ask(exampleStation, control.StationRoleRead, "office", control.StationStacksCommand, map[string]string{"stack": "x"})
	wantCode(t, err, control.CodeBadRequest)
	wantCode(t, r.stacks(exampleStation, control.StationRoleRead, "Not An Id"), control.CodeBadRequest)
	if err := r.stacks(exampleStation, control.StationRoleRead, "office"); err != nil {
		t.Fatal(err)
	}
	r.wantLog(refusals)
}

// wantLog checks the action log after a question that was answered, one of an id of another form before it and refused
// commands of the station office before that.
func (r *stationRig) wantLog(refusals int) {
	t := r.t
	t.Helper()
	page, err := deploylog.Read(filepath.Join(r.state, deploylog.DirName), deploylog.Query{Limit: 100})
	if err != nil {
		t.Fatal(err)
	}
	last := page.Records[0].Entry
	if last.Station != "office" || last.Command != control.StationStacksCommand || last.Result != deploylog.ResultSuccess || *last.ClientUID != exampleStation {
		t.Errorf("entry of the question %+v", last)
	}
	if bad := page.Records[1].Entry; bad.Station != "" || bad.ErrorCode != control.CodeBadRequest {
		t.Errorf("entry of an id of another form %+v", bad)
	}
	refused := slices.DeleteFunc(page.Records[3:], func(rec deploylog.Record) bool {
		return rec.Entry.ErrorCode != control.CodeNotAllowed // root, as which the test set the service up
	})
	named := slices.ContainsFunc(refused, func(rec deploylog.Record) bool { return rec.Entry.Station != "office" || rec.Entry.Command != "" })
	if len(refused) != refusals || named {
		t.Errorf("entries of %d refusals: %+v", refusals, refused)
	}
	var list control.DeployLogListResult
	if err := r.call(control.HostLogListCommand, control.HostLogListArgs{Action: control.StationStacksCommand, Limit: 1}, &list); err != nil ||
		len(list.Entries) != 1 || list.Entries[0].Station != "office" {
		t.Errorf("the log shows %+v, %v", list, err)
	}
}

func TestConnectionsOfControlStationsTakeNoPlaceOfAnAdministrator(t *testing.T) {
	r := startStations(t, "")
	r.peers.as(exampleStation)
	for range 8 {
		c, err := client.Dial(context.Background(), r.channels[control.StationRoleRead])
		if err != nil {
			t.Fatal(err)
		}
		defer c.Close()
	}
	r.peers.as(0)
	if err := r.call(control.StatusCommand, nil, nil); err != nil {
		t.Fatal(err)
	}
	if err := r.stacks(exampleStationPropose, control.StationRolePropose, "office"); err != nil {
		t.Fatalf("the other role: %v", err)
	}
}

func TestAnInstanceOfAUserWithoutAdminRightAnswersOnlyOnceSwitchedOn(t *testing.T) {
	r := startStations(t, "rootless:example-owner")
	asks := func() error { return r.stacks(exampleStation, control.StationRoleRead, "office") }
	wantCode(t, asks(), control.CodeStationsOff)

	on, off := true, false
	r.peers.as(exampleAdmin)
	var info control.StationAccessInfo
	if err := r.call(control.StationAccessShowCommand, nil, &info); err != nil || info.On || info.Always {
		t.Fatalf("show = %+v, %v", info, err)
	}
	wantCode(t, r.call(control.StationAccessSetCommand, control.StationAccessArgs{On: &on}, nil), control.CodeNotRoot)
	r.peers.as(0)
	wantCode(t, r.call(control.StationAccessSetCommand, nil, nil), control.CodeBadRequest)
	if err := r.call(control.StationAccessSetCommand, control.StationAccessArgs{On: &on}, &info); err != nil || !info.On {
		t.Fatalf("on = %+v, %v", info, err)
	}
	if err := asks(); err != nil {
		t.Fatal(err)
	}
	// Any doubt about the file means off.
	file := filepath.Join(r.state, "station-access.json")
	if err := os.WriteFile(file, []byte(`{"schema":9,"on":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	wantCode(t, asks(), control.CodeStationsOff)
	if err := os.Remove(file); err != nil {
		t.Fatal(err)
	}
	if err := r.call(control.StationAccessSetCommand, control.StationAccessArgs{On: &off}, &info); err != nil || info.On {
		t.Fatalf("off = %+v, %v", info, err)
	}
	wantCode(t, asks(), control.CodeStationsOff)

	// The right is read at every request: the instance of an administrator always answers and has nothing to switch.
	r.writeGroups("example-admin,example-owner")
	if err := asks(); err != nil {
		t.Fatal(err)
	}
	wantCode(t, r.call(control.StationAccessSetCommand, control.StationAccessArgs{On: &off}, nil), control.CodeInvalid)
	r.writeGroups("example-admin")
	wantCode(t, asks(), control.CodeStationsOff)
}
