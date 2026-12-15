package assess

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"slices"
	"strings"
	"sync"

	"github.com/castrowithcee/qatlas-host/internal/host/hostchange"
	"github.com/castrowithcee/qatlas-host/internal/host/hostfirewall"
	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
	"github.com/castrowithcee/qatlas-host/internal/software/recipes"
)

// Where a ban tool becomes a burden on the host: it sets every active ban again, one by one, when it starts, and it
// searches its database at every new ban. With the settings qhost offers, neither is reached in normal use.
const (
	manyBans      = 2000
	largeDatabase = 256 << 20
)

// banTool is a tool that bans addresses, with what tells how its bans grow: config is a file that only qhost writes
// and growing the text that the file growsIn holds once the settings of the recipe name the growth of the bans, on or
// off: a host set up by an older version has config without it.
type banTool struct {
	unit, title, database    string
	config, growsIn, growing string
}

// banTools are the tools that ban addresses after failed logins, under the names of their recipes.
var banTools = []banTool{
	{unit: recipes.Fail2banRecipeName, title: "fail2ban", database: "var/lib/fail2ban/fail2ban.sqlite3",
		config: "etc/fail2ban/jail.d/qhost.local", growsIn: "etc/fail2ban/jail.d/qhost.local", growing: "bantime.increment"},
	{unit: recipes.CrowdSecRecipeName, title: "CrowdSec", database: "var/lib/crowdsec/data/crowdsec.db",
		config: "etc/crowdsec/config.yaml.local", growsIn: strings.TrimPrefix(recipes.CrowdSecProfilesPath, "/"), growing: "qhost_ip_remediation"},
}

// onceBans lets several checks use the number of bans with one read.
func onceBans(ctx context.Context, e Env) Env {
	if read := e.Bans; read != nil {
		once := sync.OnceValues(func() (int, error) { return read(ctx) })
		e.Bans = func(context.Context) (int, error) { return once() }
	}
	return e
}

// checkBanGrowth looks at the tools that run: whether an address that comes back is banned longer, and whether the
// bans or the database of a tool grow beyond what it handles well.
func checkBanGrowth(ctx context.Context, e Env) result {
	const id = "ban-growth"
	var f []Finding
	running := false
	for _, t := range banTools {
		if !hostfirewall.ServiceActive(ctx, e.Host, t.unit) {
			continue
		}
		running = true
		if fixedBans(e.fsys(), t) {
			f = append(f, Finding{ID: "bans.fixed:" + t.unit, Subject: t.title + " bans repeat attackers no longer than others", Urgency: Note,
				Why: "An address that attacks again after its ban is banned for the same short time again. Save the settings of the tool under Software to ban it longer each time.",
				Fix: growthFix(e.fsys(), t.unit)})
		}
		// A database that cannot be seen says nothing; it is no finding.
		if st, err := fs.Stat(e.fsys(), t.database); err == nil && st.Size() > largeDatabase {
			f = append(f, Finding{ID: "bans.database:" + t.unit, Subject: "the database of " + t.title + " is large", Urgency: Note,
				Why: "The database is larger than 256 MB, so the tool slows down and fills the disk. Let it remember blocks for a shorter time in its settings under Software."})
		}
	}
	if !running {
		return notSetUp(id, "no ban tool runs")
	}
	if e.Bans != nil {
		if n, err := e.Bans(ctx); err == nil && n >= manyBans {
			f = append(f, Finding{ID: "bans.many", Subject: "very many addresses are banned", Urgency: Note,
				Why: "At least 2000 addresses are banned at once. The tool sets each of them again when it starts, which can take minutes. A shorter longest block in its settings under Software keeps the number down."})
		}
	}
	return found(id, f...)
}

// fixedBans says the files of qhost for the tool are from a version without the growth of the bans.
func fixedBans(fsys fs.FS, t banTool) bool {
	if _, err := fs.Stat(fsys, t.config); err != nil {
		return false
	}
	data, err := fs.ReadFile(fsys, t.growsIn)
	return errors.Is(err, fs.ErrNotExist) || (err == nil && !bytes.Contains(data, []byte(t.growing)))
}

// growthFix saves the settings of the recipe as they are stored, which adds the growth with its defaults. Without a
// readable state, or with stored settings that the defaults do not go with, there is none: a person has to choose.
func growthFix(fsys fs.FS, name string) *Fix {
	data, err := fs.ReadFile(fsys, strings.TrimPrefix(recipe.StatePath, "/"))
	if err != nil {
		return nil
	}
	st, err := recipe.ParseState(data)
	if err != nil {
		return nil
	}
	entry, led := st.Recipes[name]
	rec, ok := recipes.Default().Get(name)
	if !led || !ok {
		return nil
	}
	if _, err := rec.Check(entry.Settings); err != nil {
		return nil
	}
	args := []string{name}
	for _, k := range slices.Sorted(maps.Keys(entry.Settings)) {
		args = append(args, fmt.Sprintf("%s=%s", k, entry.Settings[k]))
	}
	return &Fix{Action: hostchange.ActionRecipeConfigure, Args: args}
}
