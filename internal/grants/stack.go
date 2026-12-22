package grants

import (
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// RemoveStack deletes every grant on the stack and returns them. A file without one is not written.
func (s *Store) RemoveStack(stack string) ([]control.Grant, error) {
	return s.removeAll(func(g control.Grant) bool { return !g.AllStacks && g.Stack == stack })
}

// RemoveStations deletes every grant of a control station that gone names and returns them. A file without one is not
// written.
func (s *Store) RemoveStations(gone func(station string) bool) ([]control.Grant, error) {
	return s.removeAll(func(g control.Grant) bool { return g.Station != "" && gone(g.Station) })
}

func (s *Store) removeAll(match func(control.Grant) bool) ([]control.Grant, error) {
	list, err := s.List()
	if err != nil || !slices.ContainsFunc(list, match) {
		return nil, err
	}
	var gone []control.Grant
	_, err = s.store.Update(func(d document) (document, error) {
		gone = nil
		d.Schema = fileSchema
		d.Grants = slices.DeleteFunc(slices.Clone(d.Grants), func(g control.Grant) bool {
			if match(g) {
				gone = append(gone, g)
			}
			return match(g)
		})
		return d, nil
	})
	return gone, err
}
