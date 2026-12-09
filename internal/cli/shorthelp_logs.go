package cli

// logsShortHelp is the short form of the command that reads the system log of the host.
var logsShortHelp = map[string]string{
	"logs": `logs reads the system log (the journal) of the host and changes nothing.

- Without --full it shows a summary of the errors and warnings of the last 24 hours: per service the counts, the first and the last time and an example message. Known patterns, such as memory that ran out, a full disk, a failed service or a crashed program, are explained in plain words.
- --full shows the entries newest first, page by page. --service, --level (error, warning, notice, info, debug) and --text narrow them, --page and --page-size choose the page.
- --since and --until take a duration back from now (2h) or an RFC 3339 time.
- It needs root and reads the journal itself, never through the host service. Without sudo it reads nothing and says so.
- At most the newest 5000 entries are read; the text says when more exist.

Example:
  sudo qhost logs --full --service sshd --level warning`,
}
