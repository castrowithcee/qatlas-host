package hostchange

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

// recipeCollectionsState is the journal state of a collections part: the collections it installed, which the undo
// removes again.
type recipeCollectionsState struct {
	Names []string `json:"names,omitempty"`
}

func collectionCommands(verb string, names []string) []Command {
	return []Command{
		{Argv: append([]string{"cscli", "collections", verb}, names...)},
		{Argv: []string{"systemctl", "try-reload-or-restart", "--", crowdsecUnit}},
	}
}

// collectionsPart installs the collections of the chosen setting and reloads CrowdSec. cscli takes them from the hub
// index on the host and fetches only what is not downloaded yet. At the install the capture runs before CrowdSec
// is there and records nothing: the package sets up crowdsecurity/linux itself, and the undo of the install leaves
// the collections with the rest of the configuration of CrowdSec. At configure only the missing ones are installed
// and recorded, so the undo removes exactly those.
func collectionsPart(st recipe.CrowdSecCollections, values map[string]string, install bool) recipePart {
	names := st.Collections(values)
	cmds := collectionCommands("install", names)
	var missing []string
	return recipePart{partCrowdSecCollections, Plan{
		Sentence: fmt.Sprintf("Install the collections %s of the CrowdSec Hub with 'cscli collections install' and reload CrowdSec so that it "+
			"uses them. A collection that is installed already stays as it is. cscli reads the hub index on this host; a collection that "+
			"is not downloaded yet comes from the CrowdSec Hub on the internet, and without it the change fails and is taken back.",
			strings.Join(names, ", ")),
		Commands: cmds,
		Live:     true,
		Capture: func(ctx context.Context) (json.RawMessage, error) {
			if install {
				return json.Marshal(recipeCollectionsState{})
			}
			have, err := installedCollections(ctx)
			if err != nil {
				return nil, err
			}
			missing = slices.DeleteFunc(slices.Clone(names), func(n string) bool { return slices.Contains(have, n) })
			return json.Marshal(recipeCollectionsState{Names: missing})
		},
		Resolve: func(context.Context) ([]Command, error) {
			if install {
				return cmds, nil
			}
			if len(missing) == 0 {
				return nil, nil
			}
			return collectionCommands("install", missing), nil
		},
		Check: func(ctx context.Context) error {
			have, err := installedCollections(ctx)
			if err != nil {
				return err
			}
			for _, n := range names {
				if !slices.Contains(have, n) {
					return fmt.Errorf("the collection %s is not installed after the change", n)
				}
			}
			return nil
		},
	}}
}

func inverseCollections(ps recipePartState) (Plan, error) {
	var st recipeCollectionsState
	if err := decodeState(ps.State, &st); err != nil {
		return Plan{}, err
	}
	if len(st.Names) == 0 {
		return Plan{}, nil
	}
	for _, n := range st.Names {
		if !recipe.IsCrowdSecCollection(n) {
			return Plan{}, fmt.Errorf("the recorded state names %q, which is no collection of a recipe", n)
		}
	}
	return Plan{Sentence: fmt.Sprintf("Remove the collections %s of the CrowdSec Hub that the change installed, and reload CrowdSec.",
		strings.Join(st.Names, ", ")), Commands: collectionCommands("remove", st.Names)}, nil
}

// installedCollections lists the installed collections as cscli reads them from the hub on the host.
func installedCollections(ctx context.Context) ([]string, error) {
	argv := []string{"cscli", "collections", "list", "-o", "json"}
	out, errOut, err := cscli(ctx, argv[1:]...)
	if err != nil {
		return nil, cscliFailure(argv, errOut, err, nil)
	}
	var list struct {
		Collections []cscliItem `json:"collections"`
	}
	if json.Unmarshal(out, &list) != nil {
		return nil, fmt.Errorf("the output of '%s' is not the expected JSON", strings.Join(argv, " "))
	}
	var names []string
	for _, c := range list.Collections {
		names = append(names, c.Name)
	}
	return names, nil
}
