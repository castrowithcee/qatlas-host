package hostchange

import (
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/host/vpnhub"
)

// layerLists are the lists of all objects of firewalld, in a fixed order.
func (f *policyWorld) layerLists() string {
	out := ""
	for name, l := range f.snapshot() {
		for object, lists := range l.objects {
			for _, list := range lists {
				slices.Sort(list)
			}
			out += fmt.Sprintf("%s %s %v\n", name, object, lists)
		}
		slices.Sort(l.direct)
		out += fmt.Sprintf("%s direct %v\n", name, l.direct)
	}
	return sortedLines(out)
}

func (w *vpnWorld) state(t *testing.T) string {
	return files(t, w.fw.root) + fmt.Sprintln(w.forward, w.active, w.enabled) + fmt.Sprintln(w.peers) + fmt.Sprintln(w.nat)
}

// vpnCut is the action on the host w; world is firewalld where it leads.
func vpnCut(w *vpnWorld, world *policyWorld, r *Runner, action string, args ...string) cutHost {
	h := voluntary(r, w.fw.root, action, "", args...)
	h.state = func(t *testing.T) string {
		if world != nil {
			return w.state(t) + world.layerLists()
		}
		return w.state(t)
	}
	return h
}

func vpnSetupCutHost(t *testing.T) cutHost {
	w, r := newVPNFixture(t)
	return vpnCut(w, nil, r, ActionVPNHubSetup, setupArgs...)
}

func vpnSetupZoneCutHost(t *testing.T) cutHost {
	w, world, r := newVPNFirewalldFixture(t)
	world.drops = true
	return vpnCut(w, world, r, ActionVPNHubSetup, setupArgs...)
}

func vpnInviteCutHost(t *testing.T) cutHost {
	w, r, _ := hubWithInvitation(t)
	return vpnCut(w, nil, r, ActionVPNMemberInvite, "web-2")
}

func vpnMemberAddCutHost(t *testing.T) cutHost {
	hub, r, inv := hubWithInvitation(t)
	_, _, ans, _ := joined(t, inv)
	hub.at()
	return vpnCut(hub, nil, r, ActionVPNMemberAdd, ans.String())
}

func vpnMemberRemoveCutHost(t *testing.T) cutHost {
	h := vpnMemberAddCutHost(t)
	h.apply(t)
	h.action, h.args = ActionVPNMemberRemove, []string{"web-1"}
	return h
}

func vpnJoinCutHost(t *testing.T) cutHost {
	_, _, inv := hubWithInvitation(t)
	m, r := newVPNFixture(t)
	return vpnCut(m, nil, r, ActionVPNJoin, inv.String())
}

func vpnDeviceCut(reach ...string) func(t *testing.T) cutHost {
	return func(t *testing.T) cutHost {
		w, r, _, _ := hubForDevices(t)
		return vpnCut(w, nil, r, ActionVPNDeviceAdd, append([]string{"phone"}, reach...)...)
	}
}

func vpnDeviceZoneCutHost(t *testing.T) cutHost {
	h := vpnSetupZoneCutHost(t)
	h.apply(t)
	h.action, h.args = ActionVPNDeviceAdd, []string{"phone", DeviceReachInternet, "192.0.2.53"}
	return h
}

func vpnDeviceRemoveCutHost(t *testing.T) cutHost {
	h := vpnDeviceCut(DeviceReachInternet, "192.0.2.53")(t)
	h.apply(t)
	h.action, h.args = ActionVPNMemberRemove, []string{"phone"}
	return h
}

func vpnTakeOverCut(conf func(string) string, args ...string) func(t *testing.T) cutHost {
	return func(t *testing.T) cutHost {
		w, r := newTakeOverFixture(t, conf)
		h := vpnCut(w.vpnWorld, nil, r, ActionVPNTakeOver, args...)
		h.state = func(t *testing.T) string {
			out := w.vpnWorld.state(t)
			for _, iface := range []string{"wg0", vpnhub.Interface} {
				out += fmt.Sprintln(iface, *w.unit(vpnhub.UnitOf(iface)))
			}
			return out
		}
		return h
	}
}

