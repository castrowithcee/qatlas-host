package cli

// softwareShortHelp is the short form of the commands under 'software'.
var softwareShortHelp = map[string]string{
	"software": `A recipe installs and sets up one tool from fixed steps built into qhost: packages, files from a template, a service and a check. A recipe runs no script.

- list and show read the host live and change nothing; only root and the administrators of the group qhost may use them.
- install, configure, remove and take-over change the host as root. Each shows the sentence and the exact commands first and changes nothing without --confirm (exit code 2).
- A tool that is already there stays as it is until you take it over; remove deletes only the packages qhost installed.
- Every change is a journal entry that sudo qhost host undo takes back. A secret setting cannot be given on the command line yet. See 'qhost help software-recipes'.

Example:
  qhost software list`,
}
