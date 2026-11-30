package version

import (
	"regexp"
	"slices"
	"testing"
)

func TestSuggestFilter(t *testing.T) {
	for _, tc := range []struct{ current, filter string }{
		{"1.23.17", `^[0-9]+\.[0-9]+\.[0-9]+$`},
		{"33.0.2-apache", `^[0-9]+\.[0-9]+\.[0-9]+-apache$`},
		{"version-v26.09.1", `^version-v[0-9]+\.[0-9]+\.[0-9]+$`},
		{"1.2.3-ls45", `^[0-9]+\.[0-9]+\.[0-9]+-ls[0-9]+$`},
		{"v1.2.3-alpine-r4", `^v[0-9]+\.[0-9]+\.[0-9]+-alpine-r[0-9]+$`},
		{"app.x_y-1.2.3-a.b", `^app\.x_y-[0-9]+\.[0-9]+\.[0-9]+-a\.b$`},
	} {
		s, ok := SuggestFilter(tc.current)
		if !ok || s.Filter != tc.filter || s.Sentence == "" {
			t.Fatalf("SuggestFilter(%q) = %+v, %v; want %s", tc.current, s, ok, tc.filter)
		}
		re, err := regexp.Compile(s.Filter)
		if err != nil || !re.MatchString(tc.current) {
			t.Fatalf("filter %s does not match %q (%v)", s.Filter, tc.current, err)
		}
	}
	for _, bad := range []string{"latest", "1.2", "1.2.3-rc1", ""} {
		if _, ok := SuggestFilter(bad); ok {
			t.Fatalf("SuggestFilter(%q) ok", bad)
		}
	}
}

func TestSuggestedFilterKeepsOtherLinesOut(t *testing.T) {
	s, _ := SuggestFilter("1.2.3-ls45")
	re := regexp.MustCompile(s.Filter)
	for tag, want := range map[string]bool{"1.2.4-ls46": true, "1.3.0-ls1": true, "1.2.4": false, "1.2.4-r3": false, "1.2.4-ls46-x": false, "x1.2.4-ls1": false} {
		if re.MatchString(tag) != want {
			t.Errorf("%q matches = %v, want %v", tag, !want, want)
		}
	}
}

func TestMatchingNewestFirst(t *testing.T) {
	tags := []string{"1.2.3", "1.10.0", "1.2.4", "1.3.0-rc1", "latest", "1.9.0-alpine", "v1.11.0", "2.0.0"}
	got := Matching("1.2.3", tags, nil)
	if want := []string{"2.0.0", "1.10.0", "1.2.4", "1.2.3"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	got = Matching("1.2.3", tags, regexp.MustCompile(`^1\.`))
	if want := []string{"1.10.0", "1.2.4", "1.2.3"}; !slices.Equal(got, want) {
		t.Fatalf("filtered got %v, want %v", got, want)
	}
	if Matching("latest", tags, nil) != nil {
		t.Fatal("matching for a current that is not a version")
	}
}
