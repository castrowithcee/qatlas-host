package grants

import (
	"slices"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

// RemoveStack deletes every grant on the stack and returns them. A file without one is not written.
func (s *Store) RemoveStack(stack string) ([]control.Grant, error) {
	list, err := s.List()
	if err != nil || !slices.ContainsFunc(list, func(g control.Grant) bool { return g.Stack == stack }) {
		return nil, err
	}
	var gone []control.Grant
	_, err = s.store.Update(func(d document) (document, error) {
		gone = nil
		d.Schema = fileSchema
		d.Grants = slices.DeleteFunc(slices.Clone(d.Grants), func(g control.Grant) bool {
			if g.Stack == stack {
				gone = append(gone, g)
			}
			return g.Stack == stack
		})
		return d, nil
	})
	return gone, err
}
