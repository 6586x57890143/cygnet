package invite

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"github.com/6586x57890143/cygnet/internal/earn"
	"github.com/6586x57890143/cygnet/internal/guard"
	"github.com/6586x57890143/cygnet/internal/store"
)

// Earning (SPEC.md, Earning): every member let in is held to the rules of
// the layout their server keeps. A rule's role is given while it holds and
// taken away when it stops, if cygnet gave it; a role an admin gave is
// theirs to take. A rule that earns invites adds one to the member's
// allowance each time it comes round, while they hold fewer unused than it
// lets them keep.

const (
	// earnEvery is how often every member is checked against the rules.
	// ponytail: a sweep, not a check on each input's change; react to joins
	// and leaves if an hour proves too slow.
	earnEvery = time.Hour
	// page is how many members one request lists, Discord's most.
	page = 1000
)

// Earn sets where a server's rules come from: main wires it to provision,
// as modules don't import each other.
func (m *Module) Earn(rules func(guild snowflake.ID) []earn.Rule) *Module {
	m.rules = rules
	return m
}

// earning sweeps every server with rules, now and each earnEvery.
func (m *Module) earning(ctx context.Context) {
	t := time.NewTicker(earnEvery)
	defer t.Stop()
	for {
		for _, g := range m.discord.Guilds() {
			if !m.on(g.ID) || m.rules == nil || len(m.rules(g.ID)) == 0 {
				continue
			}
			gctx, cancel := context.WithTimeout(ctx, earnEvery/2)
			if err := m.earnIn(gctx, g.ID); err != nil {
				m.log.Warn("checking what members earned", "guild", g.ID, "err", err)
			}
			cancel()
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// earnIn holds every member of guild let in to its rules.
func (m *Module) earnIn(ctx context.Context, guild snowflake.ID) error {
	rules := m.rules(guild)
	all, err := m.discord.Rest().GetRoles(guild, rest.WithCtx(ctx))
	if err != nil {
		return err
	}
	roles := map[string]snowflake.ID{}
	for _, r := range all {
		if !r.Managed {
			roles[strings.ToLower(r.Name)] = r.ID
		}
	}
	base := snowflake.ID(0)
	if m.base != nil && m.base(guild) != "" {
		base = roles[strings.ToLower(m.base(guild))]
	}
	brought, err := m.store.Brought(ctx, guild)
	if err != nil {
		return err
	}
	earned, err := m.store.Earnings(ctx, guild)
	if err != nil {
		return err
	}
	each, err := m.store.Each(ctx, guild)
	if err != nil {
		return err
	}
	now := m.now()
	for after := snowflake.ID(0); ; {
		mems, err := m.discord.Rest().GetMembers(guild, page, after, rest.WithCtx(ctx))
		if err != nil {
			return err
		}
		for _, mem := range mems {
			if mem.User.Bot || base != 0 && !slices.Contains(mem.RoleIDs, base) {
				continue
			}
			in := earn.Member{Tenure: now.Sub(m.joined(mem)), Brought: brought[mem.User.ID]}
			if err := m.earnFor(ctx, guild, mem, rules, roles, in, earned[mem.User.ID], each, now); err != nil {
				return err
			}
		}
		if len(mems) < page {
			return nil
		}
		after = mems[len(mems)-1].User.ID
	}
}

// earnFor holds mem to rules: their roles, then their invites.
func (m *Module) earnFor(ctx context.Context, guild snowflake.ID, mem discord.Member, rules []earn.Rule, roles map[string]snowflake.ID, in earn.Member, e store.Earned, each int, now time.Time) error {
	user := mem.User.ID
	gave := slices.Clone(e.Roles)
	for _, r := range rules {
		role, ok := roles[strings.ToLower(r.Role)]
		if r.Role == "" || !ok {
			continue
		}
		has, mine := slices.Contains(mem.RoleIDs, role), slices.Contains(gave, r.Role)
		switch holds := r.Holds(in); {
		case holds && !has:
			if m.setRole(ctx, guild, user, role, true) && !mine {
				gave = append(gave, r.Role)
			}
		case !holds && has && mine:
			if m.setRole(ctx, guild, user, role, false) {
				gave = slices.DeleteFunc(gave, func(n string) bool { return n == r.Role })
			}
		case !has && mine:
			// Taken away by someone else meanwhile.
			gave = slices.DeleteFunc(gave, func(n string) bool { return n == r.Role })
		}
	}
	if !slices.Equal(gave, e.Roles) {
		if err := m.store.SetRoles(ctx, guild, user, gave); err != nil {
			return err
		}
	}
	r, ok := earn.Pace(rules, in)
	if !ok || each == 0 || now.Sub(e.Last) < r.Every {
		return nil
	}
	left, err := m.store.Left(ctx, guild, user, now, each+e.Invites)
	if err != nil || left >= r.Hold {
		return err
	}
	return m.store.Earn(ctx, guild, user, now)
}

// setRole gives user role in guild, or takes it away, and says whether it
// was done; what fails is logged, and the next sweep tries again.
func (m *Module) setRole(ctx context.Context, guild, user, role snowflake.ID, give bool) bool {
	if err := m.guard.Allow(guild, guard.RoleEarn); err != nil {
		m.log.Warn("giving an earned role", "guild", guild, "err", err)
		return false
	}
	var err error
	if give {
		err = m.discord.Rest().AddMemberRole(guild, user, role, rest.WithCtx(ctx), rest.WithReason("cygnet: earned by the server's rules"))
	} else {
		err = m.discord.Rest().RemoveMemberRole(guild, user, role, rest.WithCtx(ctx), rest.WithReason("cygnet: no longer earned by the server's rules"))
	}
	m.guard.Report(guild, struggling(err))
	if err != nil {
		m.log.Warn("giving an earned role", "guild", guild, "err", err)
	}
	return err == nil
}

// next is the nearest role user can earn in guild by bringing people in,
// as a line for their panel, or "" for none.
func (m *Module) next(ctx context.Context, guild, user snowflake.ID, now time.Time) (string, error) {
	if m.rules == nil || len(m.rules(guild)) == 0 {
		return "", nil
	}
	mem, err := m.member(ctx, guild, user)
	if err != nil || mem == nil {
		return "", err
	}
	brought, err := m.store.Brought(ctx, guild)
	if err != nil {
		return "", err
	}
	return earn.Next(m.rules(guild), earn.Member{Tenure: now.Sub(m.joined(*mem)), Brought: brought[user]}), nil
}
