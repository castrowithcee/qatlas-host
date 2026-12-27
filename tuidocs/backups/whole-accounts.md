---
title: "7. Accounts and groups"
order: 27
keywords: [accounts, groups, uid, ssh keys, password]
screens: [backups/whole/accounts]
---
# 7. Accounts and groups

Qatlas Host matches accounts by their name. A missing one comes with its password, groups and shell, and with its old number where that is free. root and the administrator of the first setup stay as they are.

Old SSH keys are not ticked: whoever holds one could log in. Tick them only when you know whose they are.

Qatlas Host keeps which old number belongs to which new one, so the files of the next step get the right owner. Same on the command line: `sudo qhost backup restore-accounts`.
