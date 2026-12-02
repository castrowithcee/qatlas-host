---
title: Result of a sudo run
order: 6
keywords: [sudo, result, journal, undo, refused, restored, failed, check]
screens: [title:title.hostresult]
---
# Result of a sudo run

This dialog reports what a command run with sudo did: Done, Not changed, Failed with the previous state restored, or Failed. Further lines give the reason, the check, an audit warning or the note that this session needs a restart of the interface to get the group qhost.

- {no} and {enter} close the dialog. The lists behind it are read again.

Done names the journal entry, and System > Changes takes it back. A change that cannot be undone says so instead.

When the run gave no usable answer, the dialog says why: sudo is missing, the password prompt was cancelled or denied, the command ended with an exit code, or its answer could not be read. A cancelled prompt means nothing was changed.

Not changed means a rule of the host refused it. After Failed, check what ran before you try again.

Details: `qhost help host-tui`
