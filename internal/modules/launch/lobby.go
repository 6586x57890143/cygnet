package launch

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"

	"github.com/6586x57890143/cygnet/internal/core"
	"github.com/6586x57890143/cygnet/internal/store"
)

// lobbyID is the lobby card's "join the line" button, which provision
// posts in a layout's lobby: someone already in the server gets on its
// launch's line from Discord, with no sign in and nothing to open.
const lobbyID = "launch-lobby"

// minAge is how old a Discord account has to be to get on a line, as on
// cygnet.lol.
const minAge = 30 * 24 * time.Hour

// lobby is someone in the lobby pressing join the line: on the line of
// the server's launch, or told where they stand. When their wave comes the
// valve finds them in the server and lets them in (letInside).
func (m *Module) lobby(ctx context.Context, e *events.ComponentInteractionCreate) error {
	if e.GuildID() == nil {
		return core.Tell("that button works in the server it's in")
	}
	if m.store == nil {
		return core.Tell("cygnet keeps no line here just now; ask an admin")
	}
	l, err := m.store.Of(ctx, *e.GuildID())
	if errors.Is(err, store.ErrNoLaunch) {
		return core.Tell("this server has no line to join")
	}
	if err != nil {
		return err
	}
	user, now := e.User().ID, m.now()
	if now.Sub(user.Time()) < minAge {
		return core.Tell("your discord account has to be 30 days old to join the line")
	}
	say := ""
	switch p, err := m.store.Where(ctx, l.Name, user, now); {
	case err == nil && !p.Admitted.IsZero():
		say = "✓ your wave came; cygnet lets you in within a minute or two"
	case err == nil && p.Rank > 0:
		say = fmt.Sprintf("▸ you're on the line already, #%d in line\n-# when your wave comes cygnet lets you in here", p.Rank)
	case err == nil:
		say = "▸ you're on the line already, with whoever brought you in"
	case !errors.Is(err, store.ErrNotOnList):
		return err
	}
	if say == "" {
		place, err := m.store.Join(ctx, l.Name, user, "", nil, now)
		switch {
		case err == nil:
			m.announce(l.Name, user, "from the lobby card")
			say = fmt.Sprintf("✓ you're on the line at #%d\n-# when your wave comes cygnet lets you in here; there's nothing else to do", place)
		case errors.Is(err, store.ErrClosed) && l.Stage == store.StageOpen:
			return core.Tell("the line is closed now that the server is open; ask someone inside to let you in")
		case errors.Is(err, store.ErrClosed):
			return core.Tell("the line is closed just now")
		default:
			return err
		}
	}
	return e.CreateMessage(discord.MessageCreate{Content: say, Flags: discord.MessageFlagEphemeral, AllowedMentions: core.NoPings()})
}
