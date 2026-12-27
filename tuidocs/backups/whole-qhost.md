---
title: "10. Qatlas Host with its vault"
order: 30
keywords: [qhost, vault, passphrase, recovery key, host service]
screens: [backups/whole/qhost, title:title.gdvault]
---
# 10. Qatlas Host with its vault

Brings channels, credentials, schedule and settings of Qatlas Host back. With the vault ticked, a form asks for its old passphrase or its recovery key. A wrong one changes nothing: try again.

The host service stops for a moment and starts with the old state. Qatlas Host waits for it and connects again on its own. If anything fails, the state before the step is put back.

Backup targets of this server stay. Permissions for agents never come back, you grant them anew. Same on the command line: `sudo qhost backup restore-qhost`.
