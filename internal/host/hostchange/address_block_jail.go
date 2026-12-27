package hostchange

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// The block through fail2ban has a jail of its own. The jails that are there watch single ports, make each further ban
// longer and forget a ban that is longer than their own time when fail2ban starts.
//
// fail2ban takes no time with a ban by hand: it uses the ban time of the jail, and a later change of that time moves every
// such ban. Its database keeps the time each ban began with, and a jail that starts takes the bans from there, each with
// its own time. So a block sets the ban time, bans, and restarts the jail, which also sets every rule of the jail again.

// BlockJail is the jail of qhost for the addresses that an administrator blocks.
const BlockJail = "qhost-block"

const (
	blockActionPath = "/etc/fail2ban/action.d/" + BlockJail + ".conf"
	blockJailPath   = "/etc/fail2ban/jail.d/" + BlockJail + ".local"
)

//go:embed address_block_jail.conf
var blockActionContent string

//go:embed address_block_jail.local
var blockJailContent string

// jailFile is a file of the jail with the step that writes it.
type jailFile struct {
	path, content string
	write         Command
}

// jailFiles are the files of the jail, the one that names the other last, so that a change that stops in between leaves
// nothing that fail2ban reads.
func (h AddressHost) jailFiles() (files []jailFile, redact [][]byte, err error) {
	for _, f := range [][2]string{{blockActionPath, blockActionContent}, {blockJailPath, blockJailContent}} {
		input, err := json.Marshal(writeInput{Content: []byte(f[1])})
		if err != nil {
			return nil, nil, err
		}
		path := h.Root + f[0]
		files = append(files, jailFile{path, f[1], Command{Argv: []string{stepFileWrite, path}, Builtin: true, Secret: input, SecretLabel: contentLabel}})
		redact = append(redact, []byte(f[1]))
	}
	return files, redact, nil
}

// restartJail also loads a jail that is not there yet, and touches no other one.
func restartJail() Command {
	return Command{Argv: []string{"fail2ban-client", "reload", "--restart", "--if-exists", BlockJail}}
}

func jailSet(args ...string) Command {
	return Command{Argv: append([]string{"fail2ban-client", "set", BlockJail}, args...)}
}

// banFor are the commands that ban the address in the jail for a time that holds.
func banFor(addr string, long time.Duration) []Command {
	return []Command{jailSet("bantime", strconv.FormatInt(int64(long/time.Second), 10)), jailSet("banip", addr), restartJail()}
}

// jailCommands are the commands of a block: they write files, load the jail if they do or load is set, and ban. fail2ban
// keeps the time of a ban that is there in its database, so an earlier one goes first; without one unbanip does nothing.
func jailCommands(addr netip.Addr, long time.Duration, files []jailFile, load bool) []Command {
	var cmds []Command
	for _, f := range files {
		cmds = append(cmds, f.write)
	}
	if load || len(files) > 0 {
		cmds = append(cmds, restartJail())
	}
	return append(append(cmds, jailSet("unbanip", addr.String())), banFor(addr.String(), long)...)
}

// jailBan is a ban of the jail, its end in Unix seconds.
type jailBan struct {
	seconds, until int64
}

type blockJail struct {
	loaded bool
	bans   map[string]jailBan
}

const fail2banTime = "2006-01-02 15:04:05"

// readBlockJail reads the bans of the jail. It fails where fail2ban does not run; a jail that is not there has no bans.
func readBlockJail(ctx context.Context) (blockJail, error) {
	jail := blockJail{bans: map[string]jailBan{}}
	_, found, err := fail2banRead(ctx, "ping")
	switch {
	case !found:
		return jail, errors.New("fail2ban is not installed")
	case err != nil:
		return jail, errors.New("fail2ban is not running")
	}
	out, _, err := fail2banRead(ctx, "get", BlockJail, "banip", "--with-time")
	if err != nil {
		return jail, nil
	}
	jail.loaded = true
	for _, line := range strings.Split(out, "\n") {
		// "<address> <date> <time> + <seconds> = <date> <time>" in the local time of the host
		f := strings.Fields(line)
		if len(f) == 0 {
			continue
		}
		addr, err := netip.ParseAddr(f[0])
		if err != nil || len(f) != 8 {
			return jail, fmt.Errorf("fail2ban lists the bans of the jail %s in an unknown form", BlockJail)
		}
		seconds, err := strconv.ParseInt(f[4], 10, 64)
		until, terr := time.ParseInLocation(fail2banTime, f[6]+" "+f[7], time.Local)
		if err != nil || terr != nil {
			return jail, fmt.Errorf("fail2ban lists the bans of the jail %s in an unknown form", BlockJail)
		}
		jail.bans[addr.String()] = jailBan{seconds: seconds, until: until.Unix()}
	}
	return jail, nil
}

