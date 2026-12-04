package changelog

import (
	"strings"
	"testing"
)

const sampleNotes = "## What's new\n- Added a dashboard\n\n## Breaking Changes\n- The `cache` service is now required in compose\n- Old env vars removed\n### Details\nSee the table.\n\n## Fixes\n- Fixed a crash\n- Migration required for the sample database\n"

func TestExcerptSection(t *testing.T) {
	got := Excerpt(sampleNotes)
	want := ExcerptNotice + "\n## Breaking Changes\n- The `cache` service is now required in compose\n- Old env vars removed\n### Details\nSee the table.\n- Migration required for the sample database"
	if got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestExcerptKeywordLine(t *testing.T) {
	got := Excerpt("Intro\nMigration required: run the sample script\nOutro")
	if got != ExcerptNotice+"\nMigration required: run the sample script" {
		t.Fatalf("got %q", got)
	}
}

func TestExcerptEmpty(t *testing.T) {
	if got := Excerpt("## Features\n- Added a thing\n- Fixed a bug"); got != "" {
		t.Fatalf("got %q", got)
	}
}

func TestExcerptCaseInsensitive(t *testing.T) {
	if got := Excerpt("DEPRECATED flag --old"); !strings.Contains(got, "DEPRECATED flag") {
		t.Fatalf("got %q", got)
	}
}

func TestExcerptLimit(t *testing.T) {
	body := "## Upgrade notes\n" + strings.Repeat("- step\n", 40)
	lines := strings.Split(Excerpt(body), "\n")
	if len(lines) != maxExcerptLines+1 {
		t.Fatalf("got %d lines", len(lines))
	}
}

func TestExcerptControlCharacters(t *testing.T) {
	got := Excerpt("## Breaking\x1b[31m Changes\x07\n- gone\x00 now\x1b]0;title\x07")
	if strings.ContainsAny(got, "\x1b\x07\x00") || !strings.Contains(got, "## Breaking Changes") || !strings.Contains(got, "- gone now") {
		t.Fatalf("got %q", got)
	}
}
