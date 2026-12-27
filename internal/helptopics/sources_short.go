package helptopics

// sourcesShort is the short form of the sources topic: the complete text is sourcesTopic, shown in the manpage and
// with --agent.
const sourcesShort = `A host can deploy from several stack folders, each a source with its own clone, engine state, poll and deploy key.

- A source is a folder with stacks. Its id comes from its path and never changes: /opt/stacks becomes opt-stacks. Commands that name a source take the id or the absolute path.
- qhost source inspect <path> classifies a folder and changes nothing. qhost source add <path> takes it over after you confirm: clone, adopt-clone, local or files, or it rejects the folder with the reason.
- qhost source move <folder>... --into <source> shows what moving projects into a source would do, including the check of their stacks, and does it after you confirm, several folders one after the other. If a step fails, everything is taken back and the next project follows.
- qhost source changes, diff, discard, commit and rollout show, take back or commit uncommitted changes of a stack folder; abort ends a merge or rebase left open in it, and resolve and commit-merge settle a merge file by file and commit it; log and show read its history.
- Every remote source has its own deploy key, and stack names are unique across all sources.
- New stacks over max-stacks or max-new do not start until a person decides: qhost stack held, admit and limits set.

Examples:
- sudo qhost source inspect /opt/stacks/shop
- sudo qhost source move /home/alice/shop --into /opt/stacks

The complete text is in the manual: man qhost.`
