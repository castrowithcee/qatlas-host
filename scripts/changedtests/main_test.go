package main

import (
	"reflect"
	"testing"
)

const diffSample = `diff --git a/a_test.go b/a_test.go
--- a/a_test.go
+++ b/a_test.go
@@ -3,0 +4,2 @@ x
+a
+b
@@ -20 +22 @@ y
-c
+d
@@ -30,2 +31,0 @@ z
diff --git a/internal/x/b_test.go b/internal/x/b_test.go
--- /dev/null
+++ b/internal/x/b_test.go
@@ -0,0 +1,5 @@
`

func TestParseDiff(t *testing.T) {
	got := parseDiff(diffSample)
	want := map[string][]span{
		"a_test.go":            {{4, 5}, {22, 22}, {31, 32}},
		"internal/x/b_test.go": {{1, 5}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestChangedTests(t *testing.T) {
	src := `package p

import "testing"

func TestA(t *testing.T) {
	t.Log("a")
}

func Testa(t *testing.T) {}

func helper() {}

func TestB(t *testing.T) {
	t.Log("b")
}

func (s S) TestM() {}
`
	got, err := changedTests("p_test.go", []byte(src), []span{{6, 6}, {9, 9}, {11, 11}, {15, 15}, {17, 17}})
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"TestA", "TestB"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestFormatCaps(t *testing.T) {
	lines, skipped := format(map[string][]string{".": {"TestB", "TestA"}, "./x": {"TestC", "TestD"}}, 3)
	if want := []string{".\tTestA|TestB", "./x\tTestC"}; !reflect.DeepEqual(lines, want) || skipped != 1 {
		t.Fatalf("got %q, skipped %d", lines, skipped)
	}
}

func TestCollectSkipsDeletedFiles(t *testing.T) {
	got, err := collect(t.TempDir(), map[string][]span{"gone_test.go": {{1, 1}}, "x.go": {{1, 1}}})
	if err != nil || len(got) != 0 {
		t.Fatalf("got %v, %v", got, err)
	}
}
