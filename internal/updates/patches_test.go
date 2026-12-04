package updates

import (
	"slices"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/registry/registrytest"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

func fixedTag(service, image, tag string) stacks.Finding {
	return stacks.Finding{Service: service, Kind: stacks.FindingFixedTag, Image: image, Tag: tag}
}

func patchStack(findings ...stacks.Finding) stacks.Stack {
	return stacks.Stack{Name: "s", Findings: findings}
}

func TestPatchesOfFixedTagsStayInTheLine(t *testing.T) {
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{
		"demo/cache": {"7.2.7-bookworm", "7.2.8-bookworm", "7.4.0-bookworm", "7.2.9-alpine", "7.2.9-rc1-bookworm"},
		"demo/db":    {"16-alpine", "16.3-alpine"},
	}})
	st := patchStack(
		fixedTag("cache", host+"/demo/cache", "7.2.7-bookworm"),
		fixedTag("db", host+"/demo/db", "16-alpine"),
		fixedTag("gone", host+"/demo/missing", "1.0.0"),
		stacks.Finding{Service: "web", Kind: stacks.FindingFloatingTag, Image: host + "/demo/cache"},
	)
	d := detector(srv.URL, anonymous).WithPatches()
	got := check(t, d, st)["s"]
	want := []engine.PatchNote{{Service: "cache", Image: host + "/demo/cache", Current: "7.2.7-bookworm", Available: "7.2.8-bookworm"}}
	if !slices.Equal(got.Patches, want) {
		t.Fatalf("patches = %+v", got.Patches)
	}
}

func TestPatchesAreOnlyAskedForOnRequest(t *testing.T) {
	srv := registrytest.New(t, registrytest.Config{Repos: map[string][]string{"demo/cache": {"7.2.7", "7.2.8"}}})
	st := patchStack(fixedTag("cache", host+"/demo/cache", "7.2.7"))
	if got := check(t, detector(srv.URL, anonymous), st)["s"]; got.Patches != nil {
		t.Fatalf("patches without request = %+v", got.Patches)
	}
	got := check(t, detector(srv.URL, anonymous).WithPatches(), patchStack(fixedTag("cache", host+"/demo/cache", "7.2.8")))["s"]
	if got.Patches == nil || len(got.Patches) != 0 {
		t.Fatalf("no higher patch must give an empty, non-nil list, got %#v", got.Patches)
	}
}
