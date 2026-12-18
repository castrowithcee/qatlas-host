package compose

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// partsRunner answers the docker calls of an export from a list of volumes.
type partsRunner struct{ config, volumes string }

func (r partsRunner) Run(_ context.Context, c Command) (Result, error) {
	line, last := strings.Join(c.Args, " "), c.Args[len(c.Args)-1]
	out := ""
	switch {
	case c.Args[0] == "compose":
		out = r.config
	case strings.HasPrefix(line, "volume ls "):
		out = r.volumes
	case strings.HasPrefix(line, "volume inspect ") && last == "shop_nfs":
		out = `{"Driver":"local","Mountpoint":"/v/shop_nfs/_data","Options":{"type":"nfs"}}`
	case strings.HasPrefix(line, "volume inspect "):
		out = `{"Driver":"local","Mountpoint":"/v/` + last + `/_data","Options":null}`
	case last == "demo/web:1":
		out = `{"id":"sha256:aa","digests":["demo/web@sha256:bb"],"os":"linux","arch":"arm64"}` + "\n"
	default:
		return Result{}, &ExitError{Code: 1}
	}
	_, err := c.Stdout.Write([]byte(out))
	return Result{}, err
}

func TestStackVolumesHoldsEveryVolumeOfTheProjectByItsKey(t *testing.T) {
	st := newStack(t, false)
	e := SizeEngine{Exec: &Executor{Runner: partsRunner{
		config: `{"volumes":{"db":{"name":"shop_db"},"nfs":{"name":"shop_nfs"},"new":{"name":"shop_new"},"ext":{"name":"shared","external":true},"far":{"name":"shop_far","driver":"local","driver_opts":{"type":"nfs"}}}}`,
		volumes: "shop_db|" + st.Name + "|db\nshop_nfs|" + st.Name + "|nfs\nshared||\nother_db|other|db\n" +
			"shop_tools|" + st.Name + "|tools\nshop_old|" + st.Name + "|db\n",
	}}}
	vols, err := e.StackVolumes(context.Background(), st)
	if err != nil {
		t.Fatal(err)
	}
	want := []StackVolume{
		{Key: "db", Name: "shop_db", Exists: true, Driver: "local", Mountpoint: "/v/shop_db/_data"},
		{Key: "ext", Name: "shared", External: true, Exists: true, Driver: "local", Mountpoint: "/v/shared/_data"},
		{Key: "far", Name: "shop_far", Driver: "local", Options: true},
		{Key: "new", Name: "shop_new"},
		{Key: "nfs", Name: "shop_nfs", Exists: true, Driver: "local", Mountpoint: "/v/shop_nfs/_data", Options: true},
		// The key of shop_old belongs to another volume now.
		{Key: "shop_old", Name: "shop_old", Exists: true, Driver: "local", Mountpoint: "/v/shop_old/_data"},
		{Key: "tools", Name: "shop_tools", Exists: true, Driver: "local", Mountpoint: "/v/shop_tools/_data"},
	}
	if !slices.Equal(vols, want) {
		t.Fatalf("volumes = %+v", vols)
	}
}

func TestImageFingerprintReadsIDDigestsAndPlatform(t *testing.T) {
	e := SizeEngine{Exec: &Executor{Runner: partsRunner{}}}
	f, err := e.ImageFingerprint(context.Background(), "demo/web:1")
	if err != nil || f.ID != "sha256:aa" || !slices.Equal(f.Digests, []string{"demo/web@sha256:bb"}) || f.Architecture != "linux/arm64" {
		t.Fatalf("%+v, %v", f, err)
	}
	for _, ref := range []string{"demo/missing:1", "--all"} {
		if _, err := e.ImageFingerprint(context.Background(), ref); err == nil {
			t.Errorf("%s has a fingerprint", ref)
		}
	}
}
