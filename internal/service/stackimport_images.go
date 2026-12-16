package service

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/control"
	"github.com/castrowithcee/qatlas-host/internal/registry"
)

// images asks for every image whether it can be had for this host: from the engine, else from its registry.
func (c *importCheck) images(ctx context.Context, refs []string) {
	ctx, cancel := context.WithTimeout(ctx, importImageLimit)
	defer cancel()
	refs = slices.Clone(refs)
	slices.Sort(refs)
	clients := map[string]*registry.Client{}
	var other []string
	for _, ref := range slices.Compact(refs) {
		state, reason := c.image(ctx, ref, clients)
		c.res.Images = append(c.res.Images, control.StackImportImage{Image: printable(ref), State: state, Reason: printable(reason)})
		switch state {
		case control.ImageOther:
			other = append(other, ref)
		case control.ImageUnknown:
			c.notChecked("image "+printable(ref), reason, false)
		}
	}
	if len(other) > 0 {
		c.conflict(control.StackImportArchitecture, "images of the stack exist, but not for "+c.res.Architecture+", the architecture of this host",
			"Use images that are published for this architecture: change them on the old host and export the stack again.", other...)
	}
}

func (c *importCheck) image(ctx context.Context, ref string, clients map[string]*registry.Client) (state, reason string) {
	if ctx.Err() != nil {
		return control.ImageUnknown, "the time for the check of the images ran out"
	}
	ctx, cancel := context.WithTimeout(ctx, importOneImage)
	defer cancel()
	if c.moves.images != nil {
		if arch, err := c.moves.images.ImageArch(ctx, ref); err == nil && arch == c.res.Architecture {
			return control.ImageLocal, ""
		}
	}
	repo, version, err := splitReference(ref)
	if err != nil {
		return control.ImageUnknown, err.Error()
	}
	client, ok := clients[repo.Host]
	if !ok {
		opts := c.options
		if opts.Credential, err = c.credential(repo.Host); err == nil {
			client = registry.New(opts)
		}
		clients[repo.Host] = client
	}
	if client == nil {
		return control.ImageUnknown, "the stored login for the registry cannot be read"
	}
	switch has, err := client.HasPlatform(ctx, repo, version); {
	case err != nil:
		return control.ImageUnknown, err.Error()
	case !has:
		return control.ImageOther, ""
	}
	return control.ImageAvailable, ""
}

// splitReference splits an image reference into its repository and the digest or tag, latest without one.
func splitReference(ref string) (registry.Repo, string, error) {
	name, digest, _ := strings.Cut(ref, "@")
	version := "latest"
	if i := strings.LastIndex(name, ":"); i > strings.LastIndex(name, "/") {
		name, version = name[:i], name[i+1:]
	}
	if digest != "" {
		version = digest
	}
	repo, err := registry.ParseRepo(name)
	if err != nil || version == "" {
		return repo, "", errors.New("the image reference cannot be read")
	}
	return repo, version, nil
}
