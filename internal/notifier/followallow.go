package notifier

import (
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"
	"slices"

	"github.com/castrowithcee/qatlas-kit/configfile"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

const (
	// FollowAllowFile lists, in the state directory of the host service, the rootless instances that may follow
	// the channels of the host. Only the host service writes it, on the request of root; the files below a
	// rootless instance are the user's own, so the instance alone cannot decide this.
	FollowAllowFile = "notify-follow-allow.json"
	// followAllowSchema is the format number of notify-follow-allow.json.
	followAllowSchema = 1
)

type followAllowDoc struct {
	Schema int      `json:"schema"`
	Users  []string `json:"users"`
}

// FollowAllow is the list of the rootless instances, by user, that may follow the channels of the host. No file
// means none.
type FollowAllow struct {
	store *configfile.Store[followAllowDoc]
}

// OpenFollowAllow prepares the list in stateDir; nothing is written before the first change.
func OpenFollowAllow(stateDir string) (*FollowAllow, error) {
	path := filepath.Join(stateDir, FollowAllowFile)
	st, err := configfile.NewStore(path, configfile.Codec[followAllowDoc]{
		Validate: func(d followAllowDoc) error { return formatnum.Check(path, "schema", d.Schema, followAllowSchema) },
		Encode:   func(d followAllowDoc) ([]byte, error) { return json.MarshalIndent(d, "", "  ") },
		Decode: func(b []byte) (followAllowDoc, error) {
			var d followAllowDoc
			if err := formatnum.CheckJSON(path, "schema", b, followAllowSchema); err != nil {
				return d, err
			}
			return d, strictDecode(b, &d)
		},
	})
	if err != nil {
		return nil, err
	}
	return &FollowAllow{store: st}, nil
}

// Users returns the users in name order.
func (f *FollowAllow) Users() ([]string, error) {
	d, _, err := f.store.LoadVersioned()
	if errors.Is(err, fs.ErrNotExist) {
		return []string{}, nil
	}
	if d.Users == nil {
		d.Users = []string{}
	}
	return d.Users, err
}

// Allows tells whether user is on the list.
func (f *FollowAllow) Allows(user string) (bool, error) {
	users, err := f.Users()
	return slices.Contains(users, user), err
}

// Set puts user on the list or takes it off; both are no failure when already so. It returns the list after.
func (f *FollowAllow) Set(user string, allowed bool) ([]string, error) {
	var users []string
	_, err := f.store.Update(func(d followAllowDoc) (followAllowDoc, error) {
		users = slices.DeleteFunc(slices.Clone(d.Users), func(u string) bool { return u == user })
		if allowed {
			users = append(users, user)
			slices.Sort(users)
		}
		return followAllowDoc{Schema: followAllowSchema, Users: users}, nil
	})
	return users, err
}

// CheckFollowAllowFormat checks the format number of the list in stateDir, changing nothing. A file that does
// not exist passes.
func CheckFollowAllowFormat(stateDir string) error {
	return formatnum.CheckFile(filepath.Join(stateDir, FollowAllowFile), "schema", followAllowSchema)
}
