package helptopics

import (
	"regexp"
	"testing"

	"github.com/castrowithcee/qatlas-kit/helptopics"
)

func TestTopicsAreValid(t *testing.T) {
	name := regexp.MustCompile(`^[a-z][a-z0-9-]*$`)
	seen := map[string]bool{}
	for _, topic := range All() {
		if !name.MatchString(topic.Name) || seen[topic.Name] {
			t.Errorf("invalid or repeated topic name %q", topic.Name)
		}
		seen[topic.Name] = true
		if topic.Short == "" || topic.Text == "" {
			t.Errorf("topic %q needs a short help and a text", topic.Name)
		}
	}
}

func TestEqualKeysAreOrderedByName(t *testing.T) {
	entries := []entry{
		{20, helptopics.Topic{Name: "zeta"}},
		{10, helptopics.Topic{Name: "late"}},
		{20, helptopics.Topic{Name: "alpha"}},
		{20, helptopics.Topic{Name: "mid"}},
	}
	sortEntries(entries)
	var got []string
	for _, e := range entries {
		got = append(got, e.topic.Name)
	}
	want := []string{"late", "alpha", "mid", "zeta"}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("order = %v, want %v", got, want)
		}
	}
}
