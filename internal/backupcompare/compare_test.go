package backupcompare

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/hostdescription"
)

const gb = uint64(1 << 30)

func ptr[T any](v T) *T { return &v }

// server is an invented host: memory and disk in GiB, peak memory in GiB of the history.
func server(mem uint64, free uint64, peak float64) hostdescription.Description {
	d := hostdescription.Description{
		Format: hostdescription.Format,
		System: hostdescription.System{Architecture: "amd64", OriginID: "aa", Distribution: &hostdescription.Distribution{ID: "debian", Version: "12"}},
		Hardware: hostdescription.Hardware{
			CPU:         &hostdescription.CPU{Cores: 8, Features: []string{"avx", "avx2", "aes"}},
			MemoryBytes: ptr(mem * gb),
			Filesystems: []hostdescription.Filesystem{{Mount: "/", Type: "ext4", TotalBytes: 2 * free * gb, FreeBytes: free * gb}},
		},
		Software: hostdescription.Software{PackageManager: "apt", Engines: []hostdescription.Engine{{ID: "system", Version: "27.1.0", DataRoot: "/var/lib/docker"}}},
		Network:  hostdescription.Network{Firewall: &hostdescription.Firewall{Tool: "ufw"}},
	}
	if peak > 0 {
		now := time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC)
		d.Needs.Host = &hostdescription.Load{Since: now.AddDate(0, 0, -90), Until: now,
			MemoryBytes: &hostdescription.Values{Typical: peak / 2 * float64(gb), Peak: peak * float64(gb)},
			CPUCores:    &hostdescription.Values{Typical: 1, Peak: 3}}
	}
	return d
}

func rules(r Report) []string {
	var out []string
	for _, f := range r.Findings {
		out = append(out, f.Rule)
	}
	return out
}

func TestSmallServerThatSuffices(t *testing.T) {
	old := server(64, 500, 9.2)
	old.Needs.Paths = []hostdescription.Size{{Name: "/srv", Bytes: int64(40 * gb), Files: 10}}
	here := server(16, 100, 0)
	here.System.OriginID = "bb"
	r := Compare(Input{Old: &old, Here: here})
	if r.Conflicts() != 0 {
		t.Fatalf("a smaller server that suffices shows a conflict: %+v", r.Findings)
	}
	if !slices.ContainsFunc(r.Fits, func(s string) bool { return strings.Contains(s, "memory: peak 9.2 GiB") }) {
		t.Errorf("memory is not summarized as fitting: %v", r.Fits)
	}
}

func TestNeedAboveWhatThereIsConflicts(t *testing.T) {
	old := server(32, 500, 15)
	old.Needs.Paths = []hostdescription.Size{{Name: "/srv", Bytes: int64(150 * gb), Files: 10}}
	old.Needs.Host.CPUCores.Peak = 12
	here := server(16, 100, 0)
	r := Compare(Input{Old: &old, Here: here})
	for _, want := range []string{"memory", "disk", "cpu"} {
		if !slices.Contains(rules(r), want) {
			t.Errorf("no finding %s in %v", want, rules(r))
		}
	}
	for _, f := range r.Findings {
		if f.Level == LevelConflict && (f.Text == "" || f.Advice == "") {
			t.Errorf("a conflict without text or advice: %+v", f)
		}
	}
}

func TestOtherFactsGiveConflicts(t *testing.T) {
	old := server(16, 100, 0)
	old.System.Architecture = "arm64"
	old.System.Distribution = &hostdescription.Distribution{ID: "rocky", Version: "9.4"}
	old.Hardware.CPU.Features = []string{"avx512f", "avx"}
	old.Hardware.GPUs = []hostdescription.GPU{{Name: "Invented GPU"}}
	old.Software.Engines = append(old.Software.Engines, hostdescription.Engine{ID: "rootless:ann"})
	old.Access.Accounts = []hostdescription.Account{{Name: "ann", UID: 1001}}
	old.Network.Ports = []hostdescription.Port{{Protocol: "tcp", Port: 8080, Origin: "container"}}
	here := server(16, 100, 0)
	here.System.OriginID = "bb"
	here.Access.Accounts = []hostdescription.Account{{Name: "bob", UID: 1001}}
	here.Network.Ports = []hostdescription.Port{{Protocol: "tcp", Port: 8080, Origin: "host"}}
	r := Compare(Input{Old: &old, Here: here})
	for _, want := range []string{"architecture", "distribution", "cpu-features", "gpu", "account-number", "ports", "docker-rootless"} {
		if !slices.Contains(rules(r), want) {
			t.Errorf("no finding %s in %v", want, rules(r))
		}
	}
}

