package control

// The commands that set a stack back to the versions before an update run. ReturnCheckCommand changes
// nothing: it refuses as ReturnRunCommand would and tells which versions the return sets. ReturnRunCommand
// runs the return as a secured run and, after a success, pins the stack. ReturnCheckCommand reads only image
// versions of the .env, so it needs no right to change; ReturnRunCommand does.
const (
	ReturnCheckCommand = "return.check"
	ReturnRunCommand   = "return.run"
)

// The data choices of ReturnArgs.
const (
	ReturnRestoreData = "restore"
	ReturnKeepData    = "keep"
)

// ReturnArgs are the arguments of ReturnCheckCommand and ReturnRunCommand. Run is the id of a successful update
// run of the stack; Data is ReturnRestoreData, which restores the backup that update made, or ReturnKeepData.
type ReturnArgs struct {
	Stack string `json:"stack"`
	Run   string `json:"run"`
	Data  string `json:"data"`
}

// ReturnStepInfo is one version variable a return sets, from the value the stack has to the one it gets.
type ReturnStepInfo struct {
	Variable string `json:"variable"`
	From     string `json:"from"`
	To       string `json:"to"`
}

// ReturnCheckResult answers ReturnCheckCommand. Backup is the backup a restore puts back, empty with
// ReturnKeepData.
type ReturnCheckResult struct {
	Stack  string           `json:"stack"`
	Run    string           `json:"run"`
	Data   string           `json:"data"`
	Backup string           `json:"backup,omitempty"`
	Steps  []ReturnStepInfo `json:"steps"`
	// Head is the commit the stack's working copy was at when the check ran; the check answers it, a return does not.
	Head string `json:"head,omitempty"`
}

// ReturnRunResult answers ReturnRunCommand for a return that was started. ReturnRun is the id of the
// return's own run; Result is a run result and Commit the pushed commit, or the deployed one when the return
// failed before its push. A succeeded return leaves the stack pinned.
type ReturnRunResult struct {
	ReturnCheckResult
	ReturnRun string `json:"return_run"`
	Commit    string `json:"commit,omitempty"`
	Result    string `json:"result"`
	Error     string `json:"error,omitempty"`
	Notice    string `json:"notice,omitempty"`
}
