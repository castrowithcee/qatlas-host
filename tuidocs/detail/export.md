---
title: Export a stack
order: 16
keywords: [export, move, another host, archive, passphrase, encrypted, scp]
screens: ["title:title.stackexport", "title:title.stackexportkey"]
---
# Export a stack

{stackexport} writes the stack into one new encrypted file, to move it to another host. It works for a stack of the system engine and of a rootless engine. The archive of a rootless stack names the range of the user and group IDs of its engine and goes only into a rootless engine of the other host, where every owner gets the number it has there. A file of another account in the stack folder or a volume refuses the export with its name before anything stops. The file holds the stack folder with its secrets, its data, its volumes and a fresh dump of its databases.

1. In the first form, give the file: an absolute path of a new file that ends in .tar.age. Choose whether the stack stops while it is exported. Stopping is the default and keeps files and databases consistent; keeping it running does not.
2. {save} checks the file and the move check of the stack. If the stack cannot be exported, the form says why, and no passphrase is made. The move check ({movecheck}) shows what to do.
3. Otherwise Qatlas Host shows a passphrase once. Save it apart from the file, in a password manager or on paper: nobody can open the archive without it, and Qatlas Host keeps it nowhere. Type its last group to confirm that you saved it.
4. A question shows the exact command. {yes} runs it with sudo. {no} or {enter} cancels, and nothing is exported.

The export can take a while. A stopped stack stays stopped afterwards: start it again with `sudo qhost stack start <stack>`. If the export fails, the stack starts again when it ran before. The file is new, belongs to you with the mode 0600 and never replaces another file. Bring it to the other host yourself, for example with scp. Delete it by hand when you no longer need it.

Details: `man qhost-stack-export`.
