package launch

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/snowflake/v2"

	"github.com/6586x57890143/cygnet/internal/core"
	"github.com/6586x57890143/cygnet/internal/store"
)

// lobbyID is the lobby card's "join the line" button, which provision
// posts in a layout's lobby: someone already in the server gets on its
// launch's line from Discord, with no sign in and nothing to open. It asks
// why they want in on whyID's form first.
const (
	lobbyID = "launch-lobby"
	whyID   = "launch-why"
	// whyMin and whyMax bound the note, in characters.
	whyMin, whyMax = 10, 300
)

// minAge is how old a Discord account has to be to get on a line, as on
// cygnet.lol.
const minAge = 30 * 24 * time.Hour

// lobbyLaunch is the launch of the server a lobby press came from, refused
// as a member reads it when there's none, and whether user may join it.
func (m *Module) lobbyLaunch(ctx context.Context, guild *snowflake.ID, user snowflake.ID) (store.Launch, error) {
	if guild == nil {
		return store.Launch{}, core.Tell("that button works in the server it's in")
	}
	if m.store == nil {
		return store.Launch{}, core.Tell("cygnet keeps no line here just now; ask an admin")
	}
	l, err := m.store.Of(ctx, *guild)
	if errors.Is(err, store.ErrNoLaunch) {
		return l, core.Tell("this server has no line to join")
	}
	if err != nil {
		return l, err
	}
	if m.now().Sub(user.Time()) < minAge {
		return l, core.Tell("your discord account has to be 30 days old to join the line")
	}
	return l, nil
}

// standing is where user stands on l's line, as they're told it, or "" if
// they aren't on it.
func (m *Module) standing(ctx context.Context, l store.Launch, user snowflake.ID) (string, error) {
	p, err := m.store.Where(ctx, l.Name, user, m.now())
	switch {
	case errors.Is(err, store.ErrNotOnList):
		return "", nil
	case err != nil:
		return "", err
	case !p.Admitted.IsZero():
		return "✓ you're let in; cygnet gives you your role within a minute or two", nil
	case p.Rank > 0:
		return fmt.Sprintf("▸ you're on the line already, #%d in line\n-# you're let in once you've waited a day, in the order people joined", p.Rank), nil
	}
	return "▸ you're on the line already, with whoever brought you in", nil
}

// lobby is someone in the lobby pressing join the line: told where they
// stand if they're on it, or asked why they want in.
func (m *Module) lobby(ctx context.Context, e *events.ComponentInteractionCreate) error {
	l, err := m.lobbyLaunch(ctx, e.GuildID(), e.User().ID)
	if err != nil {
		return err
	}
	say, err := m.standing(ctx, l, e.User().ID)
	if err != nil {
		return err
	}
	if say != "" {
		return e.CreateMessage(discord.MessageCreate{Content: say, Flags: discord.MessageFlagEphemeral, AllowedMentions: core.NoPings()})
	}
	if l.Stage == store.StageClosed {
		return core.Tell("the line is closed just now")
	}
	return e.Modal(discord.ModalCreate{
		CustomID: whyID,
		Title:    "join the line",
		Components: []discord.LayoutComponent{
			discord.NewLabel("why do you want in", discord.TextInputComponent{
				CustomID: "why", Style: discord.TextInputStyleParagraph, Required: true, MinLength: new(whyMin), MaxLength: whyMax,
				Placeholder: "a line or two about you; the admins read it",
			}),
		},
	})
}

// joined is the lobby's form sent: they're on the line, and the staff
// channel reads why they want in. The note goes only there; cygnet doesn't
// keep it. The valve lets them in once they've waited (letInside).
func (m *Module) joined(ctx context.Context, e *events.ModalSubmitInteractionCreate) error {
	user := e.User().ID
	l, err := m.lobbyLaunch(ctx, e.GuildID(), user)
	if err != nil {
		return err
	}
	why := strings.TrimSpace(e.Data.Text("why"))
	if n := utf8.RuneCountInString(why); n < whyMin || n > whyMax {
		return core.Tell(fmt.Sprintf("say why you want in in %d to %d characters", whyMin, whyMax))
	}
	say, err := m.standing(ctx, l, user)
	if err != nil {
		return err
	}
	if say == "" {
		place, err := m.store.Join(ctx, l.Name, user, "", nil, m.now())
		switch {
		case errors.Is(err, store.ErrClosed):
			return core.Tell("the line is closed just now")
		case err != nil:
			return err
		}
		m.announce(l.Name, user, "from the lobby card", why)
		say = fmt.Sprintf("✓ you're on the line at #%d\n-# you're let in once you've waited a day, in the order people joined; there's nothing else to do", place)
	}
	return e.CreateMessage(discord.MessageCreate{Content: say, Flags: discord.MessageFlagEphemeral, AllowedMentions: core.NoPings()})
}
