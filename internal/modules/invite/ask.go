package invite

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"github.com/6586x57890143/cygnet/internal/brand"
	"github.com/6586x57890143/cygnet/internal/core"
	"github.com/6586x57890143/cygnet/internal/guard"
	"github.com/6586x57890143/cygnet/internal/store"
)

// Asking someone inside: the lobby card's button (provision posts it as
// "invite-ask") opens a pick of who to ask, "invite-ask:who:<guild>";
// cygnet sends them a dm with "invite-ask:yes:<guild>:<asker>" and
// "invite-ask:no:<guild>:<asker>". A yes spends one of their links on the
// asker, who is in the server already, so cygnet traces them to it and
// gives them the base role there and then: nobody opens a page.
const (
	askID = "invite-ask"
	// askEvery is how often someone may ask: once someone's been asked,
	// they get time to answer before anyone else is.
	askEvery = 10 * time.Minute
)

// ask runs the asking: the pick, the dm and its answer.
func (m *Module) ask(ctx context.Context, e *events.ComponentInteractionCreate) error {
	parts := strings.Split(e.Data.CustomID(), ":")
	switch {
	case len(parts) == 1:
		return m.askWho(ctx, e)
	case len(parts) == 3 && parts[1] == "who":
		return m.askThem(ctx, e, parts[2])
	case len(parts) == 4 && (parts[1] == "yes" || parts[1] == "no"):
		return m.answer(ctx, e, parts[1] == "yes", parts[2], parts[3])
	}
	return core.Tell("that card is from an older cygnet; ask an admin to post it again")
}

// lobby is the server an ask is for and its base role, refusing one that
// lets everyone in or has /invite off.
func (m *Module) lobby(ctx context.Context, raw string) (discord.Guild, snowflake.ID, error) {
	id, err := snowflake.Parse(raw)
	if err != nil {
		return discord.Guild{}, 0, core.Tell("that card is from an older cygnet; ask an admin to post it again")
	}
	g, ok := m.guild(id)
	switch {
	case !ok:
		return g, 0, core.Tell("cygnet isn't in that server anymore")
	case !m.on(g.ID):
		return g, 0, core.Tell("invite is off in that server")
	}
	role, err := m.baseRole(ctx, g.ID)
	if err == nil && role == 0 {
		err = core.Tell("this server lets everyone in, so there's nobody to ask")
	}
	return g, role, err
}

// askWho is the lobby card's button: who do you know inside.
func (m *Module) askWho(ctx context.Context, e *events.ComponentInteractionCreate) error {
	if e.GuildID() == nil || e.Member() == nil {
		return core.Tell("that button works in the server it's in")
	}
	g, role, err := m.lobby(ctx, e.GuildID().String())
	if err != nil {
		return err
	}
	if slices.Contains(e.Member().RoleIDs, role) {
		return core.Tell("you're in already")
	}
	card := brand.Card(brand.ColorInfo, "invite", g.Name, "▸ who do you know inside\n-# cygnet asks them for you in a dm, and they can say yes or no",
		discord.NewActionRow(discord.NewUserSelectMenu(askID+":who:"+g.ID.String(), "pick someone")))
	return e.CreateMessage(discord.MessageCreate{
		Components: []discord.LayoutComponent{card}, Flags: discord.MessageFlagEphemeral | discord.MessageFlagIsComponentsV2, AllowedMentions: core.NoPings(),
	})
}

