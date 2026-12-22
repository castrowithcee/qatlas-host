package ownermap

import (
	"bytes"
	"encoding/binary"
	"testing"
)

func TestMapACLRewritesNamedEntriesAndDropsUnknownOnes(t *testing.T) {
	acl := func(entries ...[2]uint32) []byte {
		out := binary.LittleEndian.AppendUint32(nil, aclVersion)
		for _, e := range entries {
			out = binary.LittleEndian.AppendUint32(binary.LittleEndian.AppendUint16(binary.LittleEndian.AppendUint16(out, uint16(e[0])), 7), e[1])
		}
		return out
	}
	number := func(group bool, id uint32) (uint32, bool) {
		if group {
			return id + 2, id == 2000
		}
		return id + 1, id == 2000
	}
	in := acl([2]uint32{1, 9}, [2]uint32{aclUserNamed, 2000}, [2]uint32{aclUserNamed, 2001}, [2]uint32{aclGroupName, 2000})
	got, dropped, err := MapACL(in, number)
	if err != nil || dropped != 1 || !bytes.Equal(got, acl([2]uint32{1, 9}, [2]uint32{aclUserNamed, 2001}, [2]uint32{aclGroupName, 2002})) {
		t.Errorf("%v %d %v", got, dropped, err)
	}
	if _, _, err := MapACL([]byte{1}, number); err == nil {
		t.Error("a broken ACL is taken")
	}
}
