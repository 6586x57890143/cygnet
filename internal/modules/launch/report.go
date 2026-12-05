package launch

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/snowflake/v2"

	"github.com/6586x57890143/cygnet/internal/brand"
	"github.com/6586x57890143/cygnet/internal/core"
	"github.com/6586x57890143/cygnet/internal/store"
)

// letInID is the button on a new arrival's card in the staff channel:
// "launch-letin:<launch>:<user>" lets them in by hand.
const letInID = "launch-letin"

// Report gives the module its way to the staff channel of the layout a
// server keeps: provision's Post, wired in main.
func (m *Module) Report(fn func(ctx context.Context, guild snowflake.ID, card discord.ContainerComponent) error) *Module {
	m.report = fn
	return m
}

// announce tells a launch's staff channel someone got on its line, how,
// and why they want in when they said (quoted, "" for none), with a button
// to let them in by hand. It runs on its own, so the join
// never waits on Discord; a card that can't be posted is logged.
func (m *Module) announce(launch string, user snowflake.ID, how, why string) {
	if m.report == nil {
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		l, err := m.store.Get(ctx, launch)
		if err != nil {
			m.log.Warn("announcing someone on the line", "launch", launch, "err", err)
			return
		}
		p, err := m.store.Where(ctx, launch, user, m.now())
		if err != nil {
			m.log.Warn("announcing someone on the line", "launch", launch, "err", err)
			return
		}
		facts := []string{how}
		if p.Sponsor != 0 && !store.Forgotten(p.Sponsor) {
			facts = append(facts, fmt.Sprintf("brought in by <@%d>", p.Sponsor))
		}
		if p.Here {
			facts = append(facts, "in the server already")
		}
		body := fmt.Sprintf("▸ <@%d> is #%d on the line\n-# %s", user, p.Place, strings.Join(facts, " · "))
		if why != "" {
			body += "\n> " + strings.ReplaceAll(why, "\n", "\n> ")
		}
		card := brand.Card(brand.ColorInfo, "launch", "new on the line", body,
			discord.NewActionRow(discord.NewPrimaryButton("let them in", fmt.Sprintf("%s:%s:%d", letInID, launch, user))))
		if err := m.report(ctx, l.Guild, card); err != nil {
			m.log.Warn("announcing someone on the line", "launch", launch, "err", err)
		}
	}()
}

// letIn is an admin pressing let them in on a new arrival's card: they're
// let in by hand, and, already in the server, given its base role now.
// Anyone else's page on cygnet.lol has their way in.
func (m *Module) letIn(ctx context.Context, e *events.ComponentInteractionCreate) error {
	parts := strings.Split(e.Data.CustomID(), ":")
	if e.GuildID() == nil || len(parts) != 3 {
		return core.Tell("that card is from an older cygnet")
	}
	if !m.admin(e) {
		return core.Tell("only this server's admins can let someone in")
	}
	user, err := snowflake.Parse(parts[2])
	if err != nil || m.store == nil {
		return core.Tell("that card is from an older cygnet")
	}
	l, err := m.store.Get(ctx, parts[1])
	if err != nil || l.Guild != *e.GuildID() {
		return core.Tell("that line isn't this server's anymore")
	}
	now := m.now()
	say := ""
	switch err := m.store.LetIn(ctx, l.Name, user, e.User().ID, now); {
	case errors.Is(err, store.ErrLetIn):
		say = fmt.Sprintf("✓ <@%d> was let in already", user)
	case errors.Is(err, store.ErrNotOnList):
		say = fmt.Sprintf("▸ <@%d> isn't on the line anymore", user)
	case err != nil:
		return err
	default:
		say = fmt.Sprintf("✓ <@%d> let <@%d> in", e.User().ID, user)
	}
	if p, err := m.store.Where(ctx, l.Name, user, now); err == nil && p.Here && m.door != nil {
		if _, _, err := m.door(ctx, l.Guild, user, ""); err != nil {
			return err
		}
	} else if err == nil && !p.Here {
		say += "\n-# they aren't in the server yet; their page on cygnet.lol has their way in"
	}
	card := brand.Card(brand.ColorOK, "launch", "new on the line", say)
	return e.UpdateMessage(discord.NewMessageUpdateV2(card).WithAllowedMentions(core.NoPings()))
}
