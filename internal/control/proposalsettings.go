package control

import (
	"encoding/json"
	"slices"

	"github.com/castrowithcee/qatlas-kit/approval"
)

// sectionFingerprintLabel separates the fingerprints of a settings section from every other hash.
const sectionFingerprintLabel = "qhost/proposal/settings-section/v1"

// StaleSectionError says that a section a proposal names changed since the proposal was submitted.
type StaleSectionError struct{ Section string }

func (e *StaleSectionError) Error() string {
	return "the settings section " + e.Section + " changed since the proposal was submitted"
}

// sections splits settings into its sections by their JSON name, without the version. A section that is not set
// is absent.
func sections(s StackSettings) (map[string]json.RawMessage, error) {
	data, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}
	var m map[string]json.RawMessage
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, err
	}
	delete(m, "version")
	return m, nil
}

// Named lists the sections the settings of the proposal name, sorted.
func (c ProposalStackSettings) Named() ([]string, error) {
	m, err := sections(c.Settings)
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(m))
	for n := range m {
		names = append(names, n)
	}
	slices.Sort(names)
	return names, nil
}

// SectionBase returns the fingerprint of each named section of c as it is in cur, which is nil for a stack
// without settings. A section cur does not have counts as absent.
func (c ProposalStackSettings) SectionBase(cur *StackSettings) (map[string]string, error) {
	names, err := c.Named()
	if err != nil {
		return nil, err
	}
	have, err := currentSections(cur)
	if err != nil {
		return nil, err
	}
	out := make(map[string]string, len(names))
	for _, n := range names {
		if out[n], err = approval.Fingerprint(sectionFingerprintLabel, have[n]); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func currentSections(cur *StackSettings) (map[string]json.RawMessage, error) {
	if cur == nil {
		return nil, nil
	}
	return sections(*cur)
}

// Stale names the first section c names that is not as it was at submission, or "" when none changed or c is of
// the older form, which has no stand to compare.
func (c ProposalStackSettings) Stale(cur *StackSettings) (string, error) {
	if c.Base == nil {
		return "", nil
	}
	now, err := c.SectionBase(cur)
	if err != nil {
		return "", err
	}
	names, _ := c.Named()
	for _, n := range names {
		if now[n] != c.Base[n] {
			return n, nil
		}
	}
	return "", nil
}

// Merge returns the settings to write: cur with each named section replaced, or the proposed settings as they
// are for a proposal of the older form. It checks nothing.
func (c ProposalStackSettings) Merge(cur *StackSettings) (StackSettings, error) {
	if c.Base == nil {
		return c.Settings, nil
	}
	m, err := currentSections(cur)
	if err != nil {
		return StackSettings{}, err
	}
	if m == nil {
		m = map[string]json.RawMessage{}
	}
	named, err := sections(c.Settings)
	if err != nil {
		return StackSettings{}, err
	}
	for n, v := range named {
		m[n] = v
	}
	version, _ := json.Marshal(c.Settings.Version)
	m["version"] = version
	data, err := json.Marshal(m)
	if err != nil {
		return StackSettings{}, err
	}
	var out StackSettings
	err = json.Unmarshal(data, &out)
	return out, err
}

// Keep returns the sections of full that c names, with the version of full.
func (c ProposalStackSettings) Keep(full StackSettings) (StackSettings, error) {
	named, err := sections(c.Settings)
	if err != nil {
		return StackSettings{}, err
	}
	all, err := sections(full)
	if err != nil {
		return StackSettings{}, err
	}
	kept := map[string]json.RawMessage{}
	for n := range named {
		if v, ok := all[n]; ok {
			kept[n] = v
		}
	}
	version, _ := json.Marshal(full.Version)
	kept["version"] = version
	data, err := json.Marshal(kept)
	if err != nil {
		return StackSettings{}, err
	}
	var out StackSettings
	err = json.Unmarshal(data, &out)
	return out, err
}
