---
title: Setup from a profile of Qatlas Host
order: 16
keywords: [shipped profile, base, role, web host, test server, Traefik, Caddy, first setup, secure base]
screens: ["title:title.fsprofile"]
---
# Setup from a profile of Qatlas Host

Once an administrator exists, {fsprofile} on the page First setup offers the profiles that come with Qatlas Host, so you need no file of your own. Choose a base, a role or both.

- **Base, secure-base:** SSH with key login only (the port stays 22), the firewall on with nothing more open, automatic security updates and fail2ban.
- **Role, web host with Traefik or Caddy:** Docker, the reverse proxy and fail2ban, and the ports 22 (SSH), 80 and 443 open, each with its reason. A role replaces the firewall and recipes of the base as a whole, which is why it names SSH and fail2ban again.
- **Role, test server:** git, make, Qatlas Argus and fail2ban, for a host that runs the tests of your projects; the firewall stays that of the base. Argus goes to `~/.local` of the administrator who confirms. For another user, install it first under Software.

Qatlas Host shows the same overview as for a setup file: per entry what it does, then every change in its order with its exact commands. Nothing runs before you confirm, and one confirmation runs all changes this login can run. Turning on the firewall opens the port of SSH first, so your login stays possible, and the ports of the role follow without opening one twice.

- **New logins:** the firewall and a new SSH port each need a new login. The run stops there and the page says what to do. Confirm as usual, then choose the profiles again with {fsprofile}.
- **No administrator in it:** a profile of Qatlas Host holds no key and no password, so the administrator comes from the first step.
- **A file of your own:** `qhost profile list` names the profiles and `qhost profile show <name>` prints one as a file to change, then {fsfile} takes it.

Nothing is stored: the choice is only read, shown and run.
