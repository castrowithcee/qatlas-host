---
title: Add a stack folder
order: 2
keywords: [add, folder, inspect, git, engine, host key]
screens: [title:title.folderadd]
---
# Add a stack folder

The form asks for the absolute path of a folder and only inspects it. What the inspection finds decides the questions that follow, and nothing changes before the last one.

Keys of the form:

- {save} inspects the folder. {back} discards the form, after a question.
- {next} and {prev} move between the fields.
- With a second engine the form Engine comes first. {left} and {right} step through the engines, {enter} opens the list, and {save} takes the choice.

Keys of a question:

- {yes} makes the changes listed below. The last question shows the command it runs, and without root it asks for the sudo password first.
- {no} cancels. {enter} takes the marked answer, which is cancel.
- {withremote} takes a folder of files in together with a remote, and asks for its address. For a missing or empty folder it clones a repository instead and asks for its address.
- {choose} picks unclear files, and files no stack refers to, for the first commit.
- {up} and {down} scroll the question.

Compare the fingerprint of the host key with the git platform before {yes}.
Without a deploy key for the folder the key view opens instead, and nothing is added.
A missing or empty folder offers two ways: {yes} creates it as an empty stack folder without a remote, and {withremote} clones a repository into it. Give an empty stack folder a remote later on its row.
A folder that cannot be taken over only says why. Close it with {no}.

Details: `qhost help sources`, `man qhost-source-add`.