// vpnImportCut makes the package once and seals it with one iteration, because its key is derived at every point.
func vpnImportCut() func(t *testing.T) cutHost {
	var args []string
	var secret []byte
	return func(t *testing.T) cutHost {
		if args == nil {
			_, pkg := oldHub(t)
			args = importArgs(t, pkg)
			secret, _ = MoveSecret(quickPackage(t, pkg), []byte(movePassword))
		}
		w, r := newVPNFixture(t)
		h := vpnCut(w, nil, r, ActionVPNHubImport, args...)
		h.secret = slices.Clone(secret)
		return h
	}
}

// quickPackage is the moving package pkg sealed again with one iteration; vpnhub/move.go has the format.
func quickPackage(t *testing.T, pkg []byte) []byte {
	t.Helper()
	m, err := vpnhub.OpenMove(pkg, []byte(movePassword))
	if err != nil {
		t.Fatal(err)
	}
	plain, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	header, nonce := make([]byte, 21), make([]byte, 12)
	header[0], header[4] = 1, 1
	key, err := pbkdf2.Key(sha256.New, movePassword, header[5:], 1, 32)
	if err != nil {
		t.Fatal(err)
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		t.Fatal(err)
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		t.Fatal(err)
	}
	raw := aead.Seal(slices.Concat(header, nonce), nonce, plain, header)
	return []byte(vpnhub.MovePrefix + base64.StdEncoding.EncodeToString(raw) + "\n")
}

func sshOpenCutHost(t *testing.T) cutHost {
	h := closeCutHost(t)
	return sshOpened(t, h)
}

func sshOpenZoneCutHost(t *testing.T) cutHost {
	return sshOpened(t, closeZoneCutHost(t))
}

// sshOpened closes SSH to the outside on the host and lets it open SSH again.
func sshOpened(t *testing.T, h cutHost) cutHost {
	res, err := h.run(t)
	if err != nil || res.Entry.Result != ResultApplied {
		t.Fatalf("%+v %v", res.Entry, err)
	}
	if _, err := h.r.Confirm(res.Entry.ID, loginAt(h.r.Now())); err != nil {
		t.Fatal(err)
	}
	h.action, h.noDefault = ActionSSHOpenExternal, true
	return h
}

func portFinishCut(socket bool) func(t *testing.T) cutHost {
	return func(t *testing.T) cutHost {
		f := newPortFixture(t, socket)
		res := f.apply(t, ActionSSHPort, "23456")
		f.loginPort = 23456
		if _, err := f.runner.Confirm(res.Entry.ID, loginAt(f.clock.Add(time.Minute))); err != nil {
			t.Fatal(err)
		}
		return voluntary(f.runner, f.root, ActionSSHPortFinish, "", "23456")
	}
}

func vpnCutHosts() map[string]func(t *testing.T) cutHost {
	return map[string]func(t *testing.T) cutHost{
		"vpn.hub-setup, ufw":                            vpnSetupCutHost,
		"vpn.hub-setup, firewalld":                      vpnSetupZoneCutHost,
		"vpn.member-invite":                             vpnInviteCutHost,
		"vpn.member-add":                                vpnMemberAddCutHost,
		"vpn.member-remove":                             vpnMemberRemoveCutHost,
		"vpn.member-remove, last device with internet":  vpnDeviceRemoveCutHost,
		"vpn.join":                                      vpnJoinCutHost,
		"vpn.device-add":                                vpnDeviceCut(DeviceReachVPN),
		"vpn.device-add, first with internet":           vpnDeviceCut(DeviceReachInternet, "192.0.2.53"),
		"vpn.device-add, first with internet firewalld": vpnDeviceZoneCutHost,
		"vpn.take-over, hub":                            vpnTakeOverCut(takeHubConf(takeKey()), takeHubArgs...),
		"vpn.take-over, member":                         vpnTakeOverCut(takeMemberConf, "wg0"),
		"vpn.hub-import":                                vpnImportCut(),
		"ssh.open-external, ufw":                        sshOpenCutHost,
		"ssh.open-external, firewalld":                  sshOpenZoneCutHost,
		"ssh.port-finish":                               portFinishCut(false),
		"ssh.port-finish, socket":                       portFinishCut(true),
	}
}