// askThem sends who the asker picked a dm asking them to let the asker in.
func (m *Module) askThem(ctx context.Context, e *events.ComponentInteractionCreate, raw string) error {
	g, role, err := m.lobby(ctx, raw)
	if err != nil {
		return err
	}
	d, ok := e.Data.(discord.UserSelectMenuInteractionData)
	if !ok || len(d.Values) != 1 {
		return core.Tell("pick someone")
	}
	asker, them := e.User(), d.Values[0]
	if u, ok := d.Resolved.Users[them]; ok && u.Bot {
		return core.Tell("pick a person, not a bot")
	}
	if them == asker.ID {
		return core.Tell("pick someone other than you")
	}
	if at, ok := m.asks.Load(asker.ID); ok && m.now().Sub(at.(time.Time)) < askEvery {
		return core.Tell("you asked someone a moment ago; give them a few minutes to answer")
	}
	mem, err := m.member(ctx, g.ID, them)
	if err != nil {
		return err
	}
	if mem == nil || !slices.Contains(mem.RoleIDs, role) {
		return core.Tell(fmt.Sprintf("<@%d> isn't inside; pick someone who is", them))
	}
	if err := m.guard.Allow(g.ID, guard.MessageSend); err != nil {
		return core.Tell("too many asks here just now; try again in a few minutes")
	}
	r := m.discord.Rest()
	ch, err := r.CreateDMChannel(them, rest.WithCtx(ctx))
	if err == nil {
		card := brand.Card(brand.ColorInfo, "invite", g.Name,
			fmt.Sprintf("▸ **%s** (<@%d>) is in the lobby and asks you to let them in\n-# yes spends one of your links here and lets them in now; not now tells them nothing", asker.EffectiveName(), asker.ID),
			discord.NewActionRow(
				discord.NewPrimaryButton("let them in", fmt.Sprintf("%s:yes:%s:%s", askID, g.ID, asker.ID)),
				discord.NewSecondaryButton("not now", fmt.Sprintf("%s:no:%s:%s", askID, g.ID, asker.ID)),
			))
		_, err = r.CreateMessage(ch.ID(), discord.MessageCreate{
			Components: []discord.LayoutComponent{card}, Flags: discord.MessageFlagIsComponentsV2, AllowedMentions: core.NoPings(),
		}, rest.WithCtx(ctx))
	}
	m.guard.Report(g.ID, struggling(err))
	if rest.IsJSONErrorCode(err, rest.JSONErrorCodeCannotSendMessagesToThisUser) {
		return core.Tell(fmt.Sprintf("<@%d> doesn't take dms from cygnet; ask them yourself, or someone else", them))
	}
	if err != nil {
		return err
	}
	m.asks.Store(asker.ID, m.now())
	card := brand.Card(brand.ColorOK, "invite", g.Name, fmt.Sprintf("✓ asked <@%d>\n-# when they say yes cygnet lets you in here", them))
	return e.UpdateMessage(discord.NewMessageUpdateV2(card).WithAllowedMentions(core.NoPings()))
}

// answer is whoever was asked saying yes or not now, from their dm. A yes
// spends one of their links on the asker and lets them in.
func (m *Module) answer(ctx context.Context, e *events.ComponentInteractionCreate, yes bool, rawGuild, rawAsker string) error {
	g, role, err := m.lobby(ctx, rawGuild)
	if err != nil {
		return err
	}
	asker, err := snowflake.Parse(rawAsker)
	if err != nil {
		return core.Tell("that card is from an older cygnet")
	}
	say := func(color int, text string) error {
		card := brand.Card(color, "invite", g.Name, text)
		return e.UpdateMessage(discord.NewMessageUpdateV2(card).WithAllowedMentions(core.NoPings()))
	}
	if !yes {
		return say(brand.ColorInfo, fmt.Sprintf("✓ not now; <@%d> isn't told", asker))
	}
	giver := e.User().ID
	mine, err := m.member(ctx, g.ID, giver)
	if err != nil {
		return err
	}
	if mine == nil || !slices.Contains(mine.RoleIDs, role) {
		return core.Tell("you're not inside that server anymore")
	}
	theirs, err := m.member(ctx, g.ID, asker)
	switch {
	case err != nil:
		return err
	case theirs == nil:
		return say(brand.ColorInfo, fmt.Sprintf("▸ <@%d> left the server, so there's nobody to let in", asker))
	case slices.Contains(theirs.RoleIDs, role):
		return say(brand.ColorOK, fmt.Sprintf("✓ <@%d> is in already", asker))
	}
	limit := -1
	if g.OwnerID != giver {
		if limit, err = m.store.Each(ctx, g.ID); err != nil {
			return err
		}
	}
	_, hash := newCode()
	now := m.now()
	if err := m.store.Mint(ctx, hash, g.ID, giver, now, now.Add(life), limit); err != nil {
		if errors.Is(err, store.ErrNoneLeft) {
			return core.Tell("you have no links left to give here; one comes back when a link of yours runs out unused or you take it back")
		}
		return err
	}
	c, err := m.store.Spend(ctx, hash, asker, now)
	if err != nil {
		return err
	}
	// They hold another way in already: that one lets them in, and this
	// link goes back to its giver.
	if !bytes.Equal(c.Hash, hash) {
		if _, err := m.store.Revoke(ctx, hash, giver, now); err != nil {
			return err
		}
	}
	m.arrive(ctx, g.ID, asker, m.joined(*theirs))
	return say(brand.ColorOK, fmt.Sprintf("✓ you let <@%d> in\n-# it's one of your links, and /invite shows it", asker))
}
