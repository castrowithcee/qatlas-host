package cli

// sourceShortHelp is the short form of every source command.
var sourceShortHelp = map[string]string{
	"source": `The source commands work on the stack folders of the host.

- list, changes and log need no sudo for an administrator in the group qhost.
- inspect, add, move, compare, remote, remove, diff, show, discard, abort, rollout, resolve, commit-merge, follow-remote and merge-remote need sudo.
- See 'qhost help sources'.

Example:
  qhost source list`,

	"source inspect": `inspect tells which case applies to a folder (clone, empty, adopt-clone, local, files or reject), shows its permissions, files, stacks and container conflicts, and changes nothing.

- A rejection is a complete answer and exits 0; read the case.
- As root it also shows the effect: pass it to 'source add --expect-effect' to apply exactly what was shown.
- --include <path> plans a file of a folder of files into the first commit; --engine inspects for another Docker engine.
- Run it with sudo.

Example:
  sudo qhost source inspect /opt/stacks/shop --url git@example.com:acme/shop.git`,

	"source add": `add inspects a folder like 'source inspect', shows the case and the changes it would make, and applies them only after you confirm: at a terminal by answering, without one with --yes.

- A missing or empty folder is cloned from --url, or without --url created as an empty stack folder without a remote; a clone is taken over, a repository without a remote is bound locally, a folder of files gets a first commit of the files its stacks refer to.
- Files left out go into a block of the .gitignore; --include <path> chooses an unclear file in advance.
- --expect-effect applies exactly the effect that 'source inspect' showed; --engine names the Docker engine.
- --stopped keeps the stacks of the folder stopped, so that on a fresh host none starts before 'qhost backup restore-stack' brought its data; 'qhost stack deploy' starts one without.
- Run it with sudo. --yes never confirms a host key.

Examples:
  sudo qhost source add /opt/stacks --url git@example.com:acme/stacks.git
  sudo qhost source add /opt/stacks`,

	"source list": `list shows every bound stack folder: path, id, kind, repository address, head commit, last poll, poll error and engine. It changes nothing.

- Root and administrators in the group qhost may read; run it without sudo.
- With several deploy services it asks all of them and names one that cannot be asked.

Example:
  qhost source list`,

	"source remove": `remove releases the binding of a folder and drops the engine state of the source.

- No file is deleted or changed and no container is stopped; the folder can be bound again with 'source add'.
- It asks first, or needs --yes without a terminal. A source with an active run is refused.
- Run it with sudo.

Example:
  sudo qhost source remove opt-stacks`,

	"source move": `move shows what moving the project in <folder> into the source <source> would do, and does it after you confirm.

- Several folders move one after the other into the same source after one question; a project that fails is taken back and the next one follows, and a way back that does not finish stops the rest.
- Without --yes and without a terminal it is the preview only and changes nothing.
- The preview shows the target folder, the files a commit takes, the check of the stack and the blocks and warnings with cause and fix. Blocks stop the move.
- The folder is renamed into the source; data is never copied or deleted. --include <path> takes a file into the commit.
- Steps: down, rename, permissions, commit, deploy. If one fails, everything is taken back.
- Run it with sudo.

Example:
  sudo qhost source move /home/alice/shop --into /opt/stacks`,

	"source changes": `changes lists the files of a stack folder that differ from the last commit, with kind and stack. Without a folder it lists all stack folders, grouped by stack.

- Without a folder each group is ready to commit or names the reason: a conflict, an active run, a stack that does not load, or a file that cannot be committed.
- A change in a stack keeps that stack out of a run until it is committed or discarded.
- Root and administrators in the group qhost may read; run it without sudo.
- --output json gives the list as data.

Examples:
  qhost source changes
  qhost source changes opt-stacks`,

	"source diff": `diff shows what one file of a stack folder changed against the last commit as a unified diff.

- Only root may ask for it, because it holds file contents: run it with sudo.
- The text is cut after 256 KiB; truncated says so.

Example:
  sudo qhost source diff opt-stacks shop/compose.yaml`,

	"source discard": `discard takes the changes at the named files back: a modified or deleted file is restored, a new file is removed.

- The edit is gone afterwards. It asks first (default no); without a terminal it needs --yes, with --agent always.
- Each file must be one 'source changes' lists. A stack with an active run is refused.
- Run it with sudo.

Example:
  sudo qhost source discard opt-stacks shop/compose.yaml`,

	"source abort": `abort takes a stack folder back to its state before a merge, rebase, cherry-pick, revert or apply left open in it by hand.

- It shows the operation and the unmerged paths first, and asks (default no); without a terminal it needs --yes, with --agent always.
- A resolution made by hand in those paths is lost. Files that are not versioned stay untouched. After a conflicting stash pop only the unmerged paths are restored, and the stash stays.
- A stack with an active run is refused. Run it with sudo.

Example:
  sudo qhost source abort opt-stacks`,

	"source resolve": `resolve settles one unmerged file of a merge left open in a stack folder.

- --take mine takes the file of the checked-out branch, theirs the file of the merged branch, working the file as it stands in the folder; working is refused while conflict markers are left in it.
- mine and theirs replace the file in the folder. It binds to the head and merge head that 'source changes' shows; when the merge changed, nothing is resolved.
- It asks (default no); without a terminal it needs --yes, with --agent always. A rebase or cherry-pick can only be aborted. Run it with sudo.

Example:
  sudo qhost source resolve opt-stacks shop/.env --take mine

Then, with every file resolved: sudo qhost source commit-merge opt-stacks --head <commit> --merge-head <commit>`,

	"source commit-merge": `commit-merge commits a merge whose files are all resolved, with two parents, and pushes it when the source has a remote.

- --head and --merge-head are the commit ids that 'source changes' shows for the open merge; when either changed, nothing is committed.
- Secret-like files stop it, the push is a plain fast-forward, and every stack of the folder must load and have no active run. There is no undo after the push; before it, 'source abort' takes the folder back.
- It asks (default no); without a terminal it needs --yes, with --agent always. Run it with sudo.

Example:
  sudo qhost source commit-merge opt-stacks --head <commit> --merge-head <commit>`,

	"source commit": `commit makes one commit of exactly the named files and pushes it when the source has a remote.

- --head is the full commit id that 'source changes' was read at; when the branch moved, nothing is committed.
- Secret-like files stop the commit. A stack with an active run is refused.
- --force commits although a stack of the files does not load (root only, logged); new files other than compose, .env and settings files stay refused.
- Afterwards the normal run starts at once. Run it with sudo.

Example:
  sudo qhost source commit opt-stacks shop/compose.yaml --head <commit>`,

	"source rollout": `rollout commits the chosen groups of changes one after the other, each as one commit that is pushed, and waits for the run of each stack before the next group.

- Name a group as <folder>:<stack>[@<state>]; the state is the one 'source changes' shows, and a group that changed since is not started. <folder>: means the files of no stack.
- A group that fails is rolled back as always and the next goes on; a refused push stops the later groups of its folder.
- The result per group is succeeded, rolled back, failed, not ready, committed, no run, unknown, interrupted or not started, with the reason; the exit code is 1 unless all succeeded.
- --progress json writes one JSON line per change to standard error. It asks first (default no); without a terminal it needs --yes, with --agent always.
- Run it with sudo, which asks once.

Example:
  sudo qhost source rollout opt-stacks:shop opt-stacks:db --yes`,

	"source follow-remote": `follow-remote lets a stack folder whose working copy has commits the remote branch lacks follow the remote again.

- Without --head and --remote it only shows the local commits it would leave and the stacks the poll deploys again.
- With both, the local commits are kept under a ref of their own and the branch moves with 'git reset --keep'.
- --undo <ref> --head <commit> moves the branch back while it is still at the remote commit. Run it with sudo.

Example:
  sudo qhost source follow-remote opt-stacks --head <commit> --remote <commit>`,

	"source merge-remote": `merge-remote lets a stack folder whose working copy has commits the remote branch lacks keep them and publish them.

- Without --head and --remote it only shows the local commits it keeps and the stacks the poll deploys again.
- With both, the remote is merged in without touching the working copy (git 2.38 or later), every unpublished commit is scanned for secrets, the merge is pushed as a fast-forward and the branch moves to it.
- A conflict names the files and changes nothing: resolve each by hand. There is no undo once it is pushed. Run it with sudo.

Example:
  sudo qhost source merge-remote opt-stacks --head <commit> --remote <commit>`,

	"source log": `log lists the latest commits of a stack folder, newest first, with author, subject and changed paths.

- --limit sets the number of commits (default 20, at most 200).
- Root and administrators in the group qhost may read; run it without sudo.

Example:
  qhost source log opt-stacks --limit 5`,

	"source show": `show prints what one commit of a stack folder changed against its first parent as a unified diff.

- <commit> is an id of at least 7 hexadecimal digits that 'source log' lists.
- Only root may ask for it: run it with sudo.

Example:
  sudo qhost source show opt-stacks 1a2b3c4`,

	"source remote": `remote compares the history of a local source with the repository at the address and, after you confirm, makes it a remote source.

- The state is empty, equal or different; the host never overwrites the remote.
- Secret-like files in the commits to push stop the command.
- --expect-state and --expect-commit apply exactly the comparison that 'source compare' showed.
- Run it with sudo.

Example:
  sudo qhost source remote opt-stacks git@example.com:acme/stacks.git`,

	"source compare": `compare shows how the history of the repository at the address relates to a folder and changes nothing in it.

- It shows the state, the branch and commit of the remote and secret-like files a push would publish.
- The host key is confirmed at a terminal or with --fingerprint, and then pinned.
- Run it with sudo.

Example:
  sudo qhost source compare /opt/stacks git@example.com:acme/stacks.git`,

	"source secure": `secure makes the .git of a stack folder of the system engine one that only root can change.

- It shows what it changes and asks first, or needs --yes without a terminal.
- Any other .git gives the folder the finding git-unsafe and stops fetch and run.
- A rootless engine is refused. Run it with sudo.

Example:
  sudo qhost source secure /opt/stacks`,
}
