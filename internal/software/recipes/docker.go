package recipes

import (
	"io/fs"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// DockerRecipeName is the name of the recipe Docker.
const DockerRecipeName = "docker"

// dockerPackages are Docker CE with Compose v2 and Buildx, as the package source of Docker names them.
var dockerPackages = []string{"docker-ce", "docker-ce-cli", "containerd.io", "docker-buildx-plugin", "docker-compose-plugin"}

// DockerRecipe installs Docker CE from the package source of Docker. A Docker that is there already, also the
// distribution's docker.io, is taken over as it is: no package is replaced, and take-over merges the settings of its template
// into /etc/docker/daemon.json. The key is the public release key of Docker; a test pins it.
func DockerRecipe() recipe.Recipe {
	sub, err := fs.Sub(templates, "templates")
	if err != nil {
		panic(err)
	}
	key, err := fs.ReadFile(sub, "docker-release.asc")
	if err != nil {
		panic(err)
	}
	return recipe.Recipe{
		Name:  DockerRecipeName,
		Title: recipe.Text{EN: "Docker", DE: "Docker"},
		Summary: recipe.Text{
			EN: "Docker Engine (Docker CE) with Compose v2 and Buildx from the package source of Docker. A Docker that is already there is taken over, not replaced.",
			DE: "Docker Engine (Docker CE) mit Compose v2 und Buildx aus der Paketquelle von Docker. Ein vorhandenes Docker wird übernommen, nicht ausgetauscht.",
		},
		// Other builds of Docker that count as there: the distribution's docker.io, whose packages Docker CE would
		// replace, and Docker CE without the Buildx and Compose plugins, which hosts often lack. Installing next
		// to either would write a second package source, so they are taken over.
		Others: [][]string{{"docker.io"}, {"docker-ce", "docker-ce-cli", "containerd.io"}},
		Steps: []recipe.Step{
			recipe.Source{Name: "docker", URIs: []string{"https://download.docker.com/linux/{distro}"},
				Suites: []string{"{codename}"}, Components: []string{"stable"}, Key: string(key)},
			recipe.Package{Names: dockerPackages},
			recipe.Merge{Path: "/etc/docker/daemon.json", Template: "docker-daemon.json.tmpl"},
			recipe.Service{Unit: "docker.service"},
			recipe.Verify{Units: []string{"docker.service"}},
		},
		Templates: sub,
	}
}
