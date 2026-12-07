package removal

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func TestChannelLoss(t *testing.T) {
	ch := func(name string, events ...string) control.NotifyChannelInfo {
		return control.NotifyChannelInfo{Name: name, Events: events}
	}
	list := []control.NotifyChannelInfo{ch("ops", "failed", "succeeded"), ch("mail", "failed")}
	events, none := ChannelLoss(list, "ops")
	if !slices.Equal(events, []string{"succeeded"}) || none {
		t.Fatalf("ops = %v, %v", events, none)
	}
	events, none = ChannelLoss([]control.NotifyChannelInfo{ch("ops", "failed")}, "ops")
	if !slices.Equal(events, []string{"failed"}) || !none {
		t.Fatalf("only channel = %v, %v", events, none)
	}
	if events, _ := ChannelLoss(list, "mail"); len(events) != 0 {
		t.Fatalf("covered events = %v", events)
	}
}

func TestRegistryStacks(t *testing.T) {
	img := func(ref string) []control.FingerprintInfo { return []control.FingerprintInfo{{Image: ref}} }
	stacks := []control.StackStatus{
		{Name: "web", Images: img("registry.example.test:5000/team/web:1.2")},
		{Name: "app", Images: img("registry.example.test:5000/team/app@sha256:abc")},
		{Name: "db", Images: img("postgres:16")},
		{Name: "blog", Images: img("ghcr.io/example/blog:3")},
	}
	if got := RegistryStacks("registry.registry.example.test-5000", stacks); !slices.Equal(got, []string{"app", "web"}) {
		t.Fatalf("private registry = %v", got)
	}
	if got := RegistryStacks("registry.docker.io", stacks); !slices.Equal(got, []string{"db"}) {
		t.Fatalf("hub = %v", got)
	}
	if !IsRegistryCredential("registry.docker.io") || IsRegistryCredential(GitHubCredential) {
		t.Fatal("IsRegistryCredential")
	}
}

func TestChannelOfCredential(t *testing.T) {
	for name, want := range map[string]string{"notify.ops": "ops", "notify.ops.key": "ops", "github.com": "", "notify.": "", "registry.docker.io": ""} {
		if got, ok := ChannelOfCredential(name); got != want || ok != (want != "") {
			t.Errorf("%s = %q, %v", name, got, ok)
		}
	}
}
