package hostchange

import (
	"context"
	"strings"
	"testing"
	"testing/fstest"

	"github.com/castrowithcee/qatlas-host/internal/host/pkgmgr"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// epelPlan plans the install of restic on an invented host of the RHEL family with the given files and packages.
func epelPlan(t *testing.T, osRelease string, files map[string]string, rpms string) (Plan, error) {
	t.Helper()
	return epelRecipePlan(t, recipes.Restic(), osRelease, files, rpms)
}

func epelRecipePlan(t *testing.T, rec recipe.Recipe, osRelease string, files map[string]string, rpms string) (Plan, error) {
	t.Helper()
	fsys := fstest.MapFS{"etc/os-release": {Data: []byte(osRelease)}}
	for p, c := range files {
		fsys[p] = &fstest.MapFile{Data: []byte(c)}
	}
	env := pkgmgr.Env{FS: fsys, Run: func(context.Context, string, ...string) ([]byte, error) { return []byte(rpms), nil }}
	reg, err := recipe.NewRegistry(rec)
	if err != nil {
		t.Fatal(err)
	}
	r := NewRegistry()
	if err := RegisterRecipeActions(r, RecipeHost{Env: env, Recipes: reg}); err != nil {
		t.Fatal(err)
	}
	return r.Describe(ActionRecipeInstall, []string{rec.Name}, nil)
}

func commandLines(p Plan) string {
	var out []string
	for _, c := range p.Commands {
		out = append(out, c.Display())
	}
	return strings.Join(out, "\n")
}

const rocky9 = "ID=rocky\nID_LIKE=\"rhel centos fedora\"\nVERSION_ID=\"9.4\"\n"

func TestInstallOnRockyWithoutEPELSetsItUpInTheSameStep(t *testing.T) {
	p, err := epelPlan(t, rocky9, nil, "bash 0:5.1-1\n")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"EPEL 9", "mirror of the Fedora project", "repo=epel-9", "all packages of this host", "CRB", "/etc/yum.repos.d/qhost-epel.repo", "/etc/pki/rpm-gpg/RPM-GPG-KEY-qhost-epel"} {
		if !strings.Contains(p.Sentence, want) {
			t.Errorf("the sentence lacks %q: %s", want, p.Sentence)
		}
	}
	cmds := commandLines(p)
	for _, want := range []string{"dnf config-manager --set-enabled crb", "makecache", "install", "restic"} {
		if !strings.Contains(cmds, want) {
			t.Errorf("the commands lack %q:\n%s", want, cmds)
		}
	}
	// the repository file and its key are written before the package is installed
	if strings.Index(cmds, "qhost-epel.repo") > strings.Index(cmds, "dnf -y install") {
		t.Errorf("the source comes after the package:\n%s", cmds)
	}
}

func TestFail2banOnTheRHELFamilyInstallsTheServerFromEPELWithoutTheFirewalldPackage(t *testing.T) {
	for major, osRelease := range map[string]string{"9": rocky9, "10": "ID=almalinux\nVERSION_ID=\"10.0\"\n"} {
		p, err := epelRecipePlan(t, recipes.Fail2ban(), osRelease, nil, "bash 0:5.1-1\n")
		if err != nil {
			t.Fatal(err)
		}
		cmds := commandLines(p)
		if !strings.Contains(p.Sentence, "EPEL "+major) || !strings.Contains(cmds, "fail2ban-server python3-systemd nftables") || strings.Contains(cmds, "fail2ban python3-systemd") {
			t.Errorf("release %s: %s\n%s", major, p.Sentence, cmds)
		}
		if strings.Contains(cmds, "firewall") {
			t.Errorf("release %s: the install touches firewalld:\n%s", major, cmds)
		}
	}
}

func TestInstallOnEPEL10UsesItsRepository(t *testing.T) {
	p, err := epelPlan(t, "ID=almalinux\nID_LIKE=\"rhel centos fedora\"\nVERSION_ID=\"10.0\"\n", nil, "")
	if err != nil || !strings.Contains(p.Sentence, "EPEL 10") || !strings.Contains(p.Sentence, "repo=epel-10") {
		t.Fatalf("%v %s", err, p.Sentence)
	}
}

