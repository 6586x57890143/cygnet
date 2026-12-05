// Package earn is what a member earns by a server's rules (SPEC.md,
// Earning): a role while a rule holds, and invites on top of the server's
// allowance. A rule is a value the layout holds, decided only from its
// inputs, so it can always be explained (SPEC.md, Principles 10).
// provision keeps the layout and invite applies its rules; neither imports
// the other, so the rules live here.
package earn

import (
	"fmt"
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
	// Every is how often the rule earns an invite, or 0 for never: one
	// each Every while they hold fewer than Hold unused.
	Every time.Duration
	Hold  int
}

// Member is one member's inputs.
type Member struct {
	Tenure  time.Duration
	Brought int
}

// Holds is whether m meets r.
func (r Rule) Holds(m Member) bool {
	return m.Tenure >= r.Tenure && m.Brought >= r.Brought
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

// Next is the nearest role m doesn't hold yet by bringing people in, as a
// line for /invite: "pate: 2 of 3 brought ▰▰▰▱▱", or "" for none.
func Next(rules []Rule, m Member) string {
	var next *Rule
	for i, r := range rules {
		if r.Role == "" || r.Brought == 0 || r.Holds(m) || m.Tenure < r.Tenure {
			continue
		}
		if next == nil || r.Brought < next.Brought {
			next = &rules[i]
		}
	}
	if next == nil {
		return ""
	}
	return fmt.Sprintf("%s: %d of %d brought %s", next.Role, m.Brought, next.Brought, bar(m.Brought, next.Brought))
}

// bar is n of of in five cells (DESIGN.md's bar).
func bar(n, of int) string {
	const width = 5
	f := min(width, n*width/of)
	return strings.Repeat("▰", f) + strings.Repeat("▱", width-f)
}
