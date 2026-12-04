package control

// RepoRekeyCommand replaces the pinned host key of the server of a bound repository by the one it presents now.
const RepoRekeyCommand = "repo.rekey"

// RepoRekeyArgs are the arguments of RepoRekeyCommand. URL must be the address of a bound source. From is the
// fingerprint pinned now and To the one the server presents; both are checked again against the file and the
// server before anything is replaced.
type RepoRekeyArgs struct {
	URL  string `json:"url"`
	From string `json:"from"`
	To   string `json:"to"`
}

// RepoRekeyResult answers RepoRekeyCommand. Backup is the file that kept the old known_hosts.
type RepoRekeyResult struct {
	Host   string `json:"host"`
	Port   string `json:"port"`
	From   string `json:"from"`
	To     string `json:"to"`
	Backup string `json:"backup"`
}
