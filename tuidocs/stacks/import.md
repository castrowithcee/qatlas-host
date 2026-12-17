---
title: Import a stack
order: 17
keywords: [import, move, another host, archive, passphrase, preview, deploy service]
screens: ["title:title.stackimport", "title:title.stackimportplan"]
---
# Import a stack

{stackimport} sets up a stack from the encrypted archive that the export of a stack wrote on another host. It works on an empty page too. The stack gets a new stack folder of its own, or goes into a source that exists on this host.

1. In the form, give the file: the absolute path of the archive, which ends in .tar.age. Give its passphrase, which is not shown. Where the stack goes: with a source on this host, the form offers a new stack folder of its own first, then each source of the system engine. For a stack folder of its own, name the new folder, or leave it empty for /srv/ and the name of the stack. The folder must not exist: the import makes it. With a source chosen, leave the folder empty: the stack becomes the folder named like it in the source, in one commit that is pushed when the source has a remote.
2. {save} reads and checks the whole archive. This can take a while for a large one, and the form says so. A wrong passphrase, a damaged file or a file you may not read stays in the form, and nothing is changed.
3. The preview opens as a page of its own. First comes what stands against the import. Then comes what the stack may do on this host, in the warning colour and marked with ! or !!: privileged services, the socket of the container engine, folders of this host that a container mounts, devices and commands in the settings. Anyone can make an archive, so read every line. The preview names the source and says whether the commit is pushed, and it lists what is worth knowing of the source. Below follow the images, the data, the dumps, notes of the export, what could not be checked, and the routes and ports of the old host. For each it says whether the import sets it up, whether it is there already, a conflict, such as a domain that has another route, or cannot be set up, for example without a reverse proxy, with what to do and the command. For a certificate that needs it, it says where the DNS record of the domain points: qhost sets no DNS records, and the certificate succeeds only once the record points to this host. {up} and {down} scroll.
4. If something stands against the import, the page only says what to do, and {no} closes it. Otherwise {yes} asks the question with the exact command, and {yes} again runs it with sudo.

Without a deploy service the question says so, and the import sets it up first and turns the area Deployment on. An import into a source needs the service: without it the preview says so, and no question is asked. A source that has a settings file for the stack, a folder of its name, a root stack, a .env with secrets while it has a remote, or ignore rules that cover the folder blocks the import, as does a port of the stack that is taken on this host, and the page names it and what to do. If a step of the import fails, it takes back everything it made, in a source with a commit that reverts the first. Once the stack runs, the import adds the routes and opens the ports. One that fails does not take the import back: the output names it with the command. The archive and the old host never change.

Details: `man qhost-stack-import`.
