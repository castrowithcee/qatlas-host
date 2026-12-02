package stacks

import "strings"

// imageCheck is the checked request that shows an application of one image is ready: its path, the status
// 200 and the texts that must and must not appear. Port is where the image serves it by default.
type imageCheck struct {
	port               int
	path               string
	contains, excludes string
}

// imageChecks is the list of images with a verified path and text, keyed by the repository without registry
// host for Docker Hub and without the library/ prefix. Only add an application whose path and text were
// tried against a running release.
var imageChecks = map[string]imageCheck{
	"nextcloud":            {port: 80, path: "/status.php", contains: `"maintenance":false`, excludes: `"needsDbUpgrade":true`},
	"louislam/uptime-kuma": {port: 3001, path: "/api/entry-page", contains: `"type":"entryPage"`},
}

var hubHosts = []string{"docker.io/", "index.docker.io/", "registry-1.docker.io/"}

// lookupImageCheck finds the entry of an image repository such as docker.io/library/nextcloud.
func lookupImageCheck(repo string) (imageCheck, bool) {
	repo = strings.ToLower(repo)
	for _, h := range hubHosts {
		repo = strings.TrimPrefix(repo, h)
	}
	repo = strings.TrimPrefix(repo, "library/")
	c, ok := imageChecks[repo]
	return c, ok
}
