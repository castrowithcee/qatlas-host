package version

import (
	"errors"
	"regexp"
	"slices"
	"strings"
	"testing"
)

func TestSplit(t *testing.T) {
	tests := []struct {
		tag  string
		want Parts
		ok   bool
	}{
		{"1.2.3", Parts{"", Core{1, 2, 3, false}, "", "", 0}, true},
		{"v1.2.3", Parts{"v", Core{1, 2, 3, false}, "", "", 0}, true},
		{"V1.2.3", Parts{"V", Core{1, 2, 3, false}, "", "", 0}, true},
		{"version-v26.09.1", Parts{"version-v", Core{26, 9, 1, false}, "", "", 0}, true},
		{"apache-2.44.0", Parts{"apache-", Core{2, 44, 0, false}, "", "", 0}, true},
		{"php8.2-1.2.3", Parts{"php8.2-", Core{1, 2, 3, false}, "", "", 0}, true},
		{"1.2.3-ls45", Parts{"", Core{1, 2, 3, false}, "", "ls", 45}, true},
		{"v1.2.3-r0", Parts{"v", Core{1, 2, 3, false}, "", "r", 0}, true},
		{"version-1.2.3-ls045", Parts{"version-", Core{1, 2, 3, false}, "", "ls", 45}, true},
		{"33.0.2-apache", Parts{"", Core{33, 0, 2, false}, "apache", "", 0}, true},
		{"1.2.3-alpine3.19-ls7", Parts{"", Core{1, 2, 3, false}, "alpine3.19", "ls", 7}, true},
		{"1.2.3-ls45-alpine", Parts{"", Core{1, 2, 3, false}, "ls45-alpine", "", 0}, true},
		{"1.2.3-ls45.1", Parts{"", Core{1, 2, 3, false}, "ls45.1", "", 0}, true},
		{"1.2.3-lsx", Parts{"", Core{1, 2, 3, false}, "lsx", "", 0}, true},
		{"1.2.3-ls99999999999999999999", Parts{"", Core{1, 2, 3, false}, "ls99999999999999999999", "", 0}, true},
		{"1.2.3-rc1", Parts{"", Core{1, 2, 3, true}, "rc1", "", 0}, true},
		{"1.2.3-rc1-ls3", Parts{"", Core{1, 2, 3, true}, "rc1", "ls", 3}, true},
		{"1.2.3-1", Parts{"", Core{1, 2, 3, true}, "1", "", 0}, true},
		{"2.3.4-5.6.7", Parts{"", Core{2, 3, 4, true}, "5.6.7", "", 0}, true},
		{"1.2", Parts{}, false}, {"16", Parts{}, false}, {"latest", Parts{}, false}, {"", Parts{}, false},
		{"1.2.3.4", Parts{}, false}, {"v1.2", Parts{}, false}, {"22.04", Parts{}, false}, {"20240101", Parts{}, false},
		{"foo-1.2", Parts{}, false}, {".1.2.3", Parts{}, false}, {"-1.2.3", Parts{}, false},
		{"1.2.3-", Parts{}, false}, {"v1.2.3+meta", Parts{}, false}, {"é1.2.3", Parts{}, false},
		{"99999999999999999999.0.0", Parts{}, false}, {strings.Repeat("a", 200) + "1.2.3", Parts{}, false},
	}
	for _, tc := range tests {
		got, ok := Split(tc.tag)
		if ok != tc.ok || got != tc.want {
			t.Errorf("%q: got %+v %v, want %+v %v", tc.tag, got, ok, tc.want, tc.ok)
		}
	}
}

func TestSplitSurvivesHostileTags(t *testing.T) {
	for _, tag := range []string{
		strings.Repeat("1.", 5000), strings.Repeat("a1-", 3000) + "1.2.3", strings.Repeat("-", 1000),
		strings.Repeat("1.2.3-", 100), "1.2.3-" + strings.Repeat("ls1-", 100), "\x00\xff1.2.3", "1.2.3-\n",
	} {
		Split(tag)
	}
}

