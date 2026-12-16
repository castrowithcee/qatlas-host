package cli

// profileSourceShortHelp is the short form of the commands about the Git repository profiles are taken from.
var profileSourceShortHelp = map[string]string{
	"profile source": `The profile source is one Git repository that profiles are taken from: with a remote over SSH, or a folder on this host.

- The host service reads it once an hour and on fetch. It only reads and never writes to it.
- A new state never has an effect by itself. status shows it, show prints a file or its difference to a layer, take gives a layer the file.
- set, remove, fetch, probe and take need sudo.

Example:
  sudo qhost profile source set /srv/profiles --confirm`,

	"profile source set": `set makes a Git repository the source of profiles and replaces the one before.

- An SSH address gets a deploy key of its own. Enter the public key that set prints on the Git platform with read access, then run fetch.
- The host key of the server is stored only after you confirm its fingerprint, at the terminal or with --fingerprint.
- A folder is read where it lies, as the user qhost, and only what is committed counts. qhost never changes it or its permissions.
- Without --confirm it shows what happens and changes nothing (exit code 2).

Example:
  sudo qhost profile source set /srv/profiles --confirm`,

	"profile source remove": `remove ends the profile source and deletes its deploy key and its copy on this host.

- A folder on this host and the profiles of the layers stay as they are.
- Without --confirm it shows what happens and changes nothing (exit code 2).

Example:
  sudo qhost profile source remove --confirm`,

	"profile source probe": `probe shows the host key that the Git server of an SSH address presents, and stores nothing.

- It prints the fingerprint, whether it is the one confirmed for the profile source, and the confirmed one when the server shows another.
- Compare the fingerprint with the Git platform before you pass it to --fingerprint of set.

Example:
  sudo qhost profile source probe ssh://git.example.test/team/profiles.git`,

	"profile source key": `key prints the public key of the profile source.

- Enter it on the Git platform as a deploy key of the repository, with read access only. The private part is never shown.

Example:
  qhost profile source key`,

	"profile source status": `status prints the source, its last state and the layers whose profile came from it.

- Each file shows whether it fits as a stored profile.
- Each layer shows the file, the commit it was taken at, and unchanged, new-state-available, removed-in-source or unknown.
- When the last attempt failed, the error and its time are there and the last good state stays.

Example:
  qhost profile source status`,

	"profile source fetch": `fetch reads the profile source now and prints the status.

- It only reads. No profile of a layer changes.
- Exit code 1 when the repository cannot be read; the last state stays.

Example:
  sudo qhost profile source fetch`,

	"profile source show": `show prints a file of the profile source as the last state has it.

- --layer prints the difference to the profile of that layer: - goes away, + is new.
- A file that does not fit as a stored profile is not printed.

Example:
  qhost profile source show hosts/web.yaml --layer role`,

	"profile source take": `take gives a layer a file of the profile source, exactly at the commit that was shown.

- Without --confirm it shows the difference, the commit and the commands, and changes nothing (exit code 2).
- --confirm needs --commit. A state that came in between is refused.
- The file and the commit are recorded next to the profile. sudo qhost host undo puts the old profile back.

Example:
  sudo qhost profile source take role hosts/web.yaml`,
}
