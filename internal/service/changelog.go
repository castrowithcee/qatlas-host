package service

import (
	"context"
	"errors"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/changelog"
	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/credentials"
	"github.com/castrowithcee/qatlas-host/internal/engine"
	"github.com/castrowithcee/qatlas-host/internal/registry"
	"github.com/castrowithcee/qatlas-host/internal/stacks"
)

const (
	// githubCredential is the credential that holds the GitHub token alone.
	githubCredential = "github.com"
	// sourceLabel is the image label that names the source repository.
	sourceLabel = "org.opencontainers.image.source"
	// changelogCacheDir is the cache directory below the state directory.
	changelogCacheDir = "changelog-cache"
	// maxChangelogBytes bounds the release texts of one answer, well below control.MaxResponseBytes.
	maxChangelogBytes = 512 << 10
	// releaseOverhead is what a release costs in the answer besides its texts.
	releaseOverhead = 256
)

type changelogSource struct {
	store    *credentials.Store
	regOpts  registry.Options
	opts     changelog.Options
	cacheDir string
	regCred  func(string) (registry.Credential, error)
	waits    *askWaits
}

func newChangelogSource(store *credentials.Store, regOpts registry.Options, opts changelog.Options, cacheDir string) *changelogSource {
	opts.CacheDir = cacheDir
	return &changelogSource{store: store, regOpts: regOpts, opts: opts, cacheDir: cacheDir, regCred: registryCredentialFrom(store), waits: &askWaits{}}
}

// clean removes stale cache files. It runs at start and before changelogs are fetched.
func (c *changelogSource) clean() {
	changelog.CleanCache(c.cacheDir, changelog.CacheRetention, time.Now())
}

// token returns the stored GitHub token, or anonymous access when there is none or it cannot be read.
func (c *changelogSource) token() changelog.Token {
	value, err := c.store.Value(githubCredential)
	if err != nil {
		return ""
	}
	return changelog.Token(value)
}

// changelogBudget bounds the bytes of release texts across one answer.
type changelogBudget struct{ left int }

// forStack returns the release notes of every item of the stored detection that has an update. Any failure
// leaves the link or nothing for that item; this never fails a request.
func (c *changelogSource) forStack(ctx context.Context, st stacks.Stack, check engine.UpdateCheck, budget *changelogBudget, skipWait bool) []control.ChangelogInfo {
	return updateNotes(ctx, c.fetcher(st.Name, skipWait), st, check, budget)
}

// updateNotes is forStack with the fetcher of the answer, which may serve more than one list.
func updateNotes(ctx context.Context, f *changelogFetcher, st stacks.Stack, check engine.UpdateCheck, budget *changelogBudget) []control.ChangelogInfo {
	var out []control.ChangelogInfo
	done := map[string]bool{}
	for _, it := range check.Items {
		// The items of a variable shared by several images agree: fetch once.
		if it.Status != engine.UpdateAvailable || it.Selected == "" || done[it.Variable] {
			continue
		}
		done[it.Variable] = true
		info := f.info(ctx, st, it.Variable, it.Image, it.Current, it.Selected, budget)
		info.Kind = control.ChangelogKindUpdate
		out = append(out, info)
	}
	return out
}

// forTarget returns the release notes after the current version of img up to target, which may lie above the
// ceiling. Like forStack it never fails.
func (c *changelogSource) forTarget(ctx context.Context, st stacks.Stack, img stacks.ImageVar, target string, budget *changelogBudget, skipWait bool) control.ChangelogInfo {
	return c.fetcher(st.Name, skipWait).info(ctx, st, img.Var, img.Image, img.Value, target, budget)
}

// fetcher serves one stack. Without skipWait it asks GitHub only when the wait since the last query of the
// stack has passed; otherwise it serves what is stored.
func (c *changelogSource) fetcher(stack string, skipWait bool) *changelogFetcher {
	key := waitKey("changelog", stack)
	return &changelogFetcher{c: c, key: key, storedOnly: !skipWait && !c.waits.ready(key, changelogWait), labels: &labelReader{c: c, clients: map[string]*registry.Client{}}}
}

