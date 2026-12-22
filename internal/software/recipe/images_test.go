package recipe

import (
	"strings"
	"testing"
)

func TestHigherAndRaisedImages(t *testing.T) {
	for _, tc := range []struct {
		was, now       string
		higher, raised bool
	}{
		{"acme/app:1.2.0", "acme/app:1.10.0", true, true},
		{"acme/app:1.10.0", "acme/app:1.2.0", false, false},
		{"acme/app:1.2.0", "acme/app:1.2.0", false, false},
		{"acme/app:1.2.0@sha256:aa", "acme/app:1.2.1@sha256:bb", true, true},
		{"acme/app:1.2.0@sha256:aa", "acme/app:1.2.0@sha256:bb", false, false},
		{"acme/app:1.2.0", "acme/other:1.3.0", false, false},
		{"acme/app:1.2.0", "acme/app:1.3.0-alpine", true, false},
		{"acme/app:1.2.0-alpine", "acme/app:1.3.0-alpine", true, true},
		{"acme/app:1.2.0", "acme/app:1.3", true, true},
		{"acme/app:1", "acme/app:2", true, true},
		{"acme/app:2.0.0-rc1", "acme/app:2.0.0", true, false},
		{"acme/app:2.0.0-rc2", "acme/app:2.0.0-rc10", true, false},
		{"acme/app:1.2.0-ls9", "acme/app:1.2.0-ls10", true, true},
		{"acme/app:1.2.0", "acme/app:latest", false, false},
		{"reg.example.test:5000/app:1.2.0", "reg.example.test:5000/app:1.3.0", true, true},
		{"reg.example.test:5000/app", "reg.example.test:5000/app", false, false},
		{"1.2.0", "1.3.0", true, true},
	} {
		if h, r := higher(tc.now, tc.was), raised(tc.was, tc.now); h != tc.higher || r != tc.raised {
			t.Errorf("%s to %s: higher %v raised %v", tc.was, tc.now, h, r)
		}
	}
}

const demoCompose = "services:\n  app:\n    image: acme/app:1.2.0@sha256:aa # pinned\n  job:\n    image: ${JOB_IMAGE}\n"

func TestImagesKeepAHigherVersionAndPutARaiseBack(t *testing.T) {
	const compose, env = "/srv/x/compose.yaml", "/srv/x/.env"
	im := NewImages([]byte(demoCompose), []byte("JOB_IMAGE=acme/job:1.0.0\nADDR=host:1\n"), []byte("JOB_IMAGE=acme/job:1.5.0\nADDR=host:2\n"))
	raised := strings.Replace(demoCompose, "1.2.0@sha256:aa", "1.4.0@sha256:bb", 1)
	if got := string(im.KeepHigher(compose, []byte(demoCompose), []byte(raised))); got != raised {
		t.Errorf("compose: %s", got)
	}
	was := im.Of(compose, []byte(demoCompose))
	if got := string(im.WithoutRaises(compose, []byte(raised), was)); got != demoCompose {
		t.Errorf("compose put back: %s", got)
	}
	if got := string(im.KeepHigher(env, []byte("JOB_IMAGE=acme/job:1.0.0\nADDR=host:1\n"), []byte("JOB_IMAGE=acme/job:1.5.0\nADDR=host:2\n"))); got != "JOB_IMAGE=acme/job:1.5.0\nADDR=host:1\n" {
		t.Errorf(".env: %s", got)
	}
	if got := im.Of(env, []byte("JOB_IMAGE=acme/job:1.5.0\nADDR=host:2\n")); len(got) != 1 {
		t.Errorf("only the variables of an image count: %v", got)
	}
	if got := im.Of("/etc/demo.conf", []byte(demoCompose)); got != nil {
		t.Errorf("a file of a package recipe: %v", got)
	}
}

func TestImagesFollowAVariableThatWasPutInByHand(t *testing.T) {
	now := strings.Replace(demoCompose, "acme/app:1.2.0@sha256:aa", "${APP:-acme/app:1.3.0}", 1)
	want := strings.Replace(demoCompose, "acme/app:1.2.0@sha256:aa", "acme/app:1.6.0", 1)
	im := NewImages([]byte(demoCompose), nil, []byte("APP=acme/app:1.6.0\n"))
	if got := string(im.KeepHigher("/x/compose.yaml", []byte(demoCompose), []byte(now))); got != want {
		t.Errorf("the value of .env: %s", got)
	}
	// a fixed image that stands above the variable of the recipe stays, one below it does not
	fixed := strings.Replace(demoCompose, "${JOB_IMAGE}", "acme/job:3.0.0", 1)
	im = NewImages([]byte(demoCompose), []byte("JOB_IMAGE=acme/job:2.0.0\n"), []byte("JOB_IMAGE=acme/job:1.0.0\n"))
	if got := string(im.KeepHigher("/x/compose.yaml", []byte(demoCompose), []byte(fixed))); got != fixed {
		t.Errorf("a higher fixed image: %s", got)
	}
	fixed = strings.Replace(demoCompose, "${JOB_IMAGE}", "acme/job:1.5.0", 1)
	if got := string(im.KeepHigher("/x/compose.yaml", []byte(demoCompose), []byte(fixed))); got != demoCompose {
		t.Errorf("a lower fixed image: %s", got)
	}
	for _, broken := range []string{"", "services: [", "services:\n  app: 1\n", "- x\n"} {
		if got := string(im.KeepHigher("/x/compose.yaml", []byte(demoCompose), []byte(broken))); got != demoCompose {
			t.Errorf("%q: %s", broken, got)
		}
	}
}
