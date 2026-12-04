package tui

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-kit/i18n"
)

// stackOrAll names the stack of a registry query for the fake backend, "*" for the query of all stacks.
func stackOrAll(stack string) string {
	if stack == "" {
		return "*"
	}
	return stack
}

// refreshes are the registry queries the backend answered, as "<stack>@<engine>"; "*" stands for all stacks.
func refreshes(b *fakeBackend) []string {
	var out []string
	for _, e := range b.engineLog {
		if rest, ok := strings.CutPrefix(e, "refresh:"); ok {
			out = append(out, rest)
		}
	}
	return out
}

// The check keys act on the stack under the cursor, the ticked stacks or the open stack, each in its own engine, and
// the key for all stacks asks every engine once. As root they call the service.
func TestRegistryCheckTargetsAsRoot(t *testing.T) {
	for _, tt := range []struct {
		name  string
		steps func(t *testing.T, m *Model)
		want  []string
	}{
		{"cursor", func(t *testing.T, m *Model) { markStack(t, m, aliceEngine, "wiki"); send(m, "^", "y") },
			[]string{"wiki@" + aliceEngine}},
		{"ticked", func(t *testing.T, m *Model) {
			markStack(t, m, control.EngineSystem, "wiki")
			send(m, "space")
			markStack(t, m, aliceEngine, "wiki")
			send(m, "space", "^", "y")
		}, []string{"wiki@system", "wiki@" + aliceEngine}},
		{"all", func(t *testing.T, m *Model) { send(m, "$", "y") }, []string{"*@system", "*@" + aliceEngine}},
		{"detail", func(t *testing.T, m *Model) { markStack(t, m, aliceEngine, "wiki"); send(m, "enter", "^", "y") },
			[]string{"wiki@" + aliceEngine}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := twoEnginesBackend()
			m := newTestModel(t, i18n.English, b, wideWidth, 40)
			m.euid = func() int { return 0 }
			tt.steps(t, m)
			if got := refreshes(b); !slices.Equal(got, tt.want) {
				t.Fatalf("refreshes %v, want %v", got, tt.want)
			}
		})
	}
}

// Without root each target runs the public command through sudo, one per stack or engine, naming the engine.
func TestRegistryCheckTargetsThroughSudo(t *testing.T) {
	updates := []string{"stack", "updates", "--refresh", "--output", "json"}
	for _, tt := range []struct {
		name  string
		steps func(t *testing.T, m *Model)
		want  [][]string
	}{
		{"cursor", func(t *testing.T, m *Model) { markStack(t, m, aliceEngine, "wiki"); send(m, "^", "y") },
			[][]string{append(slices.Clone(updates), "--engine", aliceEngine, "--", "wiki")}},
		{"ticked", func(t *testing.T, m *Model) {
			markStack(t, m, control.EngineSystem, "wiki")
			send(m, "space")
			markStack(t, m, aliceEngine, "wiki")
			send(m, "space", "^", "y")
		}, [][]string{append(slices.Clone(updates), "--engine", control.EngineSystem, "--", "wiki"),
			append(slices.Clone(updates), "--engine", aliceEngine, "--", "wiki")}},
		{"all", func(t *testing.T, m *Model) { send(m, "$", "y") },
			[][]string{append(slices.Clone(updates), "--engine", control.EngineSystem),
				append(slices.Clone(updates), "--engine", aliceEngine)}},
		{"detail", func(t *testing.T, m *Model) { markStack(t, m, aliceEngine, "wiki"); send(m, "enter", "^", "y") },
			[][]string{append(slices.Clone(updates), "--engine", aliceEngine, "--", "wiki")}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			b := twoEnginesBackend()
			m, f := sudoStackModel(t, i18n.English, b, wideWidth, 40)
			tt.steps(t, m)
			if got := commandsOf(f); !slices.EqualFunc(got, tt.want, slices.Equal[[]string]) {
				t.Fatalf("commands %v, want %v", got, tt.want)
			}
			if len(refreshes(b)) != 0 {
				t.Fatalf("the service was called: %v", refreshes(b))
			}
		})
	}
}

// A grant for the check of one stack covers the cursor and the open stack, not ticked stacks or all of them.
func TestRegistryCheckWithGrant(t *testing.T) {
	grants := func() *fakeBackend {
		b := demoBackend()
		b.grants = map[string][]control.GrantInfo{"demo-stack": {grantFor("demo-stack", control.GrantActionUpdateCheck)}}
		return b
	}
	for name, keys := range map[string][]string{"cursor": {"^"}, "detail": {"enter", "^"}} {
		t.Run(name, func(t *testing.T) {
			b := grants()
			m, f := grantStackModel(t, b)
			send(m, keys...)
			if strings.Contains(m.render(), "sudo") {
				t.Fatalf("a covered check names sudo:\n%s", m.render())
			}
			send(m, "y")
			if got := refreshes(b); !slices.Equal(got, []string{"demo-stack@"}) || len(f.reqs) != 0 {
				t.Fatalf("refreshes %v, requests %v", got, f.reqs)
			}
		})
	}
	for name, keys := range map[string][]string{"ticked": {"space", "down", "space", "^"}, "all": {"$"}} {
		t.Run(name, func(t *testing.T) {
			m, _ := grantStackModel(t, grants())
			send(m, keys...)
			if !strings.Contains(flat(m.render()), "sudo qhost stack updates --refresh") {
				t.Fatalf("no sudo question:\n%s", m.render())
			}
		})
	}
}

// The stack bar and footer offer both checks, and the open stack offers its own.
func TestRegistryCheckIsInBarAndFooter(t *testing.T) {
	m := newTestModel(t, i18n.English, demoBackend(), wideWidth, 40)
	m.mouseOn = true
	screen := m.render()
	for _, want := range []string{"[ ^ check registries ]", "[ $ check all ]"} {
		if !strings.Contains(screen, want) {
			t.Fatalf("the bar lacks %q:\n%s", want, screen)
		}
	}
	send(m, "enter")
	if !strings.Contains(m.render(), "check registries") {
		t.Fatalf("the detail lacks the check:\n%s", m.render())
	}
}
