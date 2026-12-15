package recipe

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// The settings of a recipe whose tool blocks addresses; both ban tools use the same keys and meanings.
const (
	BanTime      = "bantime"   // the first block
	BanIncrement = "increment" // on: every further block of an address is longer
	BanFactor    = "factor"    // multiplies every longer block
	BanMaxTime   = "maxtime"   // no block is longer
	BanMemory    = "memory"    // how long earlier blocks are remembered
)

// Bounds of the ban settings. Every active block is an entry in the firewall that the tool sets again one by one
// when it starts, and every remembered one a row in its database, so both have to end.
const (
	MaxBanTime   = 90 * 24 * time.Hour
	MaxBanMemory = 180 * 24 * time.Hour
)

var (
	duration     = regexp.MustCompile(`^([1-9][0-9]{0,8})(s|m|h|d|w)?$`)
	durationUnit = map[string]time.Duration{"": time.Second, "s": time.Second, "m": time.Minute, "h": time.Hour,
		"d": 24 * time.Hour, "w": 7 * 24 * time.Hour}
)

// ParseDuration reads seconds, or a whole number with one unit s, m, h, d or w. The error never holds the value.
func ParseDuration(v string) (time.Duration, error) {
	m := duration.FindStringSubmatch(v)
	if m == nil {
		return 0, errors.New("the value must be a number with an optional unit s, m, h, d or w, for example 10m")
	}
	n, err := strconv.ParseInt(m[1], 10, 64)
	unit := durationUnit[m[2]]
	if err != nil || n > math.MaxInt64/int64(unit) {
		return 0, errors.New("the value is too long")
	}
	return time.Duration(n) * unit, nil
}

// CheckBanTimes checks the ban settings of a recipe against each other.
func CheckBanTimes(values map[string]string) error {
	first, err := ParseDuration(values[BanTime])
	if err != nil {
		return fmt.Errorf("the setting %s: %w", BanTime, err)
	}
	longest, name := first, BanTime
	if values[BanIncrement] == "on" {
		if longest, err = ParseDuration(values[BanMaxTime]); err != nil {
			return fmt.Errorf("the setting %s: %w", BanMaxTime, err)
		}
		name = BanMaxTime
		if longest < first {
			return fmt.Errorf("the setting %s is shorter than %s: the longest block cannot be shorter than the first", BanMaxTime, BanTime)
		}
	}
	memory, err := ParseDuration(values[BanMemory])
	if err != nil {
		return fmt.Errorf("the setting %s: %w", BanMemory, err)
	}
	if memory < longest {
		return fmt.Errorf("the setting %s is shorter than %s: the tool would forget a block before it ends", BanMemory, name)
	}
	return nil
}

// banSteps lists the blocks of an address in order: the first, then each time twice as long times the factor, as
// fail2ban counts, up to the longest. Without the increment it is the first alone, and so it is for values that do
// not parse, which are refused before anything is rendered.
func banSteps(values map[string]string) []time.Duration {
	first, err := ParseDuration(values[BanTime])
	if err != nil {
		first = 4 * time.Hour
	}
	steps := []time.Duration{first}
	longest, err := ParseDuration(values[BanMaxTime])
	factor, ferr := strconv.Atoi(values[BanFactor])
	if values[BanIncrement] != "on" || err != nil || ferr != nil || factor < 1 || longest <= first {
		return steps
	}
	for d := first * 2; ; d *= 2 {
		if d > longest/time.Duration(factor) {
			return append(steps, longest)
		}
		steps = append(steps, d*time.Duration(factor))
		if steps[len(steps)-1] == longest {
			return steps
		}
	}
}

// banDurationExpr is the duration_expr of a CrowdSec profile that picks the block by the number of earlier
// decisions for the address; "" when every block is the same.
func banDurationExpr(values map[string]string) string {
	steps := banSteps(values)
	if len(steps) == 1 {
		return ""
	}
	list := make([]string, len(steps))
	for i, d := range steps {
		list[i] = "'" + seconds(d) + "'"
	}
	const count = "GetDecisionsCount(Alert.GetValue())"
	last := len(steps) - 1
	return fmt.Sprintf("[%s][%s < %d ? %s : %d]", strings.Join(list, ", "), count, last, count, last)
}

func seconds(d time.Duration) string { return strconv.FormatInt(int64(d/time.Second), 10) + "s" }

// goDuration renders a checked duration in seconds, which every tool written in Go reads.
func goDuration(v string) (string, error) {
	d, err := ParseDuration(v)
	return seconds(d), err
}
