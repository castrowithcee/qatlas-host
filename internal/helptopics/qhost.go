package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(10, helptopics.Topic{Name: "qhost", Short: "What qhost is and what it is for", Text: overviewShort, Full: overview})
}

const overview = `qhost is a platform of modules for a Linux host. It runs as a service and manages the host through modules: host administration, and the deployment of its Docker stacks from a stacks repository, which keeps them rolled out and up to date.

More help:
- qhost --help: all commands and help topics
- qhost <command> --help: one command
- qhost help <topic>: one help topic
- qhost agent-guide: the guide for agents of this version, as a SKILL.md; with --write <folder> it writes <folder>/qhost/SKILL.md`
