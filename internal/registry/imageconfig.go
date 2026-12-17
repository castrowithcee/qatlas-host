package registry

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// Labels returns the labels of the image configuration for the tag; the map is empty if the image has none.
// For a multi-platform image the manifest of the configured platform is used. The configuration blob is
// fetched through at most three redirects, which registries use to hand blobs to a CDN. Every target must be
// HTTPS (HTTP only if the registry base URL is HTTP, as in tests) and free of credentials, and the
// Authorization header never leaves the registry origin. Manifests, tags, digests and tokens still refuse
// redirects.
func (c *Client) Labels(ctx context.Context, repo Repo, tag string) (map[string]string, error) {
	op := "read labels of " + repo.String()
	if err := checkReference(tag); err != nil {
		return nil, err
	}
	body, err := c.config(ctx, op, repo, tag)
	if err != nil {
		return nil, err
	}
	var cfg struct {
		Config struct {
			Labels map[string]string `json:"Labels"`
		} `json:"config"`
	}
	if err := json.Unmarshal(body, &cfg); err != nil {
		return nil, invalid(op, "the registry returned an invalid image configuration")
	}
	if cfg.Config.Labels == nil {
		return map[string]string{}, nil
	}
	return cfg.Config.Labels, nil
}

// platformError is the failure for an index without a manifest for the configured platform.
type platformError struct{ error }

func (e platformError) Unwrap() error { return e.error }

// HasPlatform tells whether the image at ref, a tag or a digest, can be had for the configured platform.
func (c *Client) HasPlatform(ctx context.Context, repo Repo, ref string) (bool, error) {
	op := "read platform of " + repo.String()
	if err := checkReference(ref); err != nil {
		return false, err
	}
	body, err := c.config(ctx, op, repo, ref)
	if errors.As(err, &platformError{}) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	var cfg struct {
		OS   string `json:"os"`
		Arch string `json:"architecture"`
	}
	if err := json.Unmarshal(body, &cfg); err != nil || cfg.OS == "" || cfg.Arch == "" {
		return false, invalid(op, "the registry returned an invalid image configuration")
	}
	return cfg.OS == c.opts.Platform.OS && cfg.Arch == c.opts.Platform.Arch, nil
}

// platformDigest is the digest of the manifest for the configured platform in an index, "" when it has none.
func (c *Client) platformDigest(doc manifestDoc) string {
	for _, m := range doc.Manifests {
		if m.Platform != nil && m.Platform.OS == c.opts.Platform.OS && m.Platform.Architecture == c.opts.Platform.Arch {
			return m.Digest
		}
	}
	return ""
}

// config returns the image configuration of ref, for an index that of the configured platform.
func (c *Client) config(ctx context.Context, op string, repo Repo, ref string) ([]byte, error) {
	base, err := c.baseURL(op, repo)
	if err != nil {
		return nil, err
	}
	manifestURL := func(ref string) string { return base.String() + "/v2/" + repo.Name + "/manifests/" + ref }
	doc, err := c.manifest(ctx, op, repo, manifestURL(ref))
	if err != nil {
		return nil, err
	}
	if len(doc.Manifests) > 0 || doc.MediaType == mediaOCIIndex || doc.MediaType == mediaDockerList {
		digest := c.platformDigest(doc)
		if digest == "" {
			return nil, platformError{invalid(op, fmt.Sprintf("the image has no manifest for %s/%s", c.opts.Platform.OS, c.opts.Platform.Arch))}
		}
		if !digestRe.MatchString(digest) {
			return nil, invalid(op, "the index names an invalid manifest digest")
		}
		if doc, err = c.manifest(ctx, op, repo, manifestURL(digest)); err != nil {
			return nil, err
		}
	}
	if doc.Config == nil || !digestRe.MatchString(doc.Config.Digest) {
		return nil, invalid(op, "the manifest has no usable image configuration")
	}
	body, err := c.blob(ctx, op, repo, base, base.String()+"/v2/"+repo.Name+"/blobs/"+doc.Config.Digest)
	if err != nil {
		return nil, err
	}
	if !digestMatches(doc.Config.Digest, body) {
		return nil, invalid(op, "the image configuration does not match its digest")
	}
	return body, nil
}
