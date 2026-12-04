package service_test

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/castrowithcee/qatlas-host/internal/control"
)

func (h *harness) proposeMove(path, into string) (control.ProposalInfo, error) {
	h.t.Helper()
	content, _ := json.Marshal(control.ProposalSourceMoveInput{Path: path, Into: into})
	var info control.ProposalInfo
	err := h.call(control.ProposalSubmitCommand, control.ProposalSubmitArgs{Kind: control.ProposalKindSourceMove, Content: content}, &info)
	return info, err
}

func (h *harness) proposalContent(id string) control.ProposalSourceMove {
	h.t.Helper()
	var shown control.ProposalShowResult
	if err := h.call(control.ProposalShowCommand, control.ProposalIDArgs{ID: id}, &shown); err != nil {
		h.t.Fatal(err)
	}
	var c control.ProposalSourceMove
	if err := json.Unmarshal(shown.Content, &c); err != nil {
		h.t.Fatal(err)
	}
	return c
}

func TestMoveProposalIsBoundToThePreviewAndChangesNothing(t *testing.T) {
	h, into := moveSource(t, &fakeDocker{}, nil)
	files := projectFiles()
	files["compose.yaml"] = "services:\n  app:\n    image: registry.example.test/demo/web:${WEB_VERSION}\n    ports:\n      - \"443:8443\"\n      - \"127.0.0.1:9000:9000\"\n    volumes:\n      - ./data:/var/lib/demo\n"
	p := project(t, "myapp", files)
	beforeP, beforeQ := tree(t, p), tree(t, into)

	info, err := h.proposeMove(p, into)
	if err != nil {
		t.Fatal(err)
	}
	c := h.proposalContent(info.ID)
	preview := h.move(p, into)
	if c.Base != preview.Binding() || c.Path != p || c.Into != into || c.Target != filepath.Join(into, "myapp") || c.Stack != "myapp" {
		t.Fatalf("content = %+v, preview binding %s", c, preview.Binding())
	}
	if len(c.Ports) != 2 || c.Ports[0] != 443 || c.Ports[1] != 9000 {
		t.Fatalf("ports = %v", c.Ports)
	}
	if !maps.Equal(beforeP, tree(t, p)) || !maps.Equal(beforeQ, tree(t, into)) {
		t.Fatal("submitting changed a folder")
	}
}

func TestMoveBindingFollowsTheStateOfThePreview(t *testing.T) {
	h, into := moveSource(t, &fakeDocker{}, nil)
	files := projectFiles()
	files["compose.yaml"] = "services:\n  app:\n    image: registry.example.test/demo/web:${WEB_VERSION}\n    ports:\n      - \"443:8443\"\n"
	p := project(t, "myapp", files)
	c := h.move(p, into)
	// The same state gives the same binding; another file in the folder, or another port, is another state.
	if h.move(p, into).Binding() != c.Binding() {
		t.Fatal("the binding of an unchanged folder differs")
	}
	writeTree(t, p, map[string]string{"extra.txt": "x"})
	if h.move(p, into).Binding() == c.Binding() {
		t.Fatal("a new file left the binding as it was")
	}
	if err := os.Remove(filepath.Join(p, "extra.txt")); err != nil {
		t.Fatal(err)
	}
	writeTree(t, p, map[string]string{"compose.yaml": strings.Replace(files["compose.yaml"], "443:8443", "8443:8443", 1)})
	if h.move(p, into).Binding() == c.Binding() {
		t.Fatal("a changed port left the binding as it was")
	}
}

func TestMoveProposalRefusesEveryBlockOfThePreview(t *testing.T) {
	fd := &fakeDocker{}
	h, into := moveSource(t, fd, nil)

	named := projectFiles()
	named["compose.yaml"] = "name: other\n" + moveCompose
	abs := filepath.Join(tempBase(t), "myapp")
	absFiles := projectFiles()
	absFiles["compose.yaml"] = "services:\n  app:\n    image: registry.example.test/demo/web:${WEB_VERSION}\n    volumes:\n      - " + abs + "/data:/var/lib/demo\n"
	writeTree(t, abs, absFiles)

	pinned := project(t, "renamed", projectFiles())
	fd.list = append(fd.list, running("c1", "legacy-app-1", map[string]string{lblProject: "legacy", lblDir: pinned}))

	for name, tc := range map[string]struct{ path, code string }{
		"name taken":           {project(t, "myapp", named), control.MoveNameTaken},
		"absolute bind mount":  {abs, control.MoveAbsoluteBind},
		"project name changes": {pinned, control.MoveProjectName},
		"target exists":        {project(t, "other", projectFiles()), control.MoveTargetExists},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := h.proposeMove(tc.path, into)
			wantCode(t, err, control.CodeInvalid)
			if !strings.Contains(err.Error(), tc.code) {
				t.Fatalf("err = %v, want code %s", err, tc.code)
			}
		})
	}
}

func TestMoveProposalRefusesSecretsInEnvForARemoteWithoutNamingValues(t *testing.T) {
	secret := "demo-" + "placeholder-" + "value"
	files := projectFiles()
	files[".env"] = "WEB_VERSION=1.2.3\nAPI_PASSWORD=" + secret + "\n"
	p := project(t, "myapp", files)

	remote := startWith(t, nil, withDocker(&fakeDocker{}))
	remote.withKey()
	if _, err := remote.set(remote.srv.Key().Fingerprint); err != nil {
		t.Fatal(err)
	}
	_, err := remote.proposeMove(p, remote.dir)
	wantCode(t, err, control.CodeInvalid)
	if !strings.Contains(err.Error(), control.MoveSecretsInEnv) || strings.Contains(err.Error(), secret) {
		t.Fatalf("err = %v", err)
	}

	// A local source only warns, and the stored proposal never holds a value of .env.
	h, into := moveSource(t, &fakeDocker{}, nil)
	info, err := h.proposeMove(p, into)
	if err != nil {
		t.Fatal(err)
	}
	var shown control.ProposalShowResult
	if err := h.call(control.ProposalShowCommand, control.ProposalIDArgs{ID: info.ID}, &shown); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(shown.Content), secret) || strings.Contains(string(shown.Content), "API_PASSWORD") {
		t.Fatalf("the proposal holds .env: %s", shown.Content)
	}
}

func TestMoveProposalRefusesBadContent(t *testing.T) {
	h, into := moveSource(t, &fakeDocker{}, nil)
	p := project(t, "myapp", projectFiles())
	for name, content := range map[string]string{
		"unknown field": `{"path":"` + p + `","into":"` + into + `","include":["x"]}`,
		"relative path": `{"path":"myapp","into":"` + into + `"}`,
		"relative into": `{"path":"` + p + `","into":"stacks"}`,
		"no path":       `{"into":"` + into + `"}`,
		"not an object": `"x"`,
	} {
		t.Run(name, func(t *testing.T) {
			err := h.call(control.ProposalSubmitCommand, control.ProposalSubmitArgs{Kind: control.ProposalKindSourceMove, Content: json.RawMessage(content)}, nil)
			wantCode(t, err, control.CodeInvalid)
		})
	}
	_, err := h.proposeMove(p, into+"-none")
	wantCode(t, err, control.CodeNoSuchSource)
}