// fail2banBlocks says why fail2ban cannot hold a block, nil when it can.
func (h AddressHost) fail2banBlocks(ctx context.Context) error {
	if _, err := readBlockJail(ctx); err != nil {
		return err
	}
	if _, err := h.Env.Run(ctx, "nft", "list", "tables"); err != nil {
		return errors.New("fail2ban needs the program nft (package nftables) to block, which does not work here")
	}
	// Without a database fail2ban forgets every ban when it stops, long before its time.
	if out, _, err := fail2banRead(ctx, "get", "dbfile"); err != nil || !strings.Contains(out, "/") {
		return errors.New("fail2ban keeps no database (dbfile), so it would forget the block when it starts again")
	}
	return nil
}

func (h AddressHost) captureJail(ctx context.Context, addr netip.Addr, long time.Duration, state *blockState) ([]Command, error) {
	jail, err := readBlockJail(ctx)
	if err != nil {
		return nil, err
	}
	earlier, blocked := jail.bans[addr.String()]
	left := time.Unix(earlier.until, 0).Sub(h.Env.Now())
	switch {
	case blocked && left > long-minBlockTime:
		return nil, alreadyBlocked("fail2ban", addr, left)
	case blocked:
		state.Before = earlier.until
	}
	files, _, err := h.jailFiles()
	if err != nil {
		return nil, err
	}
	var write []jailFile
	for _, f := range files {
		st, err := captureFile(f.path)
		if err != nil {
			return nil, err
		}
		if st.Existed && string(st.Content) == f.content {
			continue
		}
		// Kept without a deadline too: only a process that ends in between needs it, and an undo then.
		st.Writes = []byte(f.content)
		state.Files, write = append(state.Files, st), append(write, f)
	}
	return jailCommands(addr, long, write, !jail.loaded), nil
}

// sealJail records the end of the block, if it stands. The jail sets its bans a moment after it started.
func (h AddressHost) sealJail(ctx context.Context, state *blockState) error {
	return h.settle(ctx, func() error {
		jail, err := readBlockJail(ctx)
		if err != nil || !jail.loaded {
			return nil // a failed change, which the take-back sorts out
		}
		if b, ok := jail.bans[state.Address]; ok && b.seconds == state.Seconds && !sameEnd(b.until, state.Before) {
			state.Until = b.until
			return nil
		}
		return errNotBlocked
	}, errNotBlocked)
}

var errNotBlocked = errors.New("fail2ban does not hold the block after the change")

// settle repeats try until it succeeds or its error is not the one to wait out, at most for h.Settle. A last failure with
// that error is none: the check after the change tells it.
func (h AddressHost) settle(ctx context.Context, try func() error, wait error) error {
	deadline := time.Now().Add(h.Settle)
	for {
		err := try()
		if !errors.Is(err, wait) {
			return err
		}
		if !time.Now().Before(deadline) || ctx.Err() != nil {
			return nil
		}
		time.Sleep(200 * time.Millisecond)
	}
}

// checkJailBlock checks that fail2ban holds the block for its time and that the firewall has it, since fail2ban reports a
// ban also where its action failed.
func (h AddressHost) checkJailBlock(ctx context.Context, st blockState) error {
	if st.Until == 0 {
		return errNotBlocked
	}
	set := "addr4"
	if strings.Contains(st.Address, ":") {
		set = "addr6"
	}
	var last error
	err := h.settle(ctx, func() error {
		_, last = h.Env.Run(ctx, "nft", "get", "element", "inet", BlockJail, set, "{ "+st.Address+" }")
		if last != nil {
			return errNotBlocked
		}
		return nil
	}, errNotBlocked)
	return errors.Join(err, last)
}

// jailWayBack is what the take-back of a block finds in the jail.
type jailWayBack struct {
	// lift: the block of the change stands.
	lift bool
	// rest is the time the earlier block, which the change took the place of, still has and gets back; 0 for none.
	rest time.Duration
	// loaded says the jail is there, empty that it holds no block that stays.
	loaded, empty bool
}

