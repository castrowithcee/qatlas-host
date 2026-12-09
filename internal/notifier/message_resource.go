package notifier

import (
	"fmt"
	"math"
	"time"
)

// The kinds of resource an event of the host can be about.
const (
	ResourceDisk     = "disk"
	ResourceInodes   = "inodes"
	ResourceMemory   = "memory"
	ResourceLoad     = "load"
	ResourceForecast = "forecast"
)

// resourceBody sets the fields of the webhook body of a resource event.
func resourceBody(b *body, ev Event) {
	v, t := ev.Value, ev.Threshold
	b.Resource, b.Mount, b.Value, b.Threshold, b.HoldSeconds = ev.Resource, ev.Mount, &v, &t, int64(ev.Hold/time.Second)
	b.At = utc(ev.Time)
	if !ev.Since.IsZero() {
		b.Since = utc(ev.Since)
	}
}

// resourceWhat names what the event is about.
func resourceWhat(ev Event) string {
	switch ev.Resource {
	case ResourceDisk:
		return "Disk space on " + ev.Mount
	case ResourceInodes:
		return "Inodes on " + ev.Mount
	case ResourceMemory:
		return "Memory with swap"
	case ResourceLoad:
		return "CPU load"
	}
	return "Disk " + ev.Mount
}

// resourceEffect says why the situation matters, for a reader who is no admin.
func resourceEffect(resource string) string {
	switch resource {
	case ResourceDisk:
		return "When a disk is full, programs cannot write any more: databases, logs and updates fail. Free space or enlarge the disk."
	case ResourceInodes:
		return "Every file takes one inode. When they run out, no new file can be created although space is left, usually because of very many small files."
	case ResourceMemory:
		return "When memory and swap run out, the kernel ends programs (out-of-memory kills) and the host gets very slow."
	}
	return "A load above the number of cores means programs wait for the CPU, so the host and its services answer slowly."
}

func resourceNumber(resource string, v float64) string {
	switch resource {
	case ResourceLoad:
		return fmt.Sprintf("%.2f times the number of cores", v)
	case ResourceForecast:
		return resourceDays(v)
	}
	return fmt.Sprintf("%.1f%%", v)
}

func resourceDays(d float64) string {
	switch {
	case d < 1:
		return "less than 1 day"
	case d < 1.5:
		return "1 day"
	}
	return fmt.Sprintf("%.0f days", math.Round(d))
}

func holdPhrase(h time.Duration) string {
	if h <= 0 {
		return ""
	}
	return " and stayed there for at least " + h.Round(time.Second).String()
}

// resourceMessage writes the notification of a resource-warning, resource-critical or resource-resolved event:
// what is low, its value against the threshold and the hold time, why it matters and when it was found.
func resourceMessage(ev Event) (string, []string) {
	what := resourceWhat(ev)
	if ev.Resource == ResourceForecast {
		return forecastMessage(ev, what)
	}
	val, thr := resourceNumber(ev.Resource, ev.Value), resourceNumber(ev.Resource, ev.Threshold)
	var subject string
	var text []string
	switch {
	case ev.Type == EventResourceResolved && ev.Cause == CauseGone:
		subject = "Host: " + what + " is not measured any more"
		text = []string{"The file system mounted at " + ev.Mount + " is gone, so the situation reported for it is over. Its last value was " + val + "."}
	case ev.Type == EventResourceResolved:
		subject = "Host: " + what + " is fine again"
		text = []string{what + " is at " + val + ", below the threshold of " + thr + " of the level that ended" + holdPhrase(ev.Hold) + "."}
	case ev.Type == EventResourceCritical:
		subject = "Host: " + what + " is critically low"
		if ev.Resource == ResourceLoad {
			subject = "Host: CPU load is critically high"
		}
		text = []string{what + " is at " + val + ", above the critical threshold of " + thr + holdPhrase(ev.Hold) + ".", resourceEffect(ev.Resource)}
	case ev.Cause == CauseEased:
		subject = "Host: " + what + " improved, but is still high"
		text = []string{what + " fell to " + val + ", below the critical threshold of " + thr + ", but is still above the warning threshold."}
	default:
		subject = "Host: " + what + " is running low"
		if ev.Resource == ResourceLoad {
			subject = "Host: CPU load is high"
		}
		text = []string{what + " is at " + val + ", above the warning threshold of " + thr + holdPhrase(ev.Hold) + ".", resourceEffect(ev.Resource)}
	}
	text = append(text, "Time: "+utc(ev.Time))
	if ev.Type == EventResourceResolved && !ev.Since.IsZero() && ev.Time.After(ev.Since) {
		text = append(text, "Since: "+utc(ev.Since)+" (lasted "+ev.Time.Sub(ev.Since).Round(time.Second).String()+")")
	}
	return subject, text
}

func forecastMessage(ev Event, what string) (string, []string) {
	if ev.Type == EventResourceResolved {
		text := []string{what + " is no longer forecast to fill up within " + resourceDays(ev.Threshold) + ": the growth slowed down, space was freed or the file system is gone."}
		text = append(text, "Time: "+utc(ev.Time))
		if !ev.Since.IsZero() {
			text = append(text, "Since: "+utc(ev.Since))
		}
		return "Host: " + what + " is not forecast to fill up any more", text
	}
	return "Host: " + what + " is forecast to fill up", []string{
		"At its current growth the file system mounted at " + ev.Mount + " will be full in " + resourceDays(ev.Value) + ", which is less than the " + resourceDays(ev.Threshold) + " the forecast warns ahead.",
		"The estimate comes from the hourly history of the last two weeks, and short spikes do not count. Free space or enlarge the disk before it is full.",
		"Time: " + utc(ev.Time)}
}
