package tui

import (
	"testing"

	"github.com/castrowithcee/qatlas-kit/i18n"
	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

func TestModeCellShowsTheCeilingAndWarnsOnAutomaticMajor(t *testing.T) {
	keys, err := kittui.NewKeymap(keyTable(), kittui.CharsetUnicode)
	if err != nil {
		t.Fatal(err)
	}
	text, err := kittui.NewTranslator(i18n.English, catalog(), keys)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		row  stackRow
		want string
		warn bool
	}{
		{stackRow{mode: "automatic", ceiling: "minor"}, "auto · minor", false},
		{stackRow{mode: "automatic", ceiling: "major"}, "auto · major", true},
		{stackRow{mode: "manual", ceiling: "major"}, "man · major", false},
		{stackRow{mode: "automatic"}, "automatic", false},
		{stackRow{mode: "none", ceiling: "minor"}, "none", false},
		{stackRow{mode: "automatic", ceiling: "patch", trigger: "webhook"}, "auto · patch, webhook", false},
	} {
		tones := map[string]kittui.TextStyle{}
		got := modeCell(tc.row, text, tones, "-")
		if _, warned := tones[got]; got != tc.want || warned != tc.warn {
			t.Errorf("%+v = %q warned %v, want %q warned %v", tc.row, got, warned, tc.want, tc.warn)
		}
	}
}
