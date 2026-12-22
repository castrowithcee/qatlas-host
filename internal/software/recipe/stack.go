package recipe

import (
	"fmt"
	"regexp"
	"strings"
)

// StackRoot is the local source of the deployment that qhost leads itself: a git repository without a remote, one
// folder per container recipe. It is a variable so that tests can point it at a temporary tree; nothing else
// changes it.
var StackRoot = "/srv/qhost/stacks"

// StackDir is the folder of the stack of the recipe.
func StackDir(recipe string) string { return StackRoot + "/" + recipe }

// StackFile is one file of the stack, rendered from a template of the recipe like a File step.
type StackFile struct {
	// Name is a plain file name inside the stack folder.
	Name     string
	Template string
}

// Stack makes the recipe a Compose stack of the deployment: its files go to StackDir(recipe name), and the deploy
// service commits and rolls them out. A recipe with a Stack step is a container recipe: besides KernelModule steps it
// has no other step, so it installs no package and the host needs Docker. Only non-secret settings reach its templates.
type Stack struct {
	Files []StackFile
	// Conflict, when set, is asked before an install changes anything; an error refuses the install, for a tool of
	// the same kind that runs on the host already and that qhost does not touch.
	Conflict func() error
	// Keep names the entries of the stack folder, besides secrets.env, that stay when the stack is removed because they
	// are data of the stack or files written for it later, and that a new install of the stack may find there.
	Keep []string
}

// stackFileName is the form of a file name of a stack: no path and no leading dot, so nothing of Git or of the
// settings folder of a stack can be named; only .env, the variables of Compose, may start with one.
var stackFileName = regexp.MustCompile(`^(\.env|[A-Za-z0-9][A-Za-z0-9._-]{0,63})$`)

// composeFile is the file every stack needs at its root.
const composeFile = "compose.yaml"

func (s Stack) validate() error {
	seen := map[string]bool{}
	for _, f := range s.Files {
		if !ValidStackFile(f.Name) || f.Template == "" || strings.ContainsAny(f.Template, `/\`) {
			return fmt.Errorf("the stack file %q or its template is not a plain file name", f.Name)
		}
		if seen[f.Name] {
			return fmt.Errorf("the stack file %s is defined twice", f.Name)
		}
		seen[f.Name] = true
	}
	if !seen[composeFile] {
		return fmt.Errorf("a stack needs the file %s", composeFile)
	}
	return nil
}

// Paths lists the paths the stack writes for the recipe, in order.
func (s Stack) Paths(recipe string) []string {
	out := make([]string, len(s.Files))
	for i, f := range s.Files {
		out[i] = StackDir(recipe) + "/" + f.Name
	}
	return out
}

func (s Stack) files() []string { return nil } // the folder is the recipe's own, so nothing else writes there

func (s Stack) render(r Recipe, backend string, values map[string]string) ([]RenderedFile, error) {
	var out []RenderedFile
	for _, f := range s.Files {
		files, err := File{Path: StackDir(r.Name) + "/" + f.Name, Template: f.Template}.render(r, backend, values)
		if err != nil {
			return nil, err
		}
		out = append(out, files...)
	}
	return out, nil
}

// check refuses what a container recipe may not have: any step but one Stack and kernel modules.
func (Stack) check(r Recipe) error {
	stacks := 0
	for _, s := range r.Steps {
		switch s.(type) {
		case Stack:
			stacks++
		case KernelModule:
		default:
			return fmt.Errorf("a container recipe has the Stack step and kernel modules only")
		}
	}
	if stacks != 1 {
		return fmt.Errorf("a container recipe has exactly one Stack step")
	}
	return nil
}

// Stack returns the Stack step of a container recipe.
func (r Recipe) Stack() (Stack, bool) {
	for _, s := range r.Steps {
		if st, ok := s.(Stack); ok {
			return st, true
		}
	}
	return Stack{}, false
}

// ValidStackFile says name is a file name a Stack step may have.
func ValidStackFile(name string) bool {
	return stackFileName.MatchString(name) && !strings.Contains(name, "..")
}
