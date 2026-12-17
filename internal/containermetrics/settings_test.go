package containermetrics

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum/formatnumtest"
	"github.com/castrowithcee/qatlas-host/internal/runtimedb"
)

func TestMissingSettingsFileMeansNinetyDays(t *testing.T) {
	if keep, err := NewSettings(t.TempDir()).Read(); err != nil || keep != 90*day {
		t.Fatalf("got %v, %v", keep, err)
	}
}

func TestSettingsSurviveARestart(t *testing.T) {
	dir := t.TempDir()
	if _, err := NewSettings(dir).Update(400 * day); err != nil {
		t.Fatal(err)
	}
	if got, err := NewSettings(dir).Read(); err != nil || got != 400*day {
		t.Fatalf("got %v, %v", got, err)
	}
}

func TestSettingsRefuseAnUnknownFormatNumberAndKeepTheFile(t *testing.T) {
	for name, doc := range map[string]string{
		"higher":  `{"schema":2,"hour_seconds":864000,"added_later":1}`,
		"missing": `{"hour_seconds":864000}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), SettingsFile)
			formatnumtest.Seed(t, path, doc)
			s := NewSettings(filepath.Dir(path))
			_, err := s.Read()
			formatnumtest.Refused(t, err, path)
			_, err = s.Update(30 * day)
			formatnumtest.Refused(t, err, path)
			formatnumtest.Refused(t, CheckFormat(filepath.Dir(path)), path)
			if got, _ := os.ReadFile(path); string(got) != doc {
				t.Fatalf("the file changed: %s", got)
			}
		})
	}
}

func TestUnreadableOrInvalidSettingsAreErrorsNotDefaults(t *testing.T) {
	for name, doc := range map[string]string{
		"not json": `{"schema":1,`,
		"zero":     `{"schema":1}`,
		"too long": `{"schema":1,"hour_seconds":999999999}`,
	} {
		t.Run(name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), SettingsFile)
			formatnumtest.Seed(t, path, doc)
			s := NewSettings(filepath.Dir(path))
			if _, err := s.Read(); err == nil || !strings.Contains(err.Error(), path) {
				t.Fatalf("err = %v", err)
			}
			if _, err := s.Update(30 * day); err == nil {
				t.Fatal("an unreadable file was overwritten")
			}
			if got, _ := os.ReadFile(path); string(got) != doc {
				t.Fatalf("the file changed: %s", got)
			}
		})
	}
}

func TestRetentionIsBounded(t *testing.T) {
	var ie *InvalidError
	for _, d := range []time.Duration{MinKeep - time.Second, MaxKeep + time.Second, 0} {
		if err := Validate(d); !errors.As(err, &ie) {
			t.Errorf("%v: err = %v", d, err)
		}
	}
	for _, d := range []time.Duration{MinKeep, DefaultKeep, MaxKeep} {
		if err := Validate(d); err != nil {
			t.Errorf("%v: %v", d, err)
		}
	}
}

// A change reaches the running database without a restart, while the sampler prunes at the same time.
func TestApplyChangesTheRetentionOfTheRunningDatabase(t *testing.T) {
	_, rt, _ := open(t)
	s := NewSettings(t.TempDir())
	if err := s.Apply(rt); err != nil || rt.Retention() != DefaultKeep {
		t.Fatalf("retention = %v, %v", rt.Retention(), err)
	}
	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for i := 0; i < 20; i++ {
			_ = rt.Prune(t.Context(), t0)
		}
	}()
	if _, err := s.Update(365 * day); err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(rt); err != nil {
		t.Fatal(err)
	}
	wg.Wait()
	if rt.Retention() != 365*day {
		t.Fatalf("retention = %v", rt.Retention())
	}
}

func TestAnUnusableFileKeepsTheHoursForTheLongestTime(t *testing.T) {
	_, rt, _ := open(t)
	s := NewSettings(t.TempDir())
	if _, err := s.Update(365 * day); err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(rt); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(s.Path(), []byte(`{"schema":1,`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Apply(rt); err == nil || rt.Retention() != MaxKeep {
		t.Fatalf("err = %v, retention = %v", err, rt.Retention())
	}
}

func TestTablesAreRegisteredWithTheirRetention(t *testing.T) {
	names := map[string]time.Duration{}
	for _, tab := range runtimedb.Tables {
		names[tab.Name] = tab.Keep
	}
	if names[rawTable] != 48*time.Hour || names[HourTable] != DefaultKeep {
		t.Fatalf("tables = %v", names)
	}
}
