// Package toolreleasetest serves signed releases of an invented tool on this machine. It is meant for tests only.
package toolreleasetest

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"golang.org/x/crypto/ssh"

	"github.com/castrowithcee/qatlas-kit/release/releasetest"

	"github.com/castrowithcee/qatlas-host/internal/host/toolrelease"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

const (
	repository = "example/demo-tool"
	apiPath    = "/" + repository + "/releases"
	namespace  = "demo-release"
)

type release struct {
	TagName    string  `json:"tag_name"`
	Prerelease bool    `json:"prerelease"`
	Assets     []asset `json:"assets"`
}

type asset struct {
	Name string `json:"name"`
	URL  string `json:"url"`
}

// Server has the releases of the tool "demotool".
type Server struct {
	url      string
	signer   ssh.Signer
	releases []release
	blobs    [][]byte
	// Asked counts the requests.
	Asked int
}

// New starts a server, which the code under test asks instead of GitHub, and has every job run in this process instead of
// one with the rights of another user.
func New(t testing.TB) *Server {
	t.Helper()
	s := &Server{signer: releasetest.NewSigner(t)}
	srv := httptest.NewServer(s)
	s.url = srv.URL
	base, run := toolrelease.APIBase, toolrelease.Run
	toolrelease.APIBase = srv.URL + "/repos/"
	toolrelease.Run = func(ctx context.Context, _ toolrelease.Target, r toolrelease.Request, archive []byte) (toolrelease.Report, error) {
		return toolrelease.Serve(ctx, r, bytes.NewReader(archive))
	}
	t.Cleanup(func() {
		toolrelease.APIBase, toolrelease.Run = base, run
		srv.Close()
	})
	return s
}

// Release is the step of a recipe that installs the tool for the user of the setting "user".
func (s *Server) Release() recipe.Release {
	return recipe.Release{Repository: repository, Program: "demotool", Namespace: namespace,
		Keys: []string{strings.TrimSpace(string(ssh.MarshalAuthorizedKey(s.signer.PublicKey())))},
		Man:  []string{"demotool.1"}, UserSetting: "user", Unit: "demotool.service", UnitRemove: "demotool service remove"}
}

// Program is the program of a version, a script that answers with it.
func Program(version string) string {
	return "#!/bin/sh\n[ \"$1\" = version ] && echo demotool " + version + "\n"
}

// Publish adds a release; change, when set, alters its assets after they were signed.
func (s *Server) Publish(t testing.TB, version string, change func(assets map[string][]byte)) {
	t.Helper()
	name := fmt.Sprintf("demotool_%s_linux_%s.tar.gz", version, runtime.GOARCH)
	archive := releasetest.Archive(t, name,
		releasetest.File{Name: "bin/demotool", Body: []byte(Program(version))},
		releasetest.File{Name: "share/man/man1/demotool.1", Body: []byte(".TH DEMOTOOL 1 " + version + "\n")},
		releasetest.File{Name: "share/doc/demotool/NOTES", Body: []byte("not installed\n")})
	assets := releasetest.Release(t, s.signer, namespace, "checksums.txt.sig", map[string][]byte{name: archive})
	if change != nil {
		change(assets)
	}
	r := release{TagName: version, Prerelease: strings.Contains(version, "-")}
	for _, n := range []string{name, "checksums.txt", "checksums.txt.sig"} {
		r.Assets = append(r.Assets, asset{n, s.url + "/repos" + apiPath + "/assets/" + strconv.Itoa(len(s.blobs))})
		s.blobs = append(s.blobs, assets[n])
	}
	s.releases = append(s.releases, r)
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.Asked++
	path := strings.TrimPrefix(r.URL.Path, "/repos"+apiPath)
	if path == "" {
		_ = json.NewEncoder(w).Encode(append([]release{}, s.releases...))
		return
	}
	if tag, ok := strings.CutPrefix(path, "/tags/"); ok {
		for _, rel := range s.releases {
			if rel.TagName == tag {
				_ = json.NewEncoder(w).Encode(rel)
				return
			}
		}
	}
	if id, err := strconv.Atoi(strings.TrimPrefix(path, "/assets/")); err == nil && id >= 0 && id < len(s.blobs) {
		_, _ = w.Write(s.blobs[id])
		return
	}
	http.NotFound(w, r)
}