func TestSelectPrefixAndBuild(t *testing.T) {
	tests := []struct {
		name, current string
		tags          []string
		ceiling       string
		want, major   string
		status        Status
	}{
		{"calver with prefix", "version-v26.09.1", []string{"version-v26.09.2", "v26.10.0", "26.10.0", "version-v26.10.0"}, "", "version-v26.10.0", "", StatusUpdate},
		{"prefix must match", "apache-2.44.0", []string{"2.44.1", "nginx-2.44.1", "apache-2.44.1", "apache-v2.44.1"}, "", "apache-2.44.1", "", StatusUpdate},
		{"other prefix only stays", "apache-2.44.0", []string{"2.44.1", "nginx-2.44.1"}, "", "apache-2.44.0", "", StatusCurrent},
		{"higher build", "1.2.3-ls45", []string{"1.2.3-ls44", "1.2.3-ls45", "1.2.3-ls46"}, "", "1.2.3-ls46", "", StatusUpdate},
		{"build number is numeric", "1.2.3-ls9", []string{"1.2.3-ls10", "1.2.3-ls8"}, "", "1.2.3-ls10", "", StatusUpdate},
		{"higher version resets the build", "1.2.3-ls45", []string{"1.2.3-ls46", "1.2.4-ls1"}, "", "1.2.4-ls1", "", StatusUpdate},
		{"higher version beats a higher build", "1.2.3-ls45", []string{"1.2.3-ls99", "1.3.0-ls1"}, "", "1.3.0-ls1", "", StatusUpdate},
		{"build update counts as patch", "1.2.3-ls45", []string{"1.2.3-ls46", "1.2.4-ls1", "1.3.0-ls1"}, "patch", "1.2.4-ls1", "", StatusUpdate},
		{"build update is allowed at patch", "1.2.3-ls45", []string{"1.2.3-ls46", "1.3.0-ls1", "2.0.0-ls1"}, "patch", "1.2.3-ls46", "2.0.0-ls1", StatusUpdate},
		{"lower build stays", "1.2.3-ls45", []string{"1.2.3-ls44", "1.2.2-ls99"}, "", "1.2.3-ls45", "", StatusCurrent},
		{"r marker", "v1.2.3-r1", []string{"v1.2.3-r2", "v1.2.3-ls9", "v1.2.4"}, "", "v1.2.3-r2", "", StatusUpdate},
		{"variant and build", "1.2.3-alpine-ls1", []string{"1.2.3-alpine-ls2", "1.2.3-ls3", "1.2.3-fpm-ls3"}, "", "1.2.3-alpine-ls2", "", StatusUpdate},
		{"plain current ignores build tags", "1.2.3", []string{"1.2.3-ls1", "1.2.4-ls1"}, "", "1.2.3", "", StatusCurrent},
		{"variant apache", "33.0.2-apache", []string{"33.0.3-apache", "33.0.3", "33.0.3-fpm"}, "", "33.0.3-apache", "", StatusUpdate},
		{"pre-releases and floating tags", "1.2.3-ls45",
			[]string{"1.2.4-rc1-ls1", "1.2.4-beta", "latest", "ls46", "stable-ls46", "1.2-ls46", "version-1.2.4-ls1"}, "", "1.2.3-ls45", "", StatusCurrent},
		{"huge build is a variant", "1.2.3-ls1", []string{"1.2.3-ls99999999999999999999"}, "", "1.2.3-ls1", "", StatusCurrent},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Select(Input{Current: tc.current, Candidates: tc.tags, Ceiling: tc.ceiling})
			if err != nil {
				t.Fatal(err)
			}
			if got.Selected != tc.want || got.MajorAvailable != tc.major || got.Status != tc.status {
				t.Errorf("got %+v, want selected %q major %q status %s", got, tc.want, tc.major, tc.status)
			}
		})
	}
	for _, cur := range []string{"1.0.0-rc1", "1.0.0-rc1-ls2", "version-1.0.0-beta"} {
		if got, _ := Select(Input{Current: cur}); got.Status != StatusNotComparable || got.Reason != ReasonPrerelease {
			t.Errorf("%q: %+v", cur, got)
		}
	}
}

