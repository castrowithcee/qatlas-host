package ownermap

import (
	"encoding/binary"
	"errors"
	"fmt"
	"strings"
)

// Owners are the owner of an entry and its ACLs as the kernel keeps them, nil without one, all with numbers of a host.
type Owners struct {
	UID, GID        int
	ACL, DefaultACL []byte
}

// Move gives the owners the numbers they have in the new engine. The error joins every number that cannot move; the
// owners are then not usable.
func (s Shift) Move(o Owners) (Owners, error) {
	out := o
	var errs []error
	add := func(err error) {
		if err != nil {
			errs = append(errs, err)
		}
	}
	for _, n := range []struct {
		kind string
		from int
		to   *int
	}{{kindUser, o.UID, &out.UID}, {kindGroup, o.GID, &out.GID}} {
		if n.from < 0 || int64(n.from) > 1<<32-1 {
			add(fmt.Errorf("the %s ID %d is none", n.kind, n.from))
			continue
		}
		in, err := s.inside(n.kind, uint32(n.from))
		add(err)
		// inside checked that the new range holds it.
		id, _ := s.to(n.kind).Outside(uint64(in))
		*n.to = int(id)
	}
	for _, p := range []*[]byte{&out.ACL, &out.DefaultACL} {
		if *p != nil {
			acl, err := s.mapACL(*p, func(kind string, id uint32) (uint32, error) {
				in, err := s.inside(kind, id)
				to, _ := s.to(kind).Outside(uint64(in))
				return uint32(to), err
			})
			*p = acl
			add(err)
		}
	}
	return out, errors.Join(errs...)
}

// Holds returns nil when every number of the owners belongs to the engine of n.
func (n Namespace) Holds(o Owners) error {
	_, err := Shift{From: n, To: n}.Move(o)
	return err
}

// maxProblems is how many numbers a refusal names.
const maxProblems = 20

// Problems collects what keeps the entries of a tree or an archive from moving, each number once with an example.
type Problems struct {
	list []string
	more int
	seen map[idError]bool
}

// Add takes the error of the entry name; nil adds nothing.
func (p *Problems) Add(err error, name string) {
	for _, one := range split(err) {
		var id *idError
		if errors.As(one, &id) {
			if p.seen[*id] {
				continue
			}
			if p.seen == nil {
				p.seen = map[idError]bool{}
			}
			p.seen[*id] = true
		}
		if len(p.list) >= maxProblems {
			p.more++
			continue
		}
		p.list = append(p.list, fmt.Sprintf("%v (for example %s)", one, printable(name)))
	}
}

// List names the problems, the last line how many more there are.
func (p *Problems) List() []string {
	if p.more > 0 {
		return append(p.list[:len(p.list):len(p.list)], fmt.Sprintf("and %d more", p.more))
	}
	return p.list
}

// Err joins the problems, nil without any.
func (p *Problems) Err() error {
	if len(p.list) == 0 {
		return nil
	}
	return errors.New(strings.Join(p.List(), "; "))
}

// MapACL returns the ACL raw, as the kernel keeps it, with the number that number gives for each named user and group.
// An entry it has none for is left out; dropped counts those.
func MapACL(raw []byte, number func(group bool, id uint32) (uint32, bool)) (out []byte, dropped int, err error) {
	if len(raw) < aclHeader || (len(raw)-aclHeader)%aclEntry != 0 || binary.LittleEndian.Uint32(raw) != aclVersion {
		return nil, 0, errors.New("the ACL is not in a form qhost understands")
	}
	out = append(out, raw[:aclHeader]...)
	for p := aclHeader; p < len(raw); p += aclEntry {
		e := append([]byte(nil), raw[p:p+aclEntry]...)
		if tag := binary.LittleEndian.Uint16(e); tag == aclUserNamed || tag == aclGroupName {
			id, ok := number(tag == aclGroupName, binary.LittleEndian.Uint32(e[4:]))
			if !ok {
				dropped++
				continue
			}
			binary.LittleEndian.PutUint32(e[4:], id)
		}
		out = append(out, e...)
	}
	return out, dropped, nil
}
