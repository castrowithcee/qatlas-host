// Package agentguide carries the guide for agents that qhost prints: a Markdown skill in the open SKILL.md
// format, written for the version that prints it. The guide holds the rules, the workflows and the machine
// readable outputs of the command line; a test holds every command and flag it names to the command tree.
package agentguide

import (
	_ "embed"
	"strings"
)

//go:embed SKILL.md
var guide string

// versionToken marks where the version of the program is written into the guide.
const versionToken = "{{version}}"

// Text returns the guide for the given version of qhost.
func Text(version string) string {
	return strings.ReplaceAll(guide, versionToken, version)
}