func TestInstallOnRHELTurnsOnCodeReadyBuilder(t *testing.T) {
	p, err := epelPlan(t, "ID=rhel\nVERSION_ID=\"9.4\"\n", nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(commandLines(p), "subscription-manager repos --enable=codeready-builder-for-rhel-9-") || !strings.Contains(p.Sentence, "CodeReady Builder") {
		t.Errorf("%s\n%s", p.Sentence, commandLines(p))
	}
}

func TestInstallLeavesAnExistingEPELAlone(t *testing.T) {
	for name, c := range map[string]struct {
		files map[string]string
		rpms  string
	}{
		"epel.repo of epel-release": {map[string]string{"etc/yum.repos.d/epel.repo": "[epel]\n"}, ""},
		"file of an earlier run":    {map[string]string{"etc/yum.repos.d/qhost-epel.repo": "[qhost-epel]\n"}, ""},
		"package epel-release":      {nil, "epel-release 0:9-7.el9\n"},
	} {
		p, err := epelPlan(t, rocky9, c.files, c.rpms)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if strings.Contains(p.Sentence, "EPEL") || strings.Contains(commandLines(p), "config-manager") || strings.Contains(commandLines(p), "epel.repo") {
			t.Errorf("%s: EPEL is set up again:\n%s", name, p.Sentence)
		}
		if !strings.Contains(commandLines(p), "install") {
			t.Errorf("%s: the package is not installed", name)
		}
	}
}

func TestInstallRefusesAReleaseWithoutAKeyAndSkipsOtherSystems(t *testing.T) {
	_, err := epelPlan(t, "ID=rocky\nVERSION_ID=\"8.10\"\n", nil, "")
	if err == nil || !strings.Contains(err.Error(), "EPEL 9 and 10 only") {
		t.Errorf("release 8: %v", err)
	}
	// Fedora has the tool itself, so there is no EPEL to set up.
	p, err := epelPlan(t, "ID=fedora\nVERSION_ID=\"42\"\n", nil, "")
	if err != nil || strings.Contains(p.Sentence, "EPEL") {
		t.Errorf("fedora: %v %s", err, p.Sentence)
	}
}

func TestInstallOnDebianHasNoSourceSetUp(t *testing.T) {
	w := newRecipeWorld(t, func(r *recipe.Recipe) {
		r.Steps = append([]recipe.Step{recipe.EPEL{Keys: map[string]string{"9": recipesKeyForTest(t)}}}, r.Steps...)
	})
	plan, err := w.runner.Registry.Describe(ActionRecipeInstall, []string{"demo-tool"}, nil)
	if err != nil || strings.Contains(plan.Sentence, "Extra Packages") {
		t.Fatalf("%v %s", err, plan.Sentence)
	}
}

func recipesKeyForTest(t *testing.T) string {
	t.Helper()
	files, err := recipes.Restic().Files("dnf", map[string]string{recipe.HostRHELMajor: "9"})
	if err != nil {
		t.Fatal(err)
	}
	return string(files[1].Content)
}

func TestTheCRBPartUndoTurnsItOffOnlyWhenQhostTurnedItOn(t *testing.T) {
	on, err := inverseCRB(recipePartState{Kind: partCRB, State: []byte(`{"tool":"dnf","repo":"crb","enabled":true}`)})
	if err != nil || commandLines(on) != "dnf config-manager --set-disabled crb" {
		t.Fatalf("%v %q", err, commandLines(on))
	}
	rhel, err := inverseCRB(recipePartState{Kind: partCRB, State: []byte(`{"tool":"subscription-manager","repo":"codeready-builder-for-rhel-9-x86_64-rpms","enabled":true}`)})
	if err != nil || commandLines(rhel) != "subscription-manager repos --disable=codeready-builder-for-rhel-9-x86_64-rpms" {
		t.Fatalf("%v %q", err, commandLines(rhel))
	}
	off, err := inverseCRB(recipePartState{Kind: partCRB, State: []byte(`{"tool":"dnf","repo":"crb","enabled":false}`)})
	if err != nil || len(off.Commands) != 0 {
		t.Fatalf("an enabled source of the admin is turned off: %v %v", err, off.Commands)
	}
	if _, err := inverseCRB(recipePartState{Kind: partCRB, State: []byte(`{"tool":"sh","repo":"crb","enabled":true}`)}); err == nil {
		t.Error("a state with another tool was accepted")
	}
	if _, err := inverseCRB(recipePartState{Kind: partCRB, State: []byte(`{"tool":"dnf","repo":"-x --y","enabled":true}`)}); err == nil {
		t.Error("a state with a bad repository was accepted")
	}
}

func TestCRBPartCapturesWhetherTheSourceWasOff(t *testing.T) {
	for name, c := range map[string]struct {
		repo string
		want string
	}{
		"off":      {"[crb]\nname=CRB\nenabled=0\n", `"enabled":true`},
		"on":       {"[crb]\nname=CRB\nenabled=1\n", `"enabled":false`},
		"no line":  {"[crb]\nname=CRB\n", `"enabled":false`},
		"other":    {"[baseos]\nenabled=1\n[crb]\nenabled = 0\n", `"enabled":true`},
		"not here": {"[baseos]\nenabled=1\n", `"enabled":false`},
	} {
		env := pkgmgr.Env{FS: fstest.MapFS{"etc/yum.repos.d/rocky.repo": {Data: []byte(c.repo)}}}
		part, err := recipeActions{env: env}.crbPart("rocky", "9")
		if err != nil {
			t.Fatal(err)
		}
		got, err := part.plan.Capture(context.Background())
		if err != nil || !strings.Contains(string(got), c.want) {
			t.Errorf("%s: %s %v, want %s", name, got, err, c.want)
		}
	}
}