func TestWithoutDescription(t *testing.T) {
	here := server(16, 100, 0)
	r := Compare(Input{Readable: Readable{OriginID: "zz", RootlessEngines: []string{"ann"}}, Here: here})
	if r.Described || r.Missing == "" || r.Origin != OriginOther || len(r.Plan) == 0 {
		t.Fatalf("%+v", r)
	}
	if !slices.Contains(rules(r), "origin-other") || !slices.Contains(rules(r), "docker-rootless") {
		t.Errorf("%v", rules(r))
	}
}

func TestPlanNamesEveryPartWithReason(t *testing.T) {
	old := server(16, 100, 0)
	old.System.Distribution = &hostdescription.Distribution{ID: "rocky", Version: "9.4"}
	old.Software.PackageManager = "dnf"
	old.Network.Firewall = &hostdescription.Firewall{Tool: "firewalld"}
	old.Needs.Stacks = []hostdescription.StackLoad{{Engine: "system", Stack: "blog"}}
	here := server(16, 100, 0)
	here.System.OriginID = "bb"
	r := Compare(Input{Old: &old, Here: here})
	by := map[string]Part{}
	for _, p := range r.Plan {
		if p.Reason == "" || p.Action == "" || p.Name == "" {
			t.Errorf("incomplete part %+v", p)
		}
		by[p.ID] = p
	}
	for id, want := range map[string]Action{"packages": ActionSkip, "firewall": ActionMerge, "etc-network": ActionSkip, "security-db": ActionRecreate, "stack:system/blog": ActionTake, "accounts": ActionMerge} {
		if by[id].Action != want {
			t.Errorf("%s: %+v", id, by[id])
		}
	}
	if p := by["packages"]; p.Selected || p.Selectable {
		t.Errorf("packages of another distribution can be chosen: %+v", p)
	}
	if p := by["etc-network"]; p.Selectable {
		t.Errorf("a part of /etc of another server can be chosen: %+v", p)
	}
}

func TestPlanForTheSameServerTakesEtcParts(t *testing.T) {
	old := server(16, 100, 0)
	here := server(16, 100, 0)
	r := Compare(Input{Old: &old, Here: here})
	if r.Origin != OriginSame {
		t.Fatal(r.Origin)
	}
	for _, p := range r.Plan {
		if p.ID == "etc-network" && (p.Action != ActionTake || !p.Selected) {
			t.Errorf("%+v", p)
		}
	}
}

func TestOtherMajorVersionCanBeChosen(t *testing.T) {
	old := server(16, 100, 0)
	old.System.Distribution.Version = "11"
	here := server(16, 100, 0)
	here.System.OriginID = "bb"
	r := Compare(Input{Old: &old, Here: here})
	for _, p := range r.Plan {
		if p.ID == "packages" && (p.Selected || !p.Selectable) {
			t.Errorf("%+v", p)
		}
	}
}

func TestForeignTextIsMasked(t *testing.T) {
	old := server(16, 100, 0)
	evil := "ann\x1b[31m\u202eevil" + strings.Repeat("x", 500)
	old.Access.Accounts = []hostdescription.Account{{Name: evil, UID: 1001}}
	old.Software.Recipes = []hostdescription.Recipe{{Name: "tool\x07\n"}}
	old.Needs.Stacks = []hostdescription.StackLoad{{Engine: "system", Stack: "s\x1b[2J"}}
	old.Unavailable = []hostdescription.Unavailable{{Name: "a\x00b", Reason: "failed"}}
	here := server(16, 100, 0)
	here.Access.Accounts = []hostdescription.Account{{Name: "bob", UID: 1001}}
	r := Compare(Input{Old: &old, Here: here})
	data, _ := json.Marshal(r)
	text := string(data)
	for _, bad := range []string{`\u001b`, `\u202e`, `\u0007`, `\u0000`, "\x1b"} {
		if strings.Contains(text, bad) {
			t.Errorf("the report holds %q: %s", bad, text)
		}
	}
	if strings.Contains(text, strings.Repeat("x", 200)) {
		t.Error("a long foreign text is not cut")
	}
}

