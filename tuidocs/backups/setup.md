---
title: Set up a backup target
order: 2
keywords: [backup target, set up, existing repository, lost host, key, confirm, last group, sftp, ssh key, password, s3, access key, rest server, restic init, borg]
screens: [title:title.bktarget, title:title.bkaccess, title:title.bkkey, title:title.bkattachkey]
---
# Set up a backup target

A target is set up in three forms. {save} goes on, {back} drops everything typed so far; nothing changes on the host before the last question.

1. **Name, kind, tool and repository.** The name has 1 to 32 lowercase letters, digits and dashes and starts with a letter. The kind says where the backups go: a folder on this host or an extra disk, an SFTP server with an SSH key or with a password, an S3 bucket or a restic REST server. The tool is restic or borg. restic reaches every kind. borg reaches only a folder and an SFTP server, and the SFTP server must have borg installed (`borg serve`); for S3 and a REST server the form refuses borg. The repository is a new one or one that exists, see below.
2. **Address and access.** The fields of the kind: the folder; server, port, user and folder of SFTP; endpoint, bucket and folder of S3; the address and an optional user of a REST server. Secret fields, the private key, a password and the access key of S3, are masked. An SFTP password needs the program sshpass on this host.
3. **Key.** Qatlas Host makes a new key of the backups and shows it here, once. Save it away from this host, in a password manager or on paper: without it nobody can read the backups once the host is lost. Type its last group, the characters after the last dash, and press {save}.

**An existing repository.** Choose it to reach backups that Qatlas Host made before, for example after a host was lost. In place of step 3 you type the key you saved when the repository was made; it is masked and never shown. Qatlas Host opens the repository with it and creates nothing. If the key does not fit or no repository is there, nothing is set up. Then the page Regular backup lists the snapshots of every host in the repository, to browse and restore. The regular backup stays as it is; switch it on there if this host is to save to the repository.

Several hosts may save to one repository, and the list then names the host of each snapshot. Each host removes and checks only its own. Let the hosts save at different times: while one removes old snapshots, the backup of another fails. Every such host needs a release of Qatlas Host that offers the existing repository, since an earlier one also removes snapshots of the others.

Then comes the question of the change with its exact commands. {yes} hands the terminal to `sudo qhost host apply`, which encrypts the key and the access with systemd-creds, creates the repository with `restic init` or `borg init` through the network of this host and adds the target to the list. If the creation of the repository fails, the encrypted files are removed again. A first SSH connection trusts the host key of the server.

Leaving a form or answering {no} drops the key; the next attempt makes a new one or asks for it again. Later the key shows again only with sudo, by {bkshowkey} on the list. The journal can undo the set-up; the repository at the target stays.
