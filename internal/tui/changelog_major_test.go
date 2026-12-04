package tui

import (
	"testing"
	"time"
)

func TestChangelogsOfIgnoresMajorRows(t *testing.T) {
	rows := []changelogRow{
		{Stack: "demo-stack", Variable: "DEMO_APP_VERSION", Kind: "update", Current: "1.2.3", Target: "1.3.0", Status: "release", Version: "1.3.0"},
		{Stack: "demo-stack", Variable: "DEMO_APP_VERSION", Kind: "major", Current: "1.3.0", Target: "2.0.0", Status: "release", Version: "2.0.0"},
		{Stack: "other-stack", Variable: "DEMO_APP_VERSION", Kind: "major", Current: "1.3.0", Target: "2.0.0", Status: "release", Version: "2.0.0"},
	}
	got := changelogsOf(rows, func(string) time.Time { return time.Time{} }, false)
	items := got["demo-stack"].res.Items
	if len(items) != 1 || items[0].Target != "1.3.0" || len(items[0].Releases) != 1 || items[0].Releases[0].Version != "1.3.0" {
		t.Fatalf("items = %+v", items)
	}
	if _, ok := got["other-stack"]; ok {
		t.Fatalf("a stack with major rows only has an entry: %+v", got["other-stack"])
	}
}

func TestChangelogsOfKeepsMajorRowsOnRequest(t *testing.T) {
	rows := []changelogRow{
		{Stack: "demo-stack", Variable: "DEMO_APP_VERSION", Kind: "update", Current: "1.2.3", Target: "1.3.0", Status: "release", Version: "1.3.0"},
		{Stack: "demo-stack", Variable: "DEMO_APP_VERSION", Kind: "major", Current: "1.3.0", Target: "2.0.0", Status: "release", Version: "2.0.0",
			Excerpt: "excerpt only, read the full notes\nBreaking: the old API is gone."},
	}
	got := changelogsOf(rows, func(string) time.Time { return time.Time{} }, true)
	items := got["demo-stack"].res.Items
	if len(items) != 1 || items[0].Target != "2.0.0" || len(items[0].Releases) != 1 || items[0].Releases[0].Excerpt == "" {
		t.Fatalf("items = %+v", items)
	}
}
