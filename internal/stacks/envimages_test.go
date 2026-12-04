package stacks

import "testing"

const runnerImage = "registry.example.test/demo/runner"

func envImages(t *testing.T, compose, dotenv string) Stack {
	t.Helper()
	return one(t, map[string]string{"compose.yaml": compose, ".env": dotenv})
}

func TestEnvironmentImagesAreVersionVariablesInListAndMap(t *testing.T) {
	list := "services:\n  app:\n    image: registry.example.test/demo/app:${APP_TAG}\n    environment:\n      - RUNNER_IMAGE=${RUNNER_IMAGE:-" + runnerImage + ":1.0.1}\n      - FOO=${FOO:-bar}\n      - PLAIN=value\n"
	mapped := "services:\n  app:\n    image: registry.example.test/demo/app:${APP_TAG}\n    environment:\n      RUNNER_IMAGE: ${RUNNER_IMAGE-" + runnerImage + ":1.0.1}\n      FOO: ${FOO:-bar}\n      N: 3\n"
	for name, compose := range map[string]string{"list": list, "map": mapped} {
		s := envImages(t, compose, "APP_TAG=1.0.0\n")
		if len(s.Images) != 2 {
			t.Fatalf("%s: images = %+v", name, s.Images)
		}
		got := s.Images[1]
		want := ImageVar{Service: "app", Image: runnerImage, Var: "RUNNER_IMAGE", Value: "1.0.1", Source: SourceDefault, Whole: true, Default: "1.0.1", Origin: OriginEnvironment}
		if got != want || s.Images[0].Origin != "" || len(s.Findings) != 0 {
			t.Errorf("%s: got %+v findings %+v", name, got, s.Findings)
		}
	}
}

func TestEnvironmentImageTakesItsValueFromEnv(t *testing.T) {
	compose := "services:\n  app:\n    image: registry.example.test/demo/app:1.0.0\n    environment:\n      - RUNNER_IMAGE=${RUNNER_IMAGE:-" + runnerImage + ":1.0.1}\n"
	s := envImages(t, compose, "RUNNER_IMAGE="+runnerImage+":1.2.0\n")
	if len(s.Images) != 1 || s.Images[0].Value != "1.2.0" || s.Images[0].Source != SourceEnv || s.Images[0].Origin != OriginEnvironment {
		t.Errorf("images = %+v", s.Images)
	}
}

func TestEnvironmentValuesWithoutACompleteVersionAreNoImages(t *testing.T) {
	for _, v := range []string{"${X:-bar}", "${X:-demo/runner}", "${X:-demo/runner:latest}", "${X:-demo/runner:1.0}",
		"${X:-demo/runner:1.0.1-rc.1}", "${X:-demo/runner:1.0.1}/more", "prefix-${X:-demo/runner:1.0.1}", "demo/runner:1.0.1"} {
		compose := "services:\n  app:\n    image: registry.example.test/demo/app:1.0.0\n    environment:\n      - X=" + v + "\n"
		if s := envImages(t, compose, ""); len(s.Images) != 0 {
			t.Errorf("%s: images = %+v", v, s.Images)
		}
	}
}

func TestEnvironmentOfALaterComposeFileOverridesPerKey(t *testing.T) {
	s := one(t, map[string]string{
		"compose.yaml":          "services:\n  app:\n    image: registry.example.test/demo/app:1.0.0\n    environment:\n      - RUNNER_IMAGE=${RUNNER_IMAGE:-" + runnerImage + ":1.0.1}\n",
		"compose.override.yaml": "services:\n  app:\n    environment:\n      RUNNER_IMAGE: ${RUNNER_IMAGE:-" + runnerImage + ":2.0.0}\n",
	})
	if len(s.Images) != 1 || s.Images[0].Value != "2.0.0" {
		t.Errorf("images = %+v", s.Images)
	}
}
