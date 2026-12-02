package service_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/registry/registrytest"
)

func suggestHarness(t *testing.T, tags []string, labels map[string]string) *harness {
	t.Helper()
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{"demo/app": tags}, Labels: labels})
	return boundWith(t, nil, nil, withRegistry(srv.URL))
}

func TestSuggestSuggestedAndGivenFilter(t *testing.T) {
	h := suggestHarness(t, []string{"1.2.3", "1.2.4", "1.3.0", "2.0.0", "2.1.0-rc.1", "1.2.3-alpine", "latest"},
		map[string]string{sourceLabel: demoSourceURL})
	var res control.UpdatesSuggestResult
	if err := h.call(control.UpdatesSuggestCommand, control.UpdatesSuggestArgs{Stack: "demo-stack"}, &res); err != nil {
		t.Fatal(err)
	}
	if res.Stack != "demo-stack" || len(res.Variables) != 1 {
		t.Fatalf("result = %+v", res)
	}
	v := res.Variables[0]
	if v.Variable != demoDetectedVar || v.Current != "1.2.3" || v.Filter != `^[0-9]+\.[0-9]+\.[0-9]+$` || v.Suggested != v.Filter ||
		v.Sentence == "" || !slices.Equal(v.Tags, []string{"2.0.0", "1.3.0", "1.2.4", "1.2.3"}) || v.Selected != "1.3.0" ||
		v.ChangelogSource != demoRepo || v.Error != "" {
		t.Fatalf("suggested = %+v", v)
	}

}

func TestSuggestGivenFilter(t *testing.T) {
	h := suggestHarness(t, []string{"1.2.3", "1.2.4", "1.3.0", "2.0.0"}, nil)
	var res control.UpdatesSuggestResult
	args := control.UpdatesSuggestArgs{Stack: "demo-stack", Variable: demoDetectedVar, Filter: `^1\.2\.`}
	if err := h.call(control.UpdatesSuggestCommand, args, &res); err != nil {
		t.Fatal(err)
	}
	v := res.Variables[0]
	if v.Filter != `^1\.2\.` || v.Suggested != `^[0-9]+\.[0-9]+\.[0-9]+$` || !slices.Equal(v.Tags, []string{"1.2.4", "1.2.3"}) || v.Selected != "1.2.4" {
		t.Fatalf("given = %+v", v)
	}
}

func TestSuggestWritesNothingAndBoundsTags(t *testing.T) {
	var tags []string
	for i := 0; i < control.MaxSuggestTags+5; i++ {
		tags = append(tags, "1.2."+string(rune('0'+i/10))+string(rune('0'+i%10)))
	}
	h := suggestHarness(t, tags, nil)
	var res control.UpdatesSuggestResult
	if err := h.call(control.UpdatesSuggestCommand, control.UpdatesSuggestArgs{Stack: "demo-stack"}, &res); err != nil {
		t.Fatal(err)
	}
	if v := res.Variables[0]; len(v.Tags) != control.MaxSuggestTags || v.TagsOmitted != 5 || v.Tags[0] != "1.2.24" || v.ChangelogSource != "" {
		t.Fatalf("variable = %+v", v)
	}
	// The detection stays what it was: never checked.
	var list control.UpdatesResult
	if err := h.call(control.UpdatesListCommand, control.UpdatesArgs{Stack: "demo-stack"}, &list); err != nil {
		t.Fatal(err)
	}
	if s := stackNamed(list, "demo-stack"); !s.Checked.IsZero() || len(s.Items) != 0 {
		t.Fatalf("stored = %+v", s)
	}
}

func TestSuggestRefusals(t *testing.T) {
	h := suggestHarness(t, []string{"1.2.3"}, nil)
	for name, tc := range map[string]struct {
		args control.UpdatesSuggestArgs
		code string
	}{
		"no stack":         {control.UpdatesSuggestArgs{}, control.CodeBadRequest},
		"unknown stack":    {control.UpdatesSuggestArgs{Stack: "nope"}, control.CodeNoSuchStack},
		"broken stack":     {control.UpdatesSuggestArgs{Stack: "broken-stack"}, control.CodeUnreadable},
		"bad regex":        {control.UpdatesSuggestArgs{Stack: "demo-stack", Filter: "("}, control.CodeInvalid},
		"long filter":      {control.UpdatesSuggestArgs{Stack: "demo-stack", Filter: strings.Repeat("a", control.MaxSuggestFilterLen+1)}, control.CodeInvalid},
		"unknown variable": {control.UpdatesSuggestArgs{Stack: "demo-stack", Variable: "NOPE"}, control.CodeInvalid},
	} {
		t.Run(name, func(t *testing.T) { wantCode(t, h.call(control.UpdatesSuggestCommand, tc.args, nil), tc.code) })
	}
}
