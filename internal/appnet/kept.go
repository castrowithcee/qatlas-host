package appnet

import "github.com/castrowithcee/qatlas-host/internal/stacks"

// Kept tells whether st has a file of its own, whatever its compose files say or whether they are still there.
func (s *Store) Kept(st stacks.Stack) (bool, error) {
	if s == nil {
		return false, nil
	}
	rec, err := s.read(st)
	return rec != nil || err != nil, err
}
