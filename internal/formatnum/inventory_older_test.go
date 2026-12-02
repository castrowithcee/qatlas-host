package formatnum

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// olderExceptions are stores whose current number does not read the previous one. An entry exists only because
// the user decided, for that store and number, that a fresh setup replaces the transition, and its reason
// names that decision. The tests never add one.
var olderExceptions = []struct {
	Source, File string
	Number       int
	Reason       string
}{
	{"changelog/cache.go", "<owner>_<repo>.json", 2, "format 1 never shipped in a release; the user decided a fresh cache replaces the transition"},
}

// observed is what the code holds for one store: the value of its number constant and the older numbers its
// formatnum calls read.
type observed struct {
	Current int
	Older   []int
}

// Rule: a store that raises its format number to n > 1 must still read or convert number n-1, or carry an
// exception, and every older number it reads has a test that reads a file with it.
func olderProblems(s store, got observed, excepted func(store, int) bool, testExists func(string) bool) []string {
	var out []string
	switch {
	case got.Current > s.Num.Current:
		out = append(out, fmt.Sprintf("the code has number %d, the inventory %d: raise the inventory with a reader of %d, or an exception the user decided", got.Current, s.Num.Current, got.Current-1))
	case got.Current < s.Num.Current:
		out = append(out, fmt.Sprintf("the inventory has number %d, the code %d", s.Num.Current, got.Current))
	}
	read := slices.Clone(got.Older)
	if s.Num.Via != "" {
		read = append(read, s.Num.Older...) // read by the converter, which the caller checked exists
	}
	for _, n := range s.Num.Older {
		if !slices.Contains(read, n) {
			out = append(out, fmt.Sprintf("inventory lists older number %d that the code does not read", n))
		}
		if name := s.Num.Tests[n]; name == "" || !testExists(name) {
			out = append(out, fmt.Sprintf("older number %d has no existing test (%q)", n, name))
		}
	}
	for _, n := range got.Older {
		if !slices.Contains(s.Num.Older, n) {
			out = append(out, fmt.Sprintf("the code reads older number %d that the inventory does not list", n))
		}
	}
	if prev := got.Current - 1; prev >= 1 && !slices.Contains(read, prev) && !excepted(s, got.Current) {
		out = append(out, fmt.Sprintf("number %d does not read or convert number %d and has no exception", got.Current, prev))
	}
	return out
}

func inExceptions(s store, n int) bool {
	for _, e := range olderExceptions {
		if e.Source == s.Source && e.File == s.File && e.Number == n && strings.TrimSpace(e.Reason) != "" {
			return true
		}
	}
	return false
}

// pkgScope holds the package-level constants and variables of a folder and its functions in test files.
type pkgScope struct {
	values map[string]ast.Expr
	funcs  map[string]bool
	tests  map[string]bool
}

func loadScope(t *testing.T, dir string) pkgScope {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no sources in %s: %v", dir, err)
	}
	sc := pkgScope{map[string]ast.Expr{}, map[string]bool{}, map[string]bool{}}
	for _, path := range files {
		f, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		isTest := strings.HasSuffix(path, "_test.go")
		for _, d := range f.Decls {
			switch d := d.(type) {
			case *ast.FuncDecl:
				if isTest {
					sc.tests[d.Name.Name] = true
				} else {
					sc.funcs[d.Name.Name] = true
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					if vs, ok := spec.(*ast.ValueSpec); ok && !isTest && len(vs.Names) == len(vs.Values) {
						for i, n := range vs.Names {
							sc.values[n.Name] = vs.Values[i]
						}
					}
				}
			}
		}
	}
	return sc
}

// eval returns the integers an expression stands for: a literal, a named constant or variable, or a list.
func (sc pkgScope) eval(e ast.Expr) ([]int, bool) {
	switch x := e.(type) {
	case *ast.BasicLit:
		n, err := strconv.Atoi(x.Value)
		return []int{n}, err == nil
	case *ast.Ident:
		if v, ok := sc.values[x.Name]; ok {
			return sc.eval(v)
		}
	case *ast.CompositeLit:
		var out []int
		for _, el := range x.Elts {
			v, ok := sc.eval(el)
			if !ok {
				return nil, false
			}
			out = append(out, v...)
		}
		return out, true
	}
	return nil, false
}

