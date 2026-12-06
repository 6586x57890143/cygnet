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

// The buttons on a new arrival's card in the staff channel:
// "launch-letin:<launch>:<user>" lets them in by hand, and
// "launch-turnaway:<launch>:<user>" takes them off the line.
const (
	letInID    = "launch-letin"
	turnAwayID = "launch-turnaway"
)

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
			discord.NewActionRow(
				discord.NewPrimaryButton("let them in", fmt.Sprintf("%s:%s:%d", letInID, launch, user)),
				discord.NewSecondaryButton("turn them away", fmt.Sprintf("%s:%s:%d", turnAwayID, launch, user))))
		if err := m.report(ctx, l.Guild, card); err != nil {
			m.log.Warn("announcing someone on the line", "launch", launch, "err", err)
		}
	}()
}

// pressed reads an admin's press on a new arrival's card: the launch, of
// this server, and who it's about.
func (m *Module) pressed(ctx context.Context, e *events.ComponentInteractionCreate, doing string) (store.Launch, snowflake.ID, error) {
	parts := strings.Split(e.Data.CustomID(), ":")
	if e.GuildID() == nil || len(parts) != 3 {
		return store.Launch{}, 0, core.Tell("that card is from an older cygnet")
	}
	if !m.admin(e) {
		return store.Launch{}, 0, core.Tell("only this server's admins can " + doing)
	}
	user, err := snowflake.Parse(parts[2])
	if err != nil || m.store == nil {
		return store.Launch{}, 0, core.Tell("that card is from an older cygnet")
	}
	l, err := m.store.Get(ctx, parts[1])
	if err != nil || l.Guild != *e.GuildID() {
		return store.Launch{}, 0, core.Tell("that line isn't this server's anymore")
	}
	return l, user, nil
}

// letIn is an admin pressing let them in on a new arrival's card: they're
// let in by hand, and, already in the server, given its base role now.
// Anyone else's page on cygnet.lol has their way in.
func (m *Module) letIn(ctx context.Context, e *events.ComponentInteractionCreate) error {
	l, user, err := m.pressed(ctx, e, "let someone in")
	if err != nil {
		return err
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

// turnAway is an admin pressing turn them away on a new arrival's card:
// they're taken off the line before a wave lets them in. Nothing else
// happens to them; they can get on it again, and are posted again if they
// do.
func (m *Module) turnAway(ctx context.Context, e *events.ComponentInteractionCreate) error {
	l, user, err := m.pressed(ctx, e, "turn someone away")
	if err != nil {
		return err
	}
	say := ""
	switch err := m.store.TurnAway(ctx, l.Name, user, e.User().ID, m.now()); {
	case errors.Is(err, store.ErrLetIn):
		say = fmt.Sprintf("✓ <@%d> was let in already", user)
	case errors.Is(err, store.ErrNotOnList):
		say = fmt.Sprintf("▸ <@%d> isn't on the line anymore", user)
	case err != nil:
		return err
	default:
		say = fmt.Sprintf("✕ <@%d> turned <@%d> away\n-# off the line; if they get on it again, they're posted here again", e.User().ID, user)
	}
	card := brand.Card(brand.ColorInfo, "launch", "new on the line", say)
	return e.UpdateMessage(discord.NewMessageUpdateV2(card).WithAllowedMentions(core.NoPings()))
}
