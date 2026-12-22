package tui

import (
	"go/ast"
	"go/parser"
	"go/token"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode"

	kittui "github.com/castrowithcee/qatlas-kit/tui"
)

// The files whose texts reach the entries of the restore of a whole host and their results.
var guideTextSources = []string{"../hostrestore/*.go", "../host/hostchange/backup_restore*.go",
	"../host/oldaccounts/plan.go", "../host/oldaccounts/host.go", "../host/oldaccounts/databases.go", "../host/oldaccounts/ranges.go"}

// The places whose texts are no entry and no result: errors of the commands, the question and the journal of an action,
// its warnings and what it captures to take itself back.
var (
	guideErrorCalls   = []string{"fmt.Errorf", "errors.New", "Argf", "hostchange.Argf", "Refusef", "because"}
	guideActionFields = []string{"Sentence", "NotReversible", "Argv"}
	guideActionFuncs  = regexp.MustCompile(`^(planBackup|planRootless|stackRestoreSentence|ownersSentence|sentence|movedAccountsNote|notice|inverse|capture|dropInNote|copied$)`)
	// guideNoScreen are fragments of commands and files, and the placeholders in the commands.
	guideNoScreen = regexp.MustCompile(`^(\[ -e|# Written by qhost|-----BEGIN|PRIVATE KEY$|<.*>$|" ssh-ed25519|\S*ssh-ed25519 |\S+ escrow=$)`)
	guideVerb     = regexp.MustCompile(`%(\[\d+\])?[-+ #0-9.]*[a-zA-Z]`)
	guideKindName = regexp.MustCompile(`^(Kind|RestoreKind|ServiceGroup|RestoreGroup|restoreGroup)[A-Za-z]*$`)
)

// readGuideTexts reads the fixed texts and the kinds of the entries out of the code.
func readGuideTexts(t *testing.T) (texts, kinds map[string]string) {
	t.Helper()
	texts, kinds = map[string]string{}, map[string]string{}
	for _, pattern := range guideTextSources {
		files, err := filepath.Glob(pattern)
		if err != nil || len(files) == 0 {
			t.Fatalf("%s: %v", pattern, err)
		}
		for _, file := range files {
			if !strings.HasSuffix(file, "_test.go") {
				readGuideFile(t, file, texts, kinds)
			}
		}
	}
	return texts, kinds
}

func readGuideFile(t *testing.T, file string, texts, kinds map[string]string) {
	t.Helper()
	fset := token.NewFileSet()
	tree, err := parser.ParseFile(fset, file, nil, 0)
	if err != nil {
		t.Fatal(err)
	}
	var stack []ast.Node
	ast.Inspect(tree, func(n ast.Node) bool {
		if n == nil {
			stack = stack[:len(stack)-1]
			return true
		}
		stack = append(stack, n)
		switch x := n.(type) {
		case *ast.ValueSpec:
			addGuideKinds(x, file, kinds)
		case ast.Expr:
			if insideSum(stack) || isAction(stack) {
				break
			}
			if s, ok := stringOf(x); ok {
				addGuideText(s, filepath.Base(file)+":"+strconv.Itoa(fset.Position(n.Pos()).Line), texts)
			}
		}
		return true
	})
}

func addGuideKinds(v *ast.ValueSpec, file string, kinds map[string]string) {
	for i, name := range v.Names {
		if i < len(v.Values) && guideKindName.MatchString(name.Name) && !strings.HasSuffix(name.Name, "Prefix") {
			if s, ok := stringOf(v.Values[i]); ok {
				kinds[s] = file
			}
		}
	}
}

func addGuideText(s, at string, texts map[string]string) {
	for _, part := range guideParagraphs(guideVerb.ReplaceAllString(s, "%s")) {
		words := strings.ReplaceAll(part, "%s", "")
		if strings.Contains(part, " ") && slices.ContainsFunc([]rune(words), unicode.IsLetter) &&
			!guideNoScreen.MatchString(part) && !strings.Contains(part, ": add it with --add ") {
			texts[part] = at
		}
	}
}

// insideSum reports a part of a text that is joined, which counts as a whole.
func insideSum(stack []ast.Node) bool {
	if len(stack) < 2 {
		return false
	}
	b, ok := stack[len(stack)-2].(*ast.BinaryExpr)
	return ok && b.Op == token.ADD
}

func isAction(stack []ast.Node) bool {
	for _, n := range stack {
		switch x := n.(type) {
		case *ast.FuncDecl:
			if guideActionFuncs.MatchString(x.Name.Name) {
				return true
			}
		case *ast.KeyValueExpr:
			if id, ok := x.Key.(*ast.Ident); ok && slices.Contains(guideActionFields, id.Name) {
				return true
			}
		case *ast.CallExpr:
			name := ""
			switch f := x.Fun.(type) {
			case *ast.Ident:
				name = f.Name
			case *ast.SelectorExpr:
				if id, ok := f.X.(*ast.Ident); ok {
					name = id.Name + "." + f.Sel.Name
				}
			}
			if slices.Contains(guideErrorCalls, name) {
				return true
			}
		}
	}
	return false
}

// stringOf is a text of the code, with %s for what is put into it.
func stringOf(e ast.Expr) (string, bool) {
	switch x := e.(type) {
	case *ast.BasicLit:
		if x.Kind != token.STRING {
			return "", false
		}
		s, err := strconv.Unquote(x.Value)
		return s, err == nil
	case *ast.BinaryExpr:
		a, aok := stringOf(x.X)
		b, bok := stringOf(x.Y)
		if x.Op != token.ADD || !aok && !bok {
			return "", false
		}
		if !aok {
			a = "%s"
		}
		if !bok {
			b = "%s"
		}
		return a + b, true
	}
	return "", false
}

func TestEveryTextOfTheRestoreHasGermanWords(t *testing.T) {
	texts, kinds := readGuideTexts(t)
	if len(texts) < 150 || len(kinds) < 15 {
		t.Fatalf("read %d texts and %d kinds only", len(texts), len(kinds))
	}
	for text, at := range texts {
		de, ok := guideReasonsDE[text]
		if !ok || de == "" {
			t.Errorf("%s: no German words for %q", at, text)
			continue
		}
		if strings.Contains(de, ";") || strings.ContainsAny(de, "–—") {
			t.Errorf("%q reads %q", text, de)
		}
		if strings.Count(text, "%s") != strings.Count(guideVerb.ReplaceAllString(de, "%s"), "%s") {
			t.Errorf("%q has other values than %q", de, text)
		}
	}
	for text := range guideReasonsDE {
		if _, ok := texts[text]; !ok {
			t.Errorf("no text of the code reads %q any more", text)
		}
	}
	for kind, file := range kinds {
		if guideKindTexts[kittui.TextID("gd.kind."+kind)] == [2]string{} {
			t.Errorf("%s: no words for the kind %q", file, kind)
		}
	}
}

func TestValuesInTheTextsOfTheRestoreStay(t *testing.T) {
	for english, want := range map[string]string{
		"its program /opt/demo/run is not here":               "sein Programm /opt/demo/run ist nicht hier",
		"number 1001":                                         "Nummer 1001",
		"3 files, 1.5 MB":                                     "3 Dateien, 1.5 MB",
		"its user demo is not here":                           "sein Benutzer demo ist nicht hier",
		"not created: exit status 1":                          "nicht angelegt: exit status 1",
		"its primary group demo cannot be used: here already": "seine Hauptgruppe demo lässt sich nicht verwenden: schon hier",
	} {
		if got, _ := guideGerman(english); got != want {
			t.Errorf("%q reads %q, want %q", english, got, want)
		}
	}
}