// changelogFetcher serves one answer: it shares label lookups and makes the GitHub client on first use.
type changelogFetcher struct {
	c          *changelogSource
	key        string
	storedOnly bool
	client     *changelog.Client
	labels     *labelReader
}

func (f *changelogFetcher) info(ctx context.Context, st stacks.Stack, variable, image, current, target string, budget *changelogBudget) control.ChangelogInfo {
	if f.client == nil {
		f.c.clean()
		opts := f.c.opts
		opts.Token = f.c.token()
		opts.StoredOnly = f.storedOnly
		f.client = changelog.New(opts)
	}
	var src changelog.Source
	if ref := ruleSource(st, variable); ref != "" {
		src = changelog.ParseSource(ref)
	} else {
		src = changelog.ParseSource(f.labels.source(ctx, image, target))
	}
	res := f.client.Changelogs(ctx, src, current, target)
	if res.Asked {
		f.c.waits.note(f.key)
	}
	info := control.ChangelogInfo{
		Variable: printable(variable), Current: printable(current), Target: printable(target),
		Link: printable(res.Link), Reason: string(res.Reason), Releases: []control.ChangelogRelease{}, Omitted: res.Omitted,
		Fetched: res.FetchedAt, Stale: res.Stale,
	}
	if src.GitHub {
		info.Source = printable(src.Repo.String())
	}
	for _, r := range res.Releases {
		excerpt := changelog.Excerpt(r.Body)
		cost := len(r.Body) + len(excerpt) + len(r.Name) + len(r.URL) + len(r.Version) + releaseOverhead
		if cost > budget.left {
			info.Omitted++
			continue
		}
		budget.left -= cost
		info.Releases = append(info.Releases, control.ChangelogRelease{
			Version: printable(r.Version), Name: printable(r.Name), Published: r.Published, URL: printable(r.URL), Body: r.Body, Excerpt: excerpt,
		})
	}
	if len(info.Releases) == 0 && info.Reason == "" {
		info.Reason = string(changelog.ReasonNoReleases)
	}
	return info
}

// labelReader reads the source label of images, one registry client per host and one lookup per image in an
// answer: the notes up to the ceiling and those up to the newest major version share it.
type labelReader struct {
	c       *changelogSource
	clients map[string]*registry.Client
	seen    map[string]string
}

// source returns the label value, or "" when the image has none or the lookup fails for any reason.
func (l *labelReader) source(ctx context.Context, image, tag string) string {
	key := image
	if v, ok := l.seen[key]; ok {
		return v
	}
	if l.seen == nil {
		l.seen = map[string]string{}
	}
	v := l.read(ctx, image, tag)
	l.seen[key] = v
	return v
}

func (l *labelReader) read(ctx context.Context, image, tag string) string {
	repo, err := registry.ParseRepo(image)
	if err != nil {
		return ""
	}
	cl, ok := l.clients[repo.Host]
	if !ok {
		cred, err := l.c.regCred(repo.Host)
		if err != nil && !errors.Is(err, credentials.ErrNotFound) {
			l.clients[repo.Host] = nil
			return ""
		}
		opts := l.c.regOpts
		opts.Credential = cred
		cl = registry.New(opts)
		l.clients[repo.Host] = cl
	}
	if cl == nil {
		return ""
	}
	labels, err := cl.Labels(ctx, repo, tag)
	if err != nil {
		return ""
	}
	return labels[sourceLabel]
}

// ruleSource is the repository the stack settings name for the variable; it beats the image label.
func ruleSource(st stacks.Stack, variable string) string {
	if st.Rules == nil {
		return ""
	}
	return st.Rules.Update.Changelog[variable]
}
