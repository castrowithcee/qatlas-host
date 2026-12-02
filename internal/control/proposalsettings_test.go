package control

import "testing"

func TestProposalSettingsSections(t *testing.T) {
	cur := &StackSettings{Version: 1, Update: &StackUpdateSettings{Mode: "manual"}, Backup: &StackBackupSettings{Paths: []string{"data"}}}
	c := ProposalStackSettings{Stack: "web", Settings: StackSettings{Version: 1, Check: &StackCheckSettings{}}}
	base, err := c.SectionBase(cur)
	if err != nil || len(base) != 1 || base["check"] == "" {
		t.Fatalf("base %v, %v", base, err)
	}
	c.Base = base
	if s, err := c.Stale(cur); s != "" || err != nil {
		t.Fatalf("stale %q, %v", s, err)
	}
	merged, err := c.Merge(cur)
	if err != nil || merged.Update == nil || merged.Backup == nil || merged.Check == nil {
		t.Fatalf("merged %+v, %v", merged, err)
	}
	changed := *cur
	changed.Check = &StackCheckSettings{HTTP: &StackHTTPSettings{URL: "http://web.example.test/"}}
	if s, _ := c.Stale(&changed); s != "check" {
		t.Fatalf("stale %q, want check", s)
	}
	// A section that appeared or vanished counts as changed; one that is absent both times does not.
	if s, _ := c.Stale(nil); s != "" {
		t.Fatalf("stale %q for absent both times", s)
	}
	// The older form has no stand to compare and replaces everything.
	old := ProposalStackSettings{Stack: "web", Settings: StackSettings{Version: 1}}
	if s, _ := old.Stale(&changed); s != "" {
		t.Fatalf("stale %q for the older form", s)
	}
	if m, _ := old.Merge(cur); m.Update != nil {
		t.Fatalf("older form kept %+v", m)
	}
}
