package stacks

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
)

func manyStacks(t *testing.T, n int) string {
	t.Helper()
	root := t.TempDir()
	for i := range n {
		write(t, root, fmt.Sprintf("app-%04d/compose.yaml", i), appCompose)
	}
	return root
}

func unread(list []Stack) (names []string) {
	for _, st := range list {
		if errors.Is(st.Err, ErrNotRead) {
			names = append(names, st.Name)
		}
	}
	return names
}

func TestLoadReadsMoreStacksThanTheDefaultLimit(t *testing.T) {
	list, err := Load(manyStacks(t, 600))
	if err != nil || len(list) != 600 || len(unread(list)) != 0 {
		t.Fatalf("read %d stacks, %d of them not read, err %v", len(list), len(unread(list)), err)
	}
}

func TestLoadBoundsTheStacksReadAndStillReadsKnownOnes(t *testing.T) {
	root := manyStacks(t, 6)
	list, err := loadWithin(root, func(f string) bool { return f == "app-0005" }, 3, MaxReadBytes, readFolder)
	if err != nil || len(list) != 6 {
		t.Fatalf("list = %d, err %v", len(list), err)
	}
	if got := unread(list); !slices.Equal(got, []string{"app-0003", "app-0004"}) {
		t.Fatalf("not read = %v", got)
	}
}

func TestLoadBoundsTheBytesReadAlsoOfBrokenStacks(t *testing.T) {
	root := t.TempDir()
	for _, n := range []string{"a", "b", "c"} {
		write(t, root, n+"/compose.yaml", "services: [unclosed\n# "+strings.Repeat("x", 1000))
	}
	list, err := loadWithin(root, nil, MaxReadStacks, 2000, readFolder)
	if err != nil {
		t.Fatal(err)
	}
	if got := unread(list); !slices.Equal(got, []string{"c"}) {
		t.Fatalf("not read = %v", got)
	}
}

func TestAStackThatIsNotReadTakesNoName(t *testing.T) {
	root := t.TempDir()
	write(t, root, "a/compose.yaml", appCompose)
	write(t, root, "b/compose.yaml", appCompose)
	write(t, root, "c/compose.yaml", "name: b\n"+appCompose)
	list, err := loadWithin(root, func(f string) bool { return f == "c" }, 1, MaxReadBytes, readFolder)
	if err != nil {
		t.Fatal(err)
	}
	for _, st := range list {
		if st.Folder == "c" && (st.Name != "b" || st.Err != nil) {
			t.Fatalf("the known stack lost its name: %+v", st)
		}
	}
}
