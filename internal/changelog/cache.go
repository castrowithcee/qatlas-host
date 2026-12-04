package changelog

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/castrowithcee/qatlas-host/internal/formatnum"
)

const (
	// cacheVersion 3 holds lists that may be served up to CacheRetention after they were read. A program that
	// reads version 2 treats every list older than an hour as gone, so it must neither replace nor clean them.
	cacheVersion = 3
	// previousCacheVersion is read as an empty cache and replaced, never refused.
	previousCacheVersion = 2
	// CacheRetention is how long a stored release list stays on disk and may be served as stale.
	CacheRetention = 30 * 24 * time.Hour
	maxCacheBytes  = 32 << 20
	cacheSuffix    = ".json"
	tmpPrefix      = ".tmp-"
)

type cacheFile struct {
	Version   int       `json:"version"`
	Repo      string    `json:"repo"`
	FetchedAt time.Time `json:"fetched_at"`
	Releases  []Release `json:"releases"`
}

// cachePath is keyed by repository only. Owner names cannot contain "_", so the key is unambiguous.
func (c *Client) cachePath(repo Repo) string {
	return filepath.Join(c.opts.CacheDir, strings.ToLower(repo.Owner)+"_"+strings.ToLower(repo.Name)+cacheSuffix)
}

// readCache returns the cache of repo; an unreadable, corrupt or foreign file counts as no cache.
func (c *Client) readCache(repo Repo) (cacheFile, bool) {
	if c.opts.CacheDir == "" {
		return cacheFile{}, false
	}
	f, err := os.Open(c.cachePath(repo))
	if err != nil {
		return cacheFile{}, false
	}
	defer f.Close()
	var cf cacheFile
	if err := json.NewDecoder(io.LimitReader(f, maxCacheBytes)).Decode(&cf); err != nil {
		return cacheFile{}, false
	}
	if cf.Version != cacheVersion || !strings.EqualFold(cf.Repo, repo.String()) {
		return cacheFile{}, false
	}
	// The cache is local but not trusted more than the network.
	for i, r := range cf.Releases {
		cf.Releases[i] = cleanRelease(r)
	}
	return cf, true
}

// unreadableFormatError is the refusal for a file at path that exists with a format number this version does
// not read. Such a file is neither replaced nor removed.
func unreadableFormatError(path string) error {
	f, err := os.Open(path)
	if err != nil {
		return nil
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, maxCacheBytes))
	if err != nil {
		return nil
	}
	return formatnum.CheckJSON(path, "version", data, cacheVersion, previousCacheVersion)
}

func unreadableFormat(path string) bool { return unreadableFormatError(path) != nil }

// writeCache stores the cache atomically. A failure only costs the cache, so it is not reported.
func (c *Client) writeCache(repo Repo, cf cacheFile) {
	if c.opts.CacheDir == "" || unreadableFormat(c.cachePath(repo)) {
		return
	}
	data, err := json.Marshal(cf)
	if err != nil || os.MkdirAll(c.opts.CacheDir, 0o700) != nil {
		return
	}
	tmp, err := os.CreateTemp(c.opts.CacheDir, tmpPrefix+"*")
	if err != nil {
		return
	}
	ok := false
	defer func() {
		if !ok {
			tmp.Close()
			os.Remove(tmp.Name())
		}
	}()
	if tmp.Chmod(0o600) != nil {
		return
	}
	if _, err := tmp.Write(data); err != nil || tmp.Sync() != nil || tmp.Close() != nil {
		return
	}
	if os.Rename(tmp.Name(), c.cachePath(repo)) == nil {
		ok = true
	}
}

// CleanCache removes the cache files in dir that are older than maxAge at now, judged by their modification
// time, and leftover temporary files. Other files are left alone. It returns the number of removed files; a
// missing directory is not an error.
func CleanCache(dir string, maxAge time.Duration, now time.Time) int {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return 0
	}
	removed := 0
	for _, e := range entries {
		name := e.Name()
		if !e.Type().IsRegular() || !strings.HasSuffix(name, cacheSuffix) && !strings.HasPrefix(name, tmpPrefix) {
			continue
		}
		info, err := e.Info()
		if err != nil || now.Sub(info.ModTime()) <= maxAge {
			continue
		}
		if strings.HasSuffix(name, cacheSuffix) && unreadableFormat(filepath.Join(dir, name)) {
			continue
		}
		if os.Remove(filepath.Join(dir, name)) == nil {
			removed++
		}
	}
	return removed
}

// list returns the release list of repo and when it was read; asked tells whether GitHub was asked.
func (c *Client) list(ctx context.Context, repo Repo) (rels []Release, fetched time.Time, asked bool, reason Reason) {
	cached, ok := c.readCache(repo)
	if ok && (c.opts.StoredOnly || c.opts.Now().Sub(cached.FetchedAt) < c.opts.CacheTTL) {
		return cached.Releases, cached.FetchedAt, false, ""
	}
	if c.opts.StoredOnly {
		return nil, time.Time{}, false, ReasonNotAllowedYet
	}
	rels, reason = c.fetch(ctx, repo)
	if reason != "" {
		return nil, time.Time{}, true, reason
	}
	now := c.opts.Now()
	c.mu.Lock()
	c.writeCache(repo, cacheFile{Version: cacheVersion, Repo: repo.String(), FetchedAt: now, Releases: rels})
	c.mu.Unlock()
	return rels, now, true, ""
}
