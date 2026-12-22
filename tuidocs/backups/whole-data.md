---
title: "8. Files of the accounts and services"
order: 28
keywords: [files, home, srv, opt, owner]
screens: [backups/whole/data]
---
# 8. Files of the accounts and services

Each folder of /home, /srv, /opt and /usr/local is an entry. A folder that is here gets only what is missing in it, and no file is replaced. The owners follow the accounts of this server.

The files of /root are not ticked, because they can hold access to other servers. Data of Docker and of the stacks comes with the stacks.

Same on the command line: `sudo qhost backup restore-data`.
