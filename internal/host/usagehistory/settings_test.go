package usagehistory

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
)

func TestMissingSettingsFileMeansDefaults(t *testing.T) {
	c, err := NewSettings(t.TempDir()).Read()
	if err != nil || c != DefaultConfig() {
		t.Fatalf("got %+v, %v", c, err)
	}
}

func TestSettingsSurviveARestart(t *testing.T) {
	dir := t.TempDir()
	s := NewSettings(dir)
	want, err := s.Update(func(c *Config) {
		c.Enabled, c.Raw, c.Minutes, c.Hours = false, 2*time.Hour, 10*24*time.Hour, 400*24*time.Hour
	})
	if err != nil {
		t.Fatal(err)
	}
	if got, err := NewSettings(dir).Read(); err != nil || got != want || got.Enabled {
		t.Fatalf("got %+v, %v, want %+v", got, err, want)
	}
}

func TestSettingsRefuseAnUnknownFormatNumberAndKeepTheFile(t *testing.T) {
	for name, doc := range map[string]string{
		"higher":  `{"schema":2,"enabled":true,"added_later":1}`,
		"missing": `{"enabled":true}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), SettingsFile)
			formatnumtest.Seed(t, path, doc)
			s := NewSettings(filepath.Dir(path))
			_, err := s.Read()
			formatnumtest.Refused(t, err, path)
			_, err = s.Update(func(c *Config) { c.Enabled = false })
			formatnumtest.Refused(t, err, path)
			if got, _ := os.ReadFile(path); string(got) != doc {
				t.Fatalf("the file changed: %s", got)
			}
		})
	}
}

func TestUnreadableOrInvalidSettingsAreErrorsNotDefaults(t *testing.T) {
	for name, doc := range map[string]string{
		"not json":     `{"schema":1,`,
		"zero values":  `{"schema":1,"enabled":true}`,
		"out of order": `{"schema":1,"enabled":true,"raw_seconds":259200,"minute_seconds":86400,"hour_seconds":31536000}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), SettingsFile)
			formatnumtest.Seed(t, path, doc)
			s := NewSettings(filepath.Dir(path))
			if c, err := s.Read(); err == nil || !strings.Contains(err.Error(), path) {
				t.Fatalf("got %+v, %v", c, err)
			}
			if _, err := s.Update(func(c *Config) {}); err == nil {
				t.Fatal("an unreadable file was overwritten")
			}
			if got, _ := os.ReadFile(path); string(got) != doc {
				t.Fatalf("the file changed: %s", got)
			}
		})
	}
}

func TestSettingsCheckBoundsAndOrder(t *testing.T) {
	h, d := time.Hour, 24*time.Hour
	cases := map[string]Config{
		"raw too short":     {Raw: h - time.Second, Minutes: 7 * d, Hours: 365 * d},
		"raw too long":      {Raw: 7*d + time.Second, Minutes: 30 * d, Hours: 365 * d},
		"minutes too short": {Raw: h, Minutes: d - time.Second, Hours: 365 * d},
		"minutes too long":  {Raw: h, Minutes: 91 * d, Hours: 365 * d},
		"hours too short":   {Raw: h, Minutes: d, Hours: 7*d - time.Second},
		"hours too long":    {Raw: h, Minutes: d, Hours: 5*365*d + time.Second},
		"minutes < raw":     {Raw: 3 * d, Minutes: 2 * d, Hours: 365 * d},
		"hours < minutes":   {Raw: h, Minutes: 30 * d, Hours: 20 * d},
	}
	for name, c := range cases {
		var ie *InvalidError
		if err := Validate(c); !errors.As(err, &ie) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
	for _, c := range []Config{DefaultConfig(), {Raw: h, Minutes: d, Hours: 7 * d}, {Raw: 7 * d, Minutes: 7 * d, Hours: 5 * 365 * d}} {
		if err := Validate(c); err != nil {
			t.Errorf("%+v: %v", c, err)
		}
	}
}
