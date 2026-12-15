package recipe

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"time"
)

// Space refuses a setting whose data would not fit on the disk: the tool keeps about BytesPerDay for each day of the
// duration setting Setting in the folder Dir. It writes nothing.
type Space struct {
	Dir         string
	Setting     string
	BytesPerDay int64
}

func (s Space) validate() error {
	if !filepath.IsAbs(s.Dir) || filepath.Clean(s.Dir) != s.Dir || s.BytesPerDay <= 0 {
		return errors.New("a space step needs a clean absolute folder and a size per day")
	}
	return nil
}
func (Space) files() []string                                                  { return nil }
func (Space) render(Recipe, string, map[string]string) ([]RenderedFile, error) { return nil, nil }

func (s Space) check(r Recipe) error {
	if !slices.ContainsFunc(r.Settings, func(x Setting) bool { return x.Key == s.Setting }) {
		return fmt.Errorf("the recipe has no setting %q", s.Setting)
	}
	return nil
}

// Needed is the space the checked values need at most, in bytes.
func (s Space) Needed(values map[string]string) (int64, error) {
	d, err := ParseDuration(values[s.Setting])
	if err != nil {
		return 0, err
	}
	days := int64((d + 24*time.Hour - 1) / (24 * time.Hour))
	return days * s.BytesPerDay, nil
}