func TestParse(t *testing.T) {
	good := server(16, 100, 1)
	data, _ := json.Marshal(good)
	if _, err := Parse(data); err != nil {
		t.Fatal(err)
	}
	cases := map[string][]byte{
		"empty":      nil,
		"not json":   []byte("not json"),
		"truncated":  data[:len(data)/2],
		"trailing":   append(slices.Clone(data), []byte(`{"format":1}`)...),
		"unknown":    []byte(`{"format":1,"surprise":1}`),
		"no format":  []byte(`{}`),
		"wrong type": []byte(`{"format":1,"system":{"hostname":5}}`),
		"negative":   []byte(`{"format":1,"needs":{"paths":[{"name":"/a","bytes":-1,"files":0}]}}`),
		"port":       []byte(`{"format":1,"access":{"ssh_ports":[70000]}}`),
		"long text":  []byte(`{"format":1,"system":{"hostname":"` + strings.Repeat("a", maxString+1) + `"}}`),
		"bad utf8":   []byte("{\"format\":1,\"system\":{\"hostname\":\"\xff\xfe\"}}"),
		"huge":       []byte(`{"format":1,"x":"` + strings.Repeat("a", MaxBytes) + `"}`),
		"too many":   []byte(`{"format":1,"software":{"chosen_packages":[` + strings.Repeat(`"a",`, maxItems) + `"a"]}}`),
	}
	for name, in := range cases {
		if _, err := Parse(in); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
	if _, err := Parse([]byte(`{"format":2}`)); err != ErrNewer {
		t.Errorf("newer format: %v", err)
	}
	if _, err := Parse(cases["huge"]); err != ErrTooLarge {
		t.Errorf("huge: %v", err)
	}
}

func TestParseErrorsNeverQuoteContent(t *testing.T) {
	_, err := Parse([]byte(`{"format":1,"system":{"hostname":"secret-value-123","architecture":5}}`))
	if err == nil || strings.Contains(err.Error(), "secret-value") {
		t.Fatal(err)
	}
}

func TestHostPortsOnBothServersAreNoConflict(t *testing.T) {
	ssh := []hostdescription.Port{{Protocol: "tcp", Port: 22, Origin: "host"}}
	old, here := server(16, 100, 1), server(16, 100, 0)
	old.System.OriginID, old.Network.Ports, here.Network.Ports = "cc", ssh, ssh
	if r := Compare(Input{Old: &old, Here: here}); slices.Contains(rules(r), "ports") {
		t.Errorf("sshd on both servers: %v", rules(r))
	}
	old.Network.Ports = []hostdescription.Port{{Protocol: "tcp", Port: 8080, Origin: "container"}}
	here.Network.Ports = []hostdescription.Port{{Protocol: "tcp", Port: 8080, Origin: "host"}}
	if r := Compare(Input{Old: &old, Here: here}); !slices.Contains(rules(r), "ports") {
		t.Errorf("a container port that is used here: %v", rules(r))
	}
	old.System.OriginID = here.System.OriginID
	if r := Compare(Input{Old: &old, Here: here}); slices.Contains(rules(r), "ports") {
		t.Errorf("the same server: %v", rules(r))
	}
}

func TestPlanOfAFirewallThatQhostDoesNotChange(t *testing.T) {
	old := server(16, 100, 0)
	old.Network.Firewall = &hostdescription.Firewall{Tool: "ufw"}
	for tool, want := range map[string]Action{"ufw": ActionMerge, "firewalld": ActionMerge, "none": ActionMerge, "nftables": ActionSkip} {
		here := server(16, 100, 0)
		here.Network.Firewall = &hostdescription.Firewall{Tool: tool}
		for _, p := range Compare(Input{Old: &old, Here: here}).Plan {
			if p.ID == "firewall" && (p.Action != want || p.Selected != (want == ActionMerge)) {
				t.Errorf("%s: %+v", tool, p)
			}
		}
	}
}