func (h AddressHost) jailWayBack(ctx context.Context, st blockState) (jailWayBack, error) {
	jail, err := readBlockJail(ctx)
	if err != nil && st.Until != 0 {
		return jailWayBack{}, fmt.Errorf("%w, so the block of %s cannot be lifted; start it and repeat the undo", err, st.Address)
	}
	ban, blocked := jail.bans[st.Address]
	if blocked && st.Until != 0 && !sameEnd(ban.until, st.Until) {
		return jailWayBack{}, fmt.Errorf("the block of %s was changed since, so it is left as it is; undo the later change first or lift the block", st.Address)
	}
	back := jailWayBack{loaded: jail.loaded, lift: blocked && (st.Before == 0 || !sameEnd(ban.until, st.Before))}
	// Where the end of the block is not known, the change stopped and may have lifted the earlier one only.
	if back.lift || !blocked && st.Until == 0 {
		back.rest = max(time.Unix(st.Before, 0).Sub(h.Env.Now()).Truncate(time.Second), 0)
	}
	if back.lift {
		delete(jail.bans, st.Address)
	}
	back.empty = len(jail.bans) == 0 && back.rest == 0
	return back, nil
}

// inverseJailBlock lifts the block of the change, sets an earlier one again for the rest of its time, and takes the jail
// away with its files when the change set it up and it holds no other block.
func (h AddressHost) inverseJailBlock(ctx context.Context, st blockState) (Plan, error) {
	if err := h.checkJailFiles(st.Files); err != nil {
		return Plan{}, err
	}
	back, err := h.jailWayBack(ctx, st)
	if err != nil {
		return Plan{}, err
	}
	var cmds []Command
	text := "Take the change back:"
	if back.lift {
		cmds = append(cmds, jailSet("unbanip", st.Address))
		text += fmt.Sprintf(" lift the block of %s in fail2ban.", st.Address)
	}
	if back.rest > 0 {
		cmds = append(cmds, banFor(st.Address, back.rest)...)
		text += fmt.Sprintf(" The earlier block of the address holds again for the %s it had left.", back.rest)
	}
	if back.empty && !slices.ContainsFunc(st.Files, changedSince) {
		restore, err := restoreJail(st.Files, back.loaded)
		if err != nil {
			return Plan{}, err
		}
		if len(restore) > 0 {
			cmds = append(cmds, restore...)
			text += " The jail " + BlockJail + " and its files go back to how they were, since it holds no other block."
		}
	}
	if len(cmds) == 0 {
		return Plan{Sentence: fmt.Sprintf("The block of %s that the change made is over or was lifted, so there is nothing to take back.", st.Address)}, nil
	}
	return Plan{
		Sentence: text,
		Commands: cmds,
		Redact:   [][]byte{[]byte(blockActionContent), []byte(blockJailContent)},
		Check:    func(ctx context.Context) error { return checkJailLifted(ctx, st, back.lift) },
	}, nil
}

func (h AddressHost) checkJailFiles(files []fileState) error {
	for _, f := range files {
		if err := checkFileState(f); err != nil || f.Path != h.Root+blockActionPath && f.Path != h.Root+blockJailPath {
			return errors.New("the recorded files of the block are not usable")
		}
	}
	return nil
}

func checkJailLifted(ctx context.Context, st blockState, lifted bool) error {
	jail, err := readBlockJail(ctx)
	if err != nil || !lifted {
		return nil
	}
	if b, ok := jail.bans[st.Address]; ok && !sameEnd(b.until, st.Before) {
		return fmt.Errorf("fail2ban still blocks %s after the change", st.Address)
	}
	return nil
}

// changedSince reports whether somebody else wrote or removed the file after the change, so that it stays as it is.
func changedSince(f fileState) bool {
	now, err := resultOf(f.Path)
	return err != nil || f.Left || f.After != nil && now.Exists && now.SHA256 != f.After.SHA256 || f.Existed && !now.Exists
}

// restoreJail puts the files of the jail back and ends the jail, or loads the earlier one.
func restoreJail(files []fileState, loaded bool) ([]Command, error) {
	var cmds []Command
	created := false
	for _, f := range slices.Backward(files) {
		created = created || !f.Existed && strings.HasSuffix(f.Path, blockJailPath)
		if !f.Existed && f.After != nil && !f.After.Exists {
			continue
		}
		cmd, err := restoreCommand(f)
		if err != nil {
			return nil, err
		}
		if !f.Existed {
			cmd.SecretLabel = recordedStateLabel
		}
		cmds = append(cmds, cmd)
	}
	switch {
	case created && loaded:
		cmds = append(cmds, Command{Argv: []string{"fail2ban-client", "stop", BlockJail}})
	case len(cmds) > 0 && loaded:
		cmds = append(cmds, restartJail())
	}
	return cmds, nil
}

// jailBanLeft is the time a ban of the jail of qhost has left, 0 for another jail or without a ban.
func jailBanLeft(ctx context.Context, jail, address string) time.Duration {
	if jail != BlockJail {
		return 0
	}
	j, err := readBlockJail(ctx)
	if b, ok := j.bans[address]; err == nil && ok {
		return min(max(time.Until(time.Unix(b.until, 0)), 0), recipe.MaxBanTime)
	}
	return 0
}
