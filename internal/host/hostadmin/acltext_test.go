package hostadmin

import (
	"reflect"
	"testing"
)

func TestParseACLTextReadsBothForms(t *testing.T) {
	mask := uint16(5)
	want := RawACL{User: 7, Group: 5, Other: 0, Mask: &mask, Users: []ACLID{{1000, 5}}, Groups: []ACLID{{200033, 4}}}
	for _, text := range []string{"user::rwx\nuser:1000:r-x\ngroup::r-x\ngroup:200033:r--\nmask::r-x\nother::---\n",
		"user::rwx,user:alice:r-x:1000,group::r-x,group:db:r--:200033,mask::r-x,other::---"} {
		raw, err := ParseACLText(text)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := DecodeACL(raw); err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %+v, %v", text, got, err)
		}
	}
	for _, bad := range []string{"", "user::", "user:alice:rwx", "user:4294967296:rwx", "users::rwx", "user::rwz", "user", "user:1:r:2:3"} {
		if _, err := ParseACLText(bad); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
}
