package recipe

import (
	"context"
	"fmt"
	"slices"
	"strings"
)

// A Collection is an ordered list of recipes that one command sets up together, with the questions they share.
// It adds no building block of its own: each recipe of it still runs as its own change with its own journal entry,
// so a collection that stops half way leaves the finished recipes standing.

// Slot is one place in a collection. A slot with one recipe is fixed. A slot with several is a question the person
// answers (Key, Label, Help) by naming one of them; the settings of the recipe they choose belong to the answer.
type Slot struct {
	Key     string
	Label   Text
	Help    Text
	Recipes []string
}

// Choice says the person picks the recipe of the slot.
func (s Slot) Choice() bool { return len(s.Recipes) > 1 }

// Collection is a named, ordered list of slots.
type Collection struct {
	Name    string
	Title   Text
	Summary Text
	Slots   []Slot
}

// Validate checks the definition against the recipes of the build; a collection that fails is a programming error.
func (c Collection) Validate(reg *Registry) error {
	if !NamePattern.MatchString(c.Name) {
		return fmt.Errorf("collection name %q is not valid", c.Name)
	}
	if c.Title.EN == "" || c.Title.DE == "" || c.Summary.EN == "" || c.Summary.DE == "" || len(c.Slots) == 0 {
		return fmt.Errorf("collection %s needs a title, a summary in English and German and slots", c.Name)
	}
	var used, keys []string
	for _, s := range c.Slots {
		if err := c.validateSlot(s, reg, keys, used); err != nil {
			return err
		}
		keys = append(keys, s.Key)
		used = append(used, s.Recipes...)
	}
	return nil
}

// validateSlot checks one slot against the keys and recipes of the slots before it.
func (c Collection) validateSlot(s Slot, reg *Registry, keys, used []string) error {
	if len(s.Recipes) == 0 {
		return fmt.Errorf("collection %s: a slot has no recipe", c.Name)
	}
	if s.Choice() && (!NamePattern.MatchString(s.Key) || slices.Contains(keys, s.Key) || s.Label.EN == "" || s.Label.DE == "") {
		return fmt.Errorf("collection %s: the choice %q needs a unique key and a label in both languages", c.Name, s.Key)
	}
	for _, n := range s.Recipes {
		rec, ok := reg.Get(n)
		if !ok || slices.Contains(used, n) {
			return fmt.Errorf("collection %s: recipe %q is unknown or used twice", c.Name, n)
		}
		// A collection has no way to take a secret, so a recipe with one is no member.
		if slices.ContainsFunc(rec.Settings, Setting.Secret) {
			return fmt.Errorf("collection %s: recipe %q has a secret setting", c.Name, n)
		}
	}
	return nil
}

// Do is what a collection does with one of its recipes on this host.
type Do string

const (
	// DoInstall installs the recipe (recipe.install).
	DoInstall Do = "install"
	// DoTakeOver takes over a tool that is there already (recipe.take-over); nothing of it is replaced.
	DoTakeOver Do = "take-over"
	// DoKeep leaves a recipe that qhost leads already as it is.
	DoKeep Do = "keep"
)

// Member is one recipe of a collection with what happens to it. Settings are the given settings of a chosen recipe.
type Member struct {
	Recipe   string
	Do       Do
	Settings map[string]string
}

// Plan returns the members in the order of the slots. choice maps the key of a question to the recipe picked;
// settings belong to the recipes picked by a question. A tool that is there is taken over, one qhost leads is kept,
// and a question whose recipe qhost leads already needs no answer. Naming another recipe than the one led is
// refused: the collection never sets up a second one of the same slot.
func (c Collection) Plan(ctx context.Context, rd Reader, reg *Registry, st State, choice, settings map[string]string) ([]Member, error) {
	return c.PlanWith(reg, func(rec Recipe) (Detection, error) { return Detect(ctx, rd, rec, st) }, choice, settings)
}

