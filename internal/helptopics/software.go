package helptopics

import "github.com/castrowithcee/qatlas-kit/helptopics"

func init() {
	register(175, helptopics.Topic{Name: "software-recipes", Short: "Install, set up, remove and take over tools from recipes", Text: softwareShort, Full: softwareTopic})
}

const softwareShort = `A recipe installs and sets up one tool from fixed steps built into qhost: packages, files from a template, a service and a check. A recipe runs no script. Reading changes nothing; changing needs root.

- qhost software list, show and bans read the host live and need no sudo for root and the administrators of the group qhost. On a host that never used a recipe they write nothing.
- sudo qhost software install|configure|remove|take-over <recipe> [key=value...] --confirm changes the host. Without --confirm it shows the sentence and the exact commands and changes nothing (exit code 2).
- A tool that is already there stays as it is until you take it over; remove deletes only the packages qhost installed.
- Every change is a journal entry: sudo qhost host journal lists them, sudo qhost host undo <journal-id> --confirm takes one back.
- A secret setting is never an argument: pipe it as a JSON object on standard input with --secrets-stdin; qhost hands it to the vault of the host service before the change runs.

Examples:
- qhost software list
- sudo qhost software install example-tool mode=quiet
- sudo qhost software install example-tool mode=quiet --confirm
- echo '{"key":"value"}' | sudo qhost software configure example-tool --secrets-stdin --confirm

The complete text is in the manual: man qhost.`

