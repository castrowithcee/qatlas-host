package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(10, helptopics.Topic{Name: "qhost", Short: "What qhost is and what it is for", Text: overviewShort, Full: overview})
}

const overview = `qhost is a platform of modules for a Linux host. It runs as a service and manages the host through modules: host administration, and the deployment of its Docker stacks from a stacks repository, which keeps them rolled out and up to date.

Two ways to install it:
- A Linux host, as root, with the host service: curl -fsSL https://github.com/castrowithcee/qatlas-host/releases/latest/download/install.sh | sudo sh. It is updated with sudo qhost update and removed with sudo qhost uninstall.
- A control station of your own, for one user, without root and without a service, on macOS, Linux and WSL: curl -fsSL https://github.com/castrowithcee/qatlas-host/releases/latest/download/install-user.sh | sh. It goes into ~/.local; qhost at a terminal then opens it, qhost update updates it and qhost uninstall removes it, keeping the vault unless --delete-vault is given. On macOS install it with this command: a program saved by a browser is blocked, since it carries no Apple signature.

More help:
- qhost --help: all commands and help topics
- qhost <command> --help: one command
- qhost help <topic>: one help topic
- qhost agent-guide: the guide for agents of this version, as a SKILL.md; with --write <folder> it writes <folder>/qhost/SKILL.md`
