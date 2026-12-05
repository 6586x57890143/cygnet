// Package earn is what a member earns by a server's rules (SPEC.md,
// Earning): a role while a rule holds, and invites on top of the server's
// allowance. A rule is a value the layout holds, decided only from its
// inputs, so it can always be explained (SPEC.md, Principles 10).
// provision keeps the layout and invite applies its rules; neither imports
// the other, so the rules live here.
package earn

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// A Rule holds for a member who meets every input it names. Inputs left
// zero are not asked.
type Rule struct {
	// Role is the role a member holds while the rule holds, by name, or ""
	// for none. cygnet takes away only a role she gave.
	Role string
	// Tenure is how long they have been in the server.
	Tenure time.Duration
	// Brought is how many people they brought in who are still there.
	Brought int
	// Active is how many messages they sent in the last Window, as skua
	// counts them (skua.check).
	Active int
	Window time.Duration
	// Every is how often the rule earns an invite, or 0 for never: one
	// each Every while they hold fewer than Hold unused.
	Every time.Duration
	Hold  int
}

// Member is one member's inputs.
type Member struct {
	Tenure  time.Duration
	Brought int
	// Active is their messages by window, as skua answered. A window
	// missing is one she didn't answer, and a rule asking it is unknown.
	Active map[time.Duration]int
}

// Known is whether m's inputs answer r: a rule asking for activity skua
// didn't count is unknown, and left as it stands.
func (r Rule) Known(m Member) bool {
	if r.Active == 0 {
		return true
	}
	_, ok := m.Active[r.Window]
	return ok
}

// Holds is whether m meets r, as far as it is known.
func (r Rule) Holds(m Member) bool {
	return r.Known(m) && m.Tenure >= r.Tenure && m.Brought >= r.Brought && m.Active[r.Window] >= r.Active
}

// Windows is every window rules ask skua about, shortest first.
func Windows(rules []Rule) []time.Duration {
	var out []time.Duration
	for _, r := range rules {
		if r.Active > 0 && !slices.Contains(out, r.Window) {
			out = append(out, r.Window)
		}
	}
	slices.Sort(out)
	return out
}

// Pace is the rule that earns m invites: of those that hold and earn any,
// the one that earns them soonest, or false for none.
func Pace(rules []Rule, m Member) (Rule, bool) {
	var best Rule
	ok := false
	for _, r := range rules {
		if r.Every > 0 && r.Holds(m) && (!ok || r.Every < best.Every) {
			best, ok = r, true
		}
	}
	return best, ok
}

// Next is how close m is to the nearest role they don't hold yet, one line
// for bringing people in and one for being active, for /invite:
// "pate: 2 of 3 brought ▰▰▰▱▱", "elfenbein: 12 of 50 messages ▰▱▱▱▱".
func Next(rules []Rule, m Member) []string {
	var out []string
	for _, kind := range []struct {
		need func(Rule) int
		has  func(Rule) int
		what string
	}{
		{func(r Rule) int { return r.Brought }, func(Rule) int { return m.Brought }, "brought"},
		{func(r Rule) int { return r.Active }, func(r Rule) int { return m.Active[r.Window] }, "messages"},
	} {
		var next *Rule
		for i, r := range rules {
			if r.Role == "" || kind.need(r) == 0 || !r.Known(m) || r.Holds(m) || m.Tenure < r.Tenure {
				continue
			}
			if next == nil || kind.need(r) < kind.need(*next) {
				next = &rules[i]
			}
		}
		if next != nil {
			out = append(out, fmt.Sprintf("%s: %d of %d %s %s", next.Role, kind.has(*next), kind.need(*next), kind.what, bar(kind.has(*next), kind.need(*next))))
		}
	}
	return out
}

// bar is n of of in five cells (DESIGN.md's bar).
func bar(n, of int) string {
	const width = 5
	f := min(width, n*width/of)
	return strings.Repeat("▰", f) + strings.Repeat("▱", width-f)
}
