package devicetext

import (
	"bufio"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/keyescrow"
	"github.com/castrowithcee/qatlas-host/internal/pairings"
)

func newKey(t *testing.T) ssh.PublicKey {
	t.Helper()
	pub, _, err := ed25519.GenerateKey(nil)
	if err != nil {
		t.Fatal(err)
	}
	k, err := ssh.NewPublicKey(pub)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func newRequest(t *testing.T) Request {
	t.Helper()
	escrow, err := keyescrow.NewKey()
	if err != nil {
		t.Fatal(err)
	}
	return Request{Format: Format, Name: "laptop", Key: base64.StdEncoding.EncodeToString(newKey(t).Marshal()), Escrow: escrow.Recipient()}
}

func newList(t *testing.T, hosts int) List {
	t.Helper()
	l := List{Format: Format, Device: ssh.FingerprintSHA256(newKey(t))}
	for i := range hosts {
		l.Hosts = append(l.Hosts, Host{Address: fmt.Sprintf("host-%d.example.org", i), Port: 22, HostKeyType: ssh.KeyAlgoED25519,
			HostKeyFingerprint: ssh.FingerprintSHA256(newKey(t)), Group: "Family", ID: "laptop", Role: "read", State: control.ProposalOpen})
	}
	return l
}

// textOf is the text of any content, also one the package would not write.
func textOf(prefix string, content any) string {
	raw, _ := json.Marshal(content)
	return prefix + base64.RawURLEncoding.EncodeToString(raw) + End
}

func TestBothTextsPassALineBrokenPasteUnchanged(t *testing.T) {
	r := newRequest(t)
	text, err := EncodeRequest(r)
	if err != nil {
		t.Fatal(err)
	}
	if got, err := DecodeRequest("  \n" + strings.ReplaceAll(Wrap(text), "\n", "\r\n  ") + "\n"); err != nil || got != r || !strings.HasPrefix(got.Fingerprint(), "SHA256:") {
		t.Fatalf("request = %+v, %v", got, err)
	}
	l := newList(t, 3)
	l.Hosts[1].Address, l.Hosts[1].Port, l.Hosts[1].Relay = "", 0, &pairings.Relay{Service: "ssh", Person: "Ada", Machine: "tower"}
	if text, err = EncodeList(l); err != nil {
		t.Fatal(err)
	}
	wrapped := Wrap(text)
	for _, line := range strings.Split(wrapped, "\n") {
		if len(line) > lineLength {
			t.Fatalf("a line of %d characters", len(line))
		}
	}
	read, err := Read(bufio.NewReader(strings.NewReader("\n" + wrapped + "\nwhat is typed next")))
	if err != nil || read != text {
		t.Fatalf("read %q, %v", read, err)
	}
	got, err := DecodeList(read)
	if err != nil || len(got.Hosts) != 3 || got.Device != l.Device || *got.Hosts[1].Relay != *l.Hosts[1].Relay || got.Hosts[2].Group != "Family" {
		t.Fatalf("list = %+v, %v", got, err)
	}
}

func TestATextThatIsNotOneOfTheTwoIsRefusedInPlainWords(t *testing.T) {
	request, _ := EncodeRequest(newRequest(t))
	list, _ := EncodeList(newList(t, 1))
	newer, more := newRequest(t), newRequest(t)
	newer.Format = 2
	for name, c := range map[string]struct{ text, want string }{
		"nothing":                {"", "no text of qhost"},
		"something else":         {"ssh-ed25519 AAAA", "no text of qhost"},
		"the other text":         {list, "a list of hosts"},
		"a pairing token":        {"qhost-pair-AAAA", "pairing token"},
		"cut off":                {request[:len(request)-9], "not complete"},
		"damaged":                {strings.Replace(request, "-device-", "-device-!", 1), "damaged"},
		"no format":              {textOf(RequestPrefix, map[string]any{"name": "laptop"}), "damaged"},
		"another format":         {textOf(RequestPrefix, newer), "format number 2"},
		"an unknown field":       {textOf(RequestPrefix, map[string]any{"v": 1, "name": more.Name, "key": more.Key, "escrow": more.Escrow, "note": "x"}), "field this version"},
		"data behind it":         {RequestPrefix + base64.RawURLEncoding.EncodeToString([]byte(`{"v":1}{}`)) + End, "damaged"},
		"too large":              {RequestPrefix + strings.Repeat("A", MaxSize) + End, "too large"},
		"too large before a cut": {strings.Repeat(" ", maxRaw+1) + request, "too large"},
	} {
		if _, err := DecodeRequest(c.text); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
	if _, err := DecodeList(request); err == nil || !strings.Contains(err.Error(), "the text of a new device") {
		t.Errorf("a request as a list: %v", err)
	}
}

func TestEveryFieldOfARequestIsChecked(t *testing.T) {
	for name, change := range map[string]func(*Request){
		"a name that moves the cursor": func(r *Request) { r.Name = "lap\x1b[31m" },
		"no name":                      func(r *Request) { r.Name = "" },
		"no key":                       func(r *Request) { r.Key = "" },
		"a key of another kind":        func(r *Request) { r.Key = base64.StdEncoding.EncodeToString([]byte("x")) },
		"no key for the backup keys":   func(r *Request) { r.Escrow = "" },
		"options before a key":         func(r *Request) { r.Key = `command="x" ` + r.Key },
	} {
		r := newRequest(t)
		change(&r)
		if _, err := DecodeRequest(textOf(RequestPrefix, r)); err == nil || strings.Contains(err.Error(), "\x1b") {
			t.Errorf("%s: %v", name, err)
		}
		if _, err := EncodeRequest(r); err == nil {
			t.Errorf("%s was written", name)
		}
	}
}

func TestEveryFieldOfAListIsChecked(t *testing.T) {
	for name, change := range map[string]func(*List){
		"no device":                 func(l *List) { l.Device = "" },
		"no host":                   func(l *List) { l.Hosts = nil },
		"an address with an option": func(l *List) { l.Hosts[0].Address = "-oProxyCommand=x" },
		"no port":                   func(l *List) { l.Hosts[0].Port = 0 },
		"a port out of range":       func(l *List) { l.Hosts[0].Port = 70000 },
		"no way":                    func(l *List) { l.Hosts[0].Address, l.Hosts[0].Port = "", 0 },
		"an option as a machine":    func(l *List) { l.Hosts[0].Relay = &pairings.Relay{Service: "ssh", Person: "Ada", Machine: "--mode"} },
		"a short fingerprint":       func(l *List) { l.Hosts[0].HostKeyFingerprint = "SHA256:abc" },
		"a host key type":           func(l *List) { l.Hosts[0].HostKeyType = "ssh-dss" },
		"an id":                     func(l *List) { l.Hosts[0].ID = "Lap top" },
		"a role":                    func(l *List) { l.Hosts[0].Role = "admin" },
		"a state":                   func(l *List) { l.Hosts[0].State = control.DeviceAdmitted },
		"a group that reorders":     func(l *List) { l.Hosts[0].Group = "a\u202eb" },
		"a group with space":        func(l *List) { l.Hosts[0].Group = " Family" },
		"one host key twice":        func(l *List) { l.Hosts[1].HostKeyFingerprint = l.Hosts[0].HostKeyFingerprint },
	} {
		l := newList(t, 2)
		change(&l)
		if _, err := DecodeList(textOf(ListPrefix, l)); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
	many := newList(t, 1)
	for len(many.Hosts) <= MaxHosts {
		h := many.Hosts[0]
		h.HostKeyFingerprint = ssh.FingerprintSHA256(newKey(t))
		h.Address, h.Group = "a", ""
		many.Hosts = append(many.Hosts, h)
	}
	if err := many.check(); err == nil || !strings.Contains(err.Error(), "more than 200") {
		t.Errorf("%d hosts: %v", len(many.Hosts), err)
	}
}