const softwareTopic = `A recipe installs and sets up one tool. Recipes are part of the qhost program, each is built from the same fixed steps and none runs a script or a free command, so everything a recipe does to the host is visible in the sentence and the commands that are shown before it runs.

Steps: install packages, add a package source with its key, write a file from a template with the settings, switch a service on and start it, sign a host in to a Tailscale network, install collections of the CrowdSec Hub, give qhost its own read key for CrowdSec, check the result, and remove again.

Reading (root and the administrators of the group qhost, no sudo):
  qhost software list
  qhost software show <recipe>
  qhost software bans

list shows each recipe with what is on the host, read live: missing (no package of the tool is installed), partial (only some of its packages, for example a library other tools share), foreign (the tool is there but qhost did not set it up and does not lead it), installed (qhost installed it and leads it) or taken-over (it was there and you handed it to qhost). show adds the packages, the files, the services and the settings with their kind and stored value; a secret setting never shows a value. bans lists the addresses the blocking tools block now, today only fail2ban, with tool, jail, address, the start of the ban and its end (empty for a ban without an end). The socket of fail2ban is open to root only, so the host service asks the root helper (task fail2ban-bans), which gives back only these fields, never a line of fail2ban; each run is an entry in the action log (qhost audit). A tool that is not installed or not running is named in a warning. None of these commands writes anything: the state file /etc/qhost/recipes.json is created by the first change only.

Changing (root; each shows the sentence and the exact commands first and needs --confirm):
  sudo qhost software install <recipe> [key=value...]
  sudo qhost software configure <recipe> [key=value...]
  sudo qhost software remove <recipe>
  sudo qhost software take-over <recipe> [key=value...]
  sudo qhost software unban <jail> <address>

install installs only the packages that are missing and leaves the ones that are there. configure writes the files again with the new settings. remove removes only the packages qhost installed; configuration files and package sources it wrote stay, so a later install finds them, and for a taken-over tool it only ends the lead of qhost. take-over installs nothing and changes nothing of the tool: it only records that qhost leads it from now on. A tool that is already there is never changed without take-over. unban lifts the ban of one address in one jail of fail2ban (jail and address as bans shows them) and is refused with a message when fail2ban is not installed, the jail is unknown or the address is not banned there; it is the action fail2ban.unban, which undo takes back by banning the address again for the full ban time of the jail, and an agent may propose it. After an install that writes files, the service of the recipe is restarted so that it reads them, also where the package started it already.

The recipes restic and borg install the package of the distribution and have no settings; the backups set the tools up. list and show report an installed version that is older than the oldest one the backups need (restic 0.12.0, borg 1.2.0) as too old and change nothing. On RHEL, Rocky Linux and AlmaLinux both packages are only in EPEL, which qhost does not set up: install refuses there before any change, and a package you installed yourself can still be taken over. show names this as installable false.

Every change is the action recipe.install, recipe.configure, recipe.remove or recipe.take-over of sudo qhost host apply, with a journal entry and, where possible, an undo (sudo qhost host undo <journal-id>). Upgrading a package that was already installed cannot be undone. Package commands run without questions and wait for the lock of the package manager. An agent may propose install, configure and remove (see qhost help proposals) and never take-over; install and remove of a recipe that makes a key for the vault, such as crowdsec, only a person runs.

Recipes: tmux installs the terminal multiplexer and has no settings. Its configuration is free text and therefore no setting: sudo qhost host apply recipe.tmux-config user <name> --confirm writes standard input to ~/.tmux.conf of that user, system instead of user <name> to /etc/tmux.conf, and base instead of standard input writes the base configuration of qhost. To import a file on the host, redirect it: sudo qhost host apply recipe.tmux-config user <name> --confirm < <file>. An existing file goes to the journal, so undo puts it back. No agent may propose it (see qhost help host-admin).

Settings are checked before anything runs; a value that does not fit its kind is refused with the name of the setting. Secret settings are stored only in the vault of the host service, never in an argument, the journal, the state file or an output; with --secrets-stdin (a JSON object of setting key and value on standard input, never from a terminal) install, configure and take-over first hand them to the host service, which checks them and stores them under the name of the recipe and the setting. Only root may do that, and no agent may: an agent has no way to give or propose a secret setting. If the change fails after the secret was stored, the secret stays in the vault and the next attempt replaces it.

The recipe tailscale installs the client from the package source of Tailscale and starts tailscaled. With an auth key it also signs the host in with 'tailscale up': pipe {"auth-key":"..."} with --secrets-stdin on install or configure. The key goes to the program on standard input and is never an argument; without a key the host is only installed and you sign in yourself. The setting login-server names a control server of your own, such as Headscale, and takes https addresses only; empty means the service of Tailscale. The DNS settings of the host are not changed. take-over never signs in again: a Tailscale that is there keeps its sign-in and its package source. remove signs the host out first if qhost installed it.

A recipe that is a container is a stack of the deployment: install writes its files (compose.yaml and the settings as .env) to /srv/qhost/stacks/<recipe>/, in a local Git repository without a remote that qhost creates and binds as a source with 'qhost source add' if it is missing. The deploy service commits the files, because Git runs only there, and the stack then rolls out by itself, with updates, rollback and backups like every stack; qhost help sources and qhost help containers show the rest. A host needs Docker (the recipe docker) and a set up deploy service: if one is missing, the install stops before it changes anything. Without Docker it names the recipe: sudo qhost software install docker. Without a deploy service, install again with --enable-deploy: the plan then sets up the deploy service (qhost deploy-service setup) and turns the area deploy on (qhost area on deploy) before it writes the stack, and says so in its sentence; both stay if the change is undone. A folder at /srv/qhost/stacks that holds something qhost did not put there, or a stack folder that is not empty, is never overwritten: the install stops and says so. configure writes the files again and the deploy service commits them, so the stack rolls out again. remove stops the containers of the stack through the deploy service (nothing is deleted, the stack is marked as stopped, 'qhost stack start' clears that), removes the files the recipe wrote with a commit and ends the lead; the data and volumes of the stack and its folder stay, and so does secrets.env. Secret settings of a container recipe are written to secrets.env of the stack by the deploy service, which Git never holds, after the first run, and a new run starts so that the stack uses them; they are given with --secrets-stdin as above. A container recipe is installed, never taken over; undo of an install stops the stack and commits the removal of its files.

The recipe crowdsec installs CrowdSec and its firewall bouncer for nftables from the package source of CrowdSec. install also gives qhost its own read access to the local API: qhost runs 'cscli bouncers add qhost-reader -o raw', reads the key that cscli prints and hands it straight to the vault of the host service as recipe-crowdsec-lapi-reader-key; the key is never an argument, a file or an output. install therefore refuses before any change while the vault is locked or the host service does not answer. A bouncer qhost-reader left from an earlier install is deleted first. remove and the undo of install delete the bouncer with 'cscli bouncers delete qhost-reader' and then the key in the vault; the undo of a removal cannot bring the key back. The setting collections installs crowdsecurity/sshd for ssh with 'cscli collections install' and reloads CrowdSec; cscli takes it from the hub index on the host and downloads only a collection that is not there yet, which needs the CrowdSec Hub on the internet. configure installs only what is missing, and its undo removes that again. take-over changes nothing of CrowdSec and registers no bouncer.`
