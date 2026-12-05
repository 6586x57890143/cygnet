// Package guard is cygnet's own throttle on writes to Discord, independent of
// Discord's rate limits: a guild driving the bot far past anything a
// correct feature does is a bug, a bad config or an attack, and none of
// those should get the application rate limited or flagged by Discord.
//
// It is built for the hot path. Each
// (guild, op) budget is a GCRA cell: a single int64 holding the
// theoretical arrival time, advanced with one compare-and-swap. No mutex,
// no allocation after a key's first use, and no background refill
// goroutine, since the refill is arithmetic on the clock.
package guard

import (
	"errors"
	"sync"
	"sync/atomic"
	"time"

	"github.com/disgoorg/snowflake/v2"
)

var (
	ErrRateLimited = errors.New("guard: per-guild cap exceeded")
	ErrCircuitOpen = errors.New("guard: circuit open for this guild")
)

// Op names a kind of write.
type Op uint8

const (
	MessageSend Op = iota
	MessageDelete
	ChannelEdit
	MemberEdit
	// CommandSync is one overwrite of a guild's command list after a module
	// is turned on or off.
	CommandSync
	// EmojiCreate is one application emoji uploaded, keyed by guild 0:
	// they belong to the app, not a guild.
	EmojiCreate
	// RoleEdit is one role created or changed, as /provision applies a
	// layout.
	RoleEdit
	// GuildEdit is one write to the server's own settings, as a layout's
	// onboarding.
	GuildEdit
	// MemberAdd is one member added to a server with their own sign in, as
	// a code is redeemed.
	MemberAdd
	// InviteCreate is one Discord invite made for one person, when they'd
	// rather not let cygnet add them.
	InviteCreate
	// RolePick is one role a member took or dropped on a picker card.
	RolePick
	// RoleGive is the base role given to someone cygnet let in.
	RoleGive
	// RoleEarn is a role given or taken away by a server's earning rules.
	RoleEarn
	// MemberBan is someone banned for saying they're under 18 on an
	// adults only lobby card.
	MemberBan
	opCount
)

// caps are per guild per hour: well above a
// bad afternoon, well below "the bot did something nobody asked for".
var caps = [opCount]int64{
	MessageSend:   120,
	MessageDelete: 300,
	ChannelEdit:   60,
	MemberEdit:    120,
	// Discord allows 200 command creates a guild a day.
	CommandSync: 8,
	// A boot uploads only what was redrawn: a handful, never hundreds.
	EmojiCreate: 50,
	// A layout is its roles and its picker's, about 55 for weiss; a fresh
	// apply and a put back or two an hour.
	RoleEdit: 200,
	// Onboarding is one write an apply; a drift put back is another.
	GuildEdit: 10,
	// Every member let in by a code is one; a busy evening is dozens.
	MemberAdd:    300,
	InviteCreate: 300,
	// A wave let in picks its countries in the same hour: two writes each.
	RolePick: 600,
	// A launch's waves let in hundreds an hour; each is given its role.
	RoleGive: 600,
	// The hourly sweep gives what was earned since the last: a handful,
	// a few hundred the first time rules meet a server.
	RoleEarn: 600,
	// A few an hour on a busy day; more is someone pressing for others.
	MemberBan: 30,
}

const (
	window = time.Hour
	// tripAfter consecutive 429/5xx answers open a guild's breaker for
	// coolDown. Writes fail fast while it is open rather than queueing
	// behind an API that is already refusing.
	tripAfter = 5
	coolDown  = 30 * time.Second
)

type key struct {
	guild snowflake.ID
	op    Op
}

type breaker struct {
	fails     atomic.Int32
	openUntil atomic.Int64
}

// Guard is safe for concurrent use. The zero value is not; use New.
type Guard struct {
	cells    sync.Map // key -> *atomic.Int64 (TAT, unix nanos)
	breakers sync.Map // snowflake.ID -> *breaker
	now      func() time.Time
}

func New() *Guard { return &Guard{now: time.Now} }

// Allow spends one unit of guild's op budget, or reports why it cannot.
func (g *Guard) Allow(guild snowflake.ID, op Op) error {
	now := g.now().UnixNano()
	if b, ok := g.breakers.Load(guild); ok && b.(*breaker).openUntil.Load() > now {
		return ErrCircuitOpen
	}
	v, ok := g.cells.Load(key{guild, op})
	if !ok {
		v, _ = g.cells.LoadOrStore(key{guild, op}, new(atomic.Int64))
	}
	cell := v.(*atomic.Int64)
	step := int64(Step(op))
	for {
		tat := cell.Load()
		next := max(tat, now) + step
		// A burst of the whole hour's cap is allowed; past that, one per
		// step as the window drains.
		if next-now > int64(window) {
			return ErrRateLimited
		}
		if cell.CompareAndSwap(tat, next) {
			return nil
		}
	}
}

// Step is how long one unit of op's budget takes to come back.
func Step(op Op) time.Duration { return window / time.Duration(caps[op]) }

// Report feeds a write's outcome back to the breaker. failed should be true
// only for answers that say Discord is struggling (429, 5xx), never for a
// 4xx that says the request itself was wrong.
func (g *Guard) Report(guild snowflake.ID, failed bool) {
	v, ok := g.breakers.Load(guild)
	if !ok {
		if !failed {
			return
		}
		v, _ = g.breakers.LoadOrStore(guild, new(breaker))
	}
	b := v.(*breaker)
	if !failed {
		b.fails.Store(0)
		return
	}
	if b.fails.Add(1) >= tripAfter {
		b.fails.Store(0)
		b.openUntil.Store(g.now().Add(coolDown).UnixNano())
	}
}

// ponytail: cells and breakers are never evicted; a few hundred bytes per
// guild that has ever written. Add a sweep if cygnet joins thousands of guilds.