// observe reads the current number and the older numbers from the code of a store's source file. The older
// numbers are the arguments after the constant in its formatnum calls; 0 is a missing number, not a format.
func (sc pkgScope) observe(t *testing.T, s store) observed {
	t.Helper()
	cur, ok := sc.values[s.Num.Const]
	if !ok {
		t.Fatalf("%s: constant %s not found", s.Source, s.Num.Const)
	}
	var got observed
	if got.Current, ok = firstInt(sc.eval(cur)); !ok {
		t.Fatalf("%s: %s is not a number", s.Source, s.Num.Const)
	}
	f, err := parser.ParseFile(token.NewFileSet(), filepath.Join("..", s.Source), nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if call, ok := n.(*ast.CallExpr); ok && isFormatnumCheck(call) {
			for i, a := range call.Args {
				if id, ok := a.(*ast.Ident); ok && id.Name == s.Num.Const {
					got.Older = append(got.Older, sc.olderArgs(t, call.Args[i+1:])...)
				}
			}
		}
		return true
	})
	got.Older = slices.Compact(slices.Sorted(slices.Values(got.Older)))
	return got
}

func isFormatnumCheck(call *ast.CallExpr) bool {
	sel, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "formatnum" && strings.HasPrefix(sel.Sel.Name, "Check")
}

func (sc pkgScope) olderArgs(t *testing.T, args []ast.Expr) []int {
	t.Helper()
	var out []int
	for _, a := range args {
		v, ok := sc.eval(a)
		if !ok {
			t.Fatal("an older number is not a constant")
		}
		for _, n := range v {
			if n != 0 {
				out = append(out, n)
			}
		}
	}
	return out
}

func firstInt(v []int, ok bool) (int, bool) {
	if !ok || len(v) != 1 {
		return 0, false
	}
	return v[0], true
}

// TestEveryStoreReadsItsPreviousNumber fails when the code of a store holds a higher number than the inventory,
// or a number above 1 without reading or converting the one below it and without an exception, or reads an older
// number that has no test.
func TestEveryStoreReadsItsPreviousNumber(t *testing.T) {
	for _, s := range stores {
		t.Run(s.Package+"/"+s.File, func(t *testing.T) {
			sc := loadScope(t, filepath.Join("..", filepath.Dir(s.Source)))
			if s.Num.Via != "" && !sc.funcs[s.Num.Via] {
				t.Fatalf("converter %s does not exist", s.Num.Via)
			}
			for _, p := range olderProblems(s, sc.observe(t, s), inExceptions, func(name string) bool { return sc.tests[name] }) {
				t.Error(p)
			}
		})
	}
	for _, e := range olderExceptions {
		if strings.TrimSpace(e.Reason) == "" || e.Number < 2 {
			t.Errorf("exception %s %s: needs a reason and a number above 1", e.Source, e.File)
		}
	}
}

// TestRaisedNumberWithoutReaderIsCaught is the self-test of the rule: a number raised in the test, not in the
// code, fails without an exception and passes with one.
func TestRaisedNumberWithoutReaderIsCaught(t *testing.T) {
	s := store{Source: "demo/a.go", File: "a.json", Num: number{Const: "v", Current: 2, Older: []int{1}, Tests: map[int]string{1: "T"}}}
	exists := func(string) bool { return true }
	none := func(store, int) bool { return false }
	if p := olderProblems(s, observed{2, []int{1}}, none, exists); len(p) != 0 {
		t.Fatalf("a store that reads its previous number failed: %v", p)
	}
	raised := observed{3, []int{1}}
	if len(olderProblems(s, raised, none, exists)) == 0 {
		t.Fatal("a raised number the inventory does not know passed")
	}
	s.Num.Current = 3
	if len(olderProblems(s, raised, none, exists)) == 0 {
		t.Fatal("number 3 without reading 2 and without an exception passed")
	}
	if p := olderProblems(s, raised, func(store, int) bool { return true }, exists); len(p) != 0 {
		t.Fatalf("an exception did not count: %v", p)
	}
	s.Num.Tests = nil
	s.Num.Current = 2
	if len(olderProblems(s, observed{2, []int{1}}, none, exists)) == 0 {
		t.Fatal("an older number without a test passed")
	}
}
