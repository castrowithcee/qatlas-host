package resourcealert

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestDefaultSettingsValid(t *testing.T) {
	if err := DefaultSettings().Validate(); err != nil {
		t.Fatal(err)
	}
}

func TestSettingsJSONRoundTrip(t *testing.T) {
	b, err := json.Marshal(DefaultSettings())
	if err != nil {
		t.Fatal(err)
	}
	var got Settings
	if err := json.Unmarshal(b, &got); err != nil || got != DefaultSettings() {
		t.Fatalf("got %+v, err %v, json %s", got, err, b)
	}
}

func TestValidate(t *testing.T) {
	cases := []struct {
		name string
		mod  func(*Settings)
		want string
	}{
		{"warning not below critical", func(s *Settings) { s.Disk.Warning = 95 }, "disk: warning threshold (95) must be below the critical threshold (95)"},
		{"warning zero", func(s *Settings) { s.Inodes.Warning = 0 }, "inodes: warning threshold must be above 0"},
		{"percent above 100", func(s *Settings) { s.Memory.Critical = 101 }, "memory: critical threshold must be at most 100"},
		{"load factor too big", func(s *Settings) { s.Load.Critical = 101 }, "load: critical threshold must be at most 100 x cores"},
		{"negative duration", func(s *Settings) { s.Disk.DurationSeconds = -1 }, "disk: duration must be between 0 and 86400"},
		{"duration too long", func(s *Settings) { s.Load.DurationSeconds = 86401 }, "load: duration must be between"},
		{"horizon zero", func(s *Settings) { s.Forecast.HorizonDays = 0 }, "forecast: horizon must be between 1 and 90 days"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			s := DefaultSettings()
			c.mod(&s)
			err := s.Validate()
			if err == nil || !strings.Contains(err.Error(), c.want) {
				t.Fatalf("got %v, want %q", err, c.want)
			}
			if _, err := New(s); err == nil {
				t.Fatal("New accepted invalid settings")
			}
		})
	}
}

func TestValidateReportsAll(t *testing.T) {
	s := DefaultSettings()
	s.Disk.Warning, s.Load.Warning = 99, 5
	if n := strings.Count(s.Validate().Error(), "\n"); n != 1 {
		t.Fatalf("want 2 lines, got %d newlines", n)
	}
}