// Finder says what the host has of a recipe; Detect is the live one, a screen that has read the host already
// answers from what it holds.
type Finder func(Recipe) (Detection, error)

// PlanWith is Plan with the finding of the host given by find.
func (c Collection) PlanWith(reg *Registry, find Finder, choice, settings map[string]string) ([]Member, error) {
	var steps []Member
	for _, s := range c.Slots {
		name, err := c.pick(reg, find, s, choice)
		if err != nil {
			return nil, err
		}
		rec, _ := reg.Get(name)
		step, err := memberOf(rec, find)
		if err != nil {
			return nil, err
		}
		if s.Choice() {
			if _, err := rec.Check(settings); err != nil {
				return nil, err
			}
			if len(settings) > 0 && step.Do != DoInstall {
				return nil, fmt.Errorf("%s is there already and its settings stay as they are; change them with qhost software configure %s", name, name)
			}
			step.Settings = settings
		}
		steps = append(steps, step)
	}
	return steps, nil
}

// Members says in the order of names what happens to each recipe, as a collection of them would do it without any
// settings. A name that is no recipe is an error.
func Members(reg *Registry, find Finder, names []string) ([]Member, error) {
	out := make([]Member, 0, len(names))
	for _, n := range names {
		rec, ok := reg.Get(n)
		if !ok {
			return nil, reg.Unknown(n)
		}
		m, err := memberOf(rec, find)
		if err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, nil
}

func memberOf(rec Recipe, find Finder) (Member, error) {
	d, err := find(rec)
	return Member{Recipe: rec.Name, Do: doFor(d)}, err
}

func doFor(d Detection) Do {
	switch {
	case d.Status == Foreign:
		return DoTakeOver
	case d.Entry != nil && !d.Stale:
		return DoKeep
	}
	return DoInstall
}

// pick returns the recipe of a slot: its only one, the one the person named, or the one qhost leads.
func (c Collection) pick(reg *Registry, find Finder, s Slot, choice map[string]string) (string, error) {
	if !s.Choice() {
		return s.Recipes[0], nil
	}
	var led string
	for _, n := range s.Recipes {
		rec, _ := reg.Get(n)
		if d, err := find(rec); err != nil {
			return "", err
		} else if d.Entry != nil && !d.Stale {
			led = n
		}
	}
	named := choice[s.Key]
	switch {
	case named == "" && led != "":
		return led, nil
	case named == "":
		return "", fmt.Errorf("choose %s: %s=%s", s.Label.EN, s.Key, strings.Join(s.Recipes, "|"))
	case !slices.Contains(s.Recipes, named):
		return "", fmt.Errorf("%q is not a choice for %s; choose one of %s", named, s.Key, strings.Join(s.Recipes, ", "))
	case led != "" && led != named:
		return "", fmt.Errorf("qhost leads %s already and sets up no second one of the same kind (%s)", led, s.Key)
	}
	return named, nil
}

// Collections is the set of the collections of a build.
type Collections struct{ list []Collection }

// NewCollections validates the collections against the recipes; a duplicate name is an error.
func NewCollections(reg *Registry, list ...Collection) (*Collections, error) {
	var names []string
	for _, c := range list {
		if err := c.Validate(reg); err != nil {
			return nil, err
		}
		if slices.Contains(names, c.Name) || reg.byName[c.Name].Name != "" {
			return nil, fmt.Errorf("collection %s has the name of another collection or a recipe", c.Name)
		}
		names = append(names, c.Name)
	}
	return &Collections{list: list}, nil
}

// Get returns the collection of a name.
func (s *Collections) Get(name string) (Collection, bool) {
	i := slices.IndexFunc(s.list, func(c Collection) bool { return c.Name == name })
	if i < 0 {
		return Collection{}, false
	}
	return s.list[i], true
}

// List returns the collections in their order.
func (s *Collections) List() []Collection { return slices.Clone(s.list) }
