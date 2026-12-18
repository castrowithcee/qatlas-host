package hostadmin

import (
	"encoding/binary"
	"strconv"
	"strings"
)

// ParseACLText turns the text form of an ACL, as a tar archive keeps it, into the form of the kernel. The entries are
// lines or separated by commas: "user::rwx", "user:1000:r-x" or, with the number behind a name, "user:name:r-x:1000". A
// name without a number is refused, since it means another account on another host.
func ParseACLText(text string) ([]byte, error) {
	out := binary.LittleEndian.AppendUint32(nil, aclVersion)
	for _, line := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == ',' }) {
		f := strings.Split(strings.TrimSpace(line), ":")
		if len(f) != 3 && len(f) != 4 {
			return nil, errBadACL
		}
		tag, named := aclTextTag(f[0], f[1] != "")
		perm, ok := aclTextPerm(f[2])
		if tag == 0 || !ok {
			return nil, errBadACL
		}
		id := uint64(undefinedID)
		if named {
			number := f[1]
			if len(f) == 4 {
				number = f[3]
			}
			var err error
			if id, err = strconv.ParseUint(number, 10, 32); err != nil {
				return nil, errBadACL
			}
		}
		out = binary.LittleEndian.AppendUint16(out, tag)
		out = binary.LittleEndian.AppendUint16(out, perm)
		out = binary.LittleEndian.AppendUint32(out, uint32(id))
	}
	if len(out) == aclHeader {
		return nil, errBadACL
	}
	return out, nil
}

// aclTextTag is the tag of an entry, 0 for an unknown one.
func aclTextTag(word string, qualified bool) (tag uint16, named bool) {
	switch word {
	case "user", "u":
		if qualified {
			return tagUser, true
		}
		return tagUserObj, false
	case "group", "g":
		if qualified {
			return tagGroup, true
		}
		return tagGroupObj, false
	case "mask", "m":
		return tagMask, false
	case "other", "o":
		return tagOther, false
	}
	return 0, false
}

func aclTextPerm(s string) (perm uint16, ok bool) {
	for _, r := range s {
		switch r {
		case 'r':
			perm |= ACLRead
		case 'w':
			perm |= ACLWrite
		case 'x':
			perm |= ACLExecute
		case '-':
		default:
			return 0, false
		}
	}
	return perm, s != ""
}
