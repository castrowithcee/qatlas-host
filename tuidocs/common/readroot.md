---
title: Read as root
order: 4
keywords: [sudo, root, read, password]
screens: [title:title.readroot]
---
# Read as root

Only root may read the file, folder or service log named in the question. The question shows the exact command that would read it, because the interface never runs a command you have not seen.

- {yes} runs the command. sudo asks for your password on the terminal itself, the interface never sees it.
- {no} cancels and nothing is read.

Reading changes nothing on the host. A folder read this way is not read again after a change, because that would ask for the password a second time. Read it again with {reload}.
