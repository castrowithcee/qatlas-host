// Package own carries the help pages of the interface of an own control station, for a computer qhost does not
// administer, in the page model of the kit's helppages package.
package own

import (
	"embed"
	"io/fs"
)

//go:embed */*.md
var files embed.FS

// FS is the root of the pages: every folder is a topic.
var FS fs.FS = files
