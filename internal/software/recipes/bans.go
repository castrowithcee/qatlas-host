package recipes

import (
	"errors"
	"fmt"
	"regexp"
	"time"

	"github.com/castrowithcee/qatlas-kit/tui"

	"github.com/castrowithcee/qatlas-host/internal/software/recipe"
)

var banFactor = regexp.MustCompile(`^([1-9]|10)$`)

func validFactor(v string) error {
	if !banFactor.MatchString(v) {
		return errors.New("the value must be a whole number from 1 to 10")
	}
	return nil
}

// validUpTo accepts a duration up to limit; why says what a longer one would do.
func validUpTo(limit time.Duration, why string) func(string) error {
	return func(v string) error {
		d, err := recipe.ParseDuration(v)
		if err != nil {
			return err
		}
		if d > limit {
			return fmt.Errorf("the value is longer than %d days: %s", int(limit/(24*time.Hour)), why)
		}
		return nil
	}
}

// banSettings are the settings of a tool that blocks addresses for how long it does. The longest block is a week and
// the memory two, so that an address that comes back right after its longest block is still known. how and memory say how
// the tool takes the duration and where it keeps earlier blocks.
func banSettings(first string, how, memory recipe.Text) []recipe.Setting {
	validBan := validUpTo(recipe.MaxBanTime, "blocks would pile up in the firewall and slow down every start of the tool")
	return []recipe.Setting{
		{Key: recipe.BanTime, Kind: tui.FieldText, Default: first, Valid: validBan,
			Label: recipe.Text{EN: "Block duration", DE: "Dauer der Sperre"},
			Help: recipe.Text{
				EN: "How long an address is blocked the first time: a number with the unit s, m, h, d or w, for example 10m or 1d, at most 90d. Permanent blocks are not offered." + how.EN,
				DE: "Wie lange eine Adresse beim ersten Mal gesperrt wird: eine Zahl mit der Einheit s, m, h, d oder w, zum Beispiel 10m oder 1d, höchstens 90d. Dauerhafte Sperren gibt es nicht." + how.DE}},
		{Key: recipe.BanIncrement, Kind: tui.FieldChoice, Choices: []string{"on", "off"}, Default: "on",
			Label: recipe.Text{EN: "Block repeat attackers longer", DE: "Wiederholte Angreifer länger sperren"},
			Help: recipe.Text{
				EN: "on: an address that attacks again after its block is blocked twice as long each time, up to the longest block. off: every block takes the same time.",
				DE: "on: Eine Adresse, die nach ihrer Sperre wieder angreift, wird jedes Mal doppelt so lange gesperrt, bis zur längsten Sperre. off: Jede Sperre dauert gleich lang."}},
		{Key: recipe.BanFactor, Kind: tui.FieldText, Default: "1", Valid: validFactor,
			Label: recipe.Text{EN: "Growth factor", DE: "Faktor der Steigerung"},
			Help: recipe.Text{
				EN: "Multiplies every block after the first, from 1 to 10. With a block duration of 10m, the factor 1 gives 20m, 40m, 80m and the factor 3 gives 1h, 2h, 4h.",
				DE: "Vervielfacht jede Sperre nach der ersten, von 1 bis 10. Bei einer Dauer von 10m ergibt der Faktor 1 dann 20m, 40m, 80m und der Faktor 3 dann 1h, 2h, 4h."}},
		{Key: recipe.BanMaxTime, Kind: tui.FieldText, Default: "1w", Valid: validBan,
			Label: recipe.Text{EN: "Longest block", DE: "Längste Sperre"},
			Help: recipe.Text{
				EN: "No block grows longer than this, at most 90d. It cannot be shorter than the block duration. Very long blocks pile up in the firewall and also hit people who get a blocked address later.",
				DE: "Länger wird keine Sperre, höchstens 90d. Der Wert darf nicht kürzer sein als die Dauer der Sperre. Sehr lange Sperren sammeln sich in der Firewall an und treffen auch Menschen, die eine gesperrte Adresse später bekommen."}},
		{Key: recipe.BanMemory, Kind: tui.FieldText, Default: "2w",
			Valid: validUpTo(recipe.MaxBanMemory, "the database of the tool would grow for months"),
			Label: recipe.Text{EN: "Remember blocks for", DE: "Sperren merken für"},
			Help: recipe.Text{
				EN: "How long earlier blocks of an address count, at most 180d and at least as long as the longest block. " + memory.EN,
				DE: "Wie lange frühere Sperren einer Adresse zählen, höchstens 180d und mindestens so lange wie die längste Sperre. " + memory.DE}},
	}
}