func TestPathPrefixAndBuild(t *testing.T) {
	tags := []string{"1.2.3-ls45", "1.2.3-ls46", "1.2.4-ls1", "1.9.0-ls2", "2.0.0-ls1", "2.5.0-ls4", "3.0.0-ls1", "3.0.0", "v3.0.0-ls2", "3.1.0-rc1-ls1"}
	for _, tc := range []struct {
		current, target string
		stepwise        bool
		filter          string
		want            []string
		err             error
	}{
		{"1.2.3-ls45", "1.2.3-ls46", true, "", []string{"1.2.3-ls46"}, nil},
		{"1.2.3-ls45", "3.0.0-ls1", true, "", []string{"1.9.0-ls2", "2.5.0-ls4", "3.0.0-ls1"}, nil},
		{"1.2.3-ls45", "3.0.0-ls1", false, "", []string{"3.0.0-ls1"}, nil},
		{"1.2.3-ls45", "3.0.0-ls1", true, `^[12]\.`, nil, ErrFiltered},
		{"1.2.3-ls46", "1.2.3-ls45", true, "", nil, ErrNotHigher},
		{"1.2.3-ls45", "1.2.3-ls45", true, "", nil, ErrNotHigher},
		{"1.2.3-ls45", "3.0.0", true, "", nil, ErrOtherVariant},
		{"1.2.3-ls45", "v3.0.0-ls2", true, "", nil, ErrOtherVariant},
		{"1.2.3-ls45", "3.1.0-rc1-ls1", true, "", nil, ErrOtherVariant},
		{"version-1.0.0", "version-1.0.1", true, "", nil, ErrNotOffered},
	} {
		in := Input{Current: tc.current, Candidates: tags}
		if tc.filter != "" {
			in.Filter = regexp.MustCompile(tc.filter)
		}
		got, err := Path(in, tc.target, tc.stepwise)
		if !errors.Is(err, tc.err) || !slices.Equal(got, tc.want) {
			t.Errorf("%s -> %s = %v, %v; want %v, %v", tc.current, tc.target, got, err, tc.want, tc.err)
		}
	}
}

// oldSelect is the selection of the previous rules: only the prefix "v" and no build, and the whole suffix is
// the variant. It anchors that nothing found before is lost.
func oldSelect(cur string, tags []string, ceiling string) (string, bool) {
	re := regexp.MustCompile(`^(v?)([0-9]+)\.([0-9]+)\.([0-9]+)(?:-([0-9A-Za-z][0-9A-Za-z.-]*))?$`)
	c := re.FindStringSubmatch(cur)
	if c == nil {
		return "", false
	}
	cp, _ := parseTag(cur)
	best := ""
	var bp parsedTag
	for _, tag := range tags {
		m := re.FindStringSubmatch(tag)
		p, kind := parseTag(tag)
		if m == nil || kind != kindOK || m[1] != c[1] || m[5] != c[5] || !cp.less(p) || !allowed(cp, p, ceiling) {
			continue
		}
		if best == "" || bp.less(p) {
			best, bp = tag, p
		}
	}
	return best, best != ""
}

func TestSelectKeepsEveryOldUpdate(t *testing.T) {
	var cur, tags []string
	for _, pre := range []string{"", "v"} {
		for _, v := range []string{"1.2.3", "1.2.4", "1.3.0", "2.0.0", "26.09.1", "26.10.0"} {
			for _, suf := range []string{"", "-alpine", "-apache", "-alpine3.19", "-ls1", "-ls45", "-r2", "-ls45-alpine", "-rc1", "-1"} {
				tags = append(tags, pre+v+suf)
			}
		}
	}
	tags = append(tags, "latest", "1.2", "16", "stable", "version-1.2.4", "apache-1.2.4", "1.2.4-lsx")
	cur = tags
	for _, ceiling := range []string{"patch", "minor", "major"} {
		for _, c := range cur {
			old, found := oldSelect(c, tags, ceiling)
			if !found {
				continue
			}
			got, err := Select(Input{Current: c, Candidates: tags, Ceiling: ceiling})
			if err != nil {
				t.Fatal(err)
			}
			np, _ := parseTag(got.Selected)
			op, _ := parseTag(old)
			if got.Status != StatusUpdate || np.less(op) {
				t.Errorf("%s (%s): old found %s, new %+v", c, ceiling, old, got)
			}
		}
	}
}
