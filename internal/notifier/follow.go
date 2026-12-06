package notifier

import (
	"encoding/json"
	"errors"
	"io/fs"
	"path/filepath"

	"github.com/castrowithcee/qatlas-kit/configfile"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

const (
	// FollowFile tells, in the state directory of a deploy instance, whether the instance follows the channels
	// of the host. An earlier release does not know the file and sends through the channels of the instance.
	FollowFile = "notify-follow.json"
	// followSchema is the format number of notify-follow.json.
	followSchema = 1
)

type followDoc struct {
	Schema     int  `json:"schema"`
	FollowHost bool `json:"follow_host"`
}

// Follow is the setting of a deploy instance whether it hands its events to the host service instead of sending
// them through its own channels. No file means own channels.
type Follow struct {
	store *configfile.Store[followDoc]
}

// OpenFollow prepares the setting in stateDir; nothing is written before the first change.
func OpenFollow(stateDir string) (*Follow, error) {
	path := filepath.Join(stateDir, FollowFile)
	st, err := configfile.NewStore(path, configfile.Codec[followDoc]{
		Validate: func(d followDoc) error { return formatnum.Check(path, "schema", d.Schema, followSchema) },
		Encode:   func(d followDoc) ([]byte, error) { return json.MarshalIndent(d, "", "  ") },
		Decode: func(b []byte) (followDoc, error) {
			var d followDoc
			if err := formatnum.CheckJSON(path, "schema", b, followSchema); err != nil {
				return d, err
			}
			return d, strictDecode(b, &d)
		},
	})
	if err != nil {
		return nil, err
	}
	return &Follow{store: st}, nil
}

// FollowsHost tells whether the instance follows the channels of the host.
func (f *Follow) FollowsHost() (bool, error) {
	d, _, err := f.store.LoadVersioned()
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	return d.FollowHost, err
}

// Set stores whether the instance follows the channels of the host.
func (f *Follow) Set(follow bool) error {
	_, err := f.store.Update(func(followDoc) (followDoc, error) {
		return followDoc{Schema: followSchema, FollowHost: follow}, nil
	})
	return err
}
