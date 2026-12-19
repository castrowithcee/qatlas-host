package selinux

import (
	"context"
	"reflect"
	"testing"
)

const (
	containerLabel = "system_u:object_r:container_file_t:s0"
	privateLabel   = "system_u:object_r:container_file_t:s0:c1,c2"
	varLibLabel    = "system_u:object_r:var_lib_t:s0"
)

func TestDataTakesTheLabelOfItsPlace(t *testing.T) {
	f := newFake(t, "1")
	for p, label := range map[string]string{"/srv": varLibLabel, "/srv/shop": containerLabel, "/srv/shop/data": privateLabel, "/srv/shop/broken": varLibLabel} {
		write(t, f.Root, p+"/file", "")
		f.labels[p] = label
	}
	for p, want := range map[string]string{"/srv": varLibLabel, "/srv/shop/data": privateLabel, "/srv/shop/broken": containerLabel} {
		if got, err := f.PlaceLabel(p); err != nil || got != want {
			t.Errorf("PlaceLabel(%s) = %q, %v, want %q", p, got, err, want)
		}
	}
	f.Label = nil
	if _, err := f.PlaceLabel("/srv/new/deep/data"); err != nil {
		t.Errorf("a place that does not exist: %v", err)
	}
}

func TestATreeIsRelabelledOnlyWhereItDiffers(t *testing.T) {
	f := newFake(t, "1")
	write(t, f.Root, "/srv/data/file", "")
	f.labels["/srv/data"], f.labels["/srv/data/file"] = privateLabel, privateLabel
	ctx := context.Background()
	for _, run := range []func() error{
		func() error { return f.SetTree(ctx, "/srv/data", privateLabel) },
		func() error { return f.SettleTree(ctx, "/srv/data", containerLabel) },
		func() error { return f.SetTree(ctx, "/srv/data", "") },
		func() error { return f.SettleTree(ctx, "/srv/data", "") },
	} {
		if err := run(); err != nil || f.commands != nil {
			t.Fatalf("ran %q, %v", f.commands, err)
		}
	}
	f.labels["/srv/data/file"] = varLibLabel
	for _, err := range []error{f.SetTree(ctx, "/srv/data", privateLabel), f.SettleTree(ctx, "/srv/data", containerLabel), f.SettleTree(ctx, "/srv/data", varLibLabel), f.SetTree(ctx, "/srv/data", varLibLabel)} {
		if err != nil {
			t.Fatal(err)
		}
	}
	want := []string{"chcon -R -h " + privateLabel + " /srv/data", "chcon -R -h -t container_file_t /srv/data", "restorecon -R /srv/data", "restorecon -R /srv/data"}
	if !reflect.DeepEqual(f.commands, want) {
		t.Errorf("ran %q, want %q", f.commands, want)
	}
}

func TestWithoutSELinuxAPlaceHasNoLabel(t *testing.T) {
	f := newFake(t, "")
	f.Label = func(string) (string, error) { t.Fatal("a label was read without SELinux"); return "", nil }
	if got, err := f.PlaceLabel("/srv/data"); got != "" || err != nil {
		t.Errorf("PlaceLabel = %q, %v", got, err)
	}
}
