---
title: Import a stack
order: 17
keywords: [import, move, another host, archive, passphrase, preview, deploy service]
screens: ["title:title.stackimport", "title:title.stackimportplan"]
---
# Import a stack

{stackimport} sets up a stack from the encrypted archive that the export of a stack wrote on another host. It works on an empty page too, and the stack gets a new stack folder of its own.

1. In the form, give the file: the absolute path of the archive, which ends in .tar.age. Give its passphrase, which is not shown. Name the new folder, or leave it empty for /srv/ and the name of the stack. The folder must not exist: the import makes it.
2. {save} reads and checks the whole archive. This can take a while for a large one, and the form says so. A wrong passphrase, a damaged file or a file you may not read stays in the form, and nothing is changed.
3. The preview opens as a page of its own. First comes what stands against the import. Then comes what the stack may do on this host, in the warning colour and marked with ! or !!: privileged services, the socket of the container engine, folders of this host that a container mounts, devices and commands in the settings. Anyone can make an archive, so read every line. Below follow the images, the data, the dumps, notes of the export, what could not be checked, and the routes and ports of the old host, which the import does not set up. {up} and {down} scroll.
4. If something stands against the import, the page only says what to do, and {no} closes it. Otherwise {yes} asks the question with the exact command, and {yes} again runs it with sudo.

Without a deploy service the question says so, and the import sets it up first and turns the area Deployment on. If a step of the import fails, it takes back everything it made. The archive and the old host never change.

Details: `man qhost-stack-import`.
