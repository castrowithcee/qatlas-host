package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(10, helptopics.Topic{Name: "qhost", Short: "What qhost is and what it is for", Text: overviewShort, Full: overview})
}

const overview = `qhost runs as a service on a Linux host and keeps the Docker stacks of that host rolled out and up to date from its stacks repository.

More help:
- qhost --help: all commands and help topics
- qhost <command> --help: one command
- qhost help <topic>: one help topic
- qhost agent-guide: the guide for agents of this version, as a SKILL.md; with --write <folder> it writes <folder>/qhost/SKILL.md`
