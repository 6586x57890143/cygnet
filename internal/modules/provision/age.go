package provision

import (
	"context"
	"strings"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"

	"github.com/6586x57890143/cygnet/internal/brand"
	"github.com/6586x57890143/cygnet/internal/core"
	"github.com/6586x57890143/cygnet/internal/guard"
)

// ageID is an adults only lobby's age question: "provision-age:<layout>:adult"
// shows the ways in, "provision-age:<layout>:minor" asks them to confirm and
// "provision-age:<layout>:ban" bans them, since the server is 18+.
const ageID = "provision-age"

// ways is the lobby's ways in, launch's and invite's buttons.
func ways() discord.ActionRowComponent {
	return discord.NewActionRow(discord.NewPrimaryButton("join the line", joinLineID), discord.NewSecondaryButton("ask someone inside", askID))
}

// age is the age question on an adults only lobby card.
func age(l string) discord.ActionRowComponent {
	return discord.NewActionRow(
		discord.NewPrimaryButton("i'm under 18", ageID+":"+l+":minor"),
		discord.NewSecondaryButton("i'm 18 or older", ageID+":"+l+":adult"),
	)
}

// agePressed answers the lobby's age question: 18 or older is shown the
// ways in, under 18 is asked to be sure and then banned.
func (m *Module) agePressed(ctx context.Context, e *events.ComponentInteractionCreate) error {
	parts := strings.Split(e.Data.CustomID(), ":")
	if e.GuildID() == nil || e.Member() == nil || len(parts) != 3 {
		return core.Tell("that card is from an older cygnet; ask an admin to post it again")
	}
	l, ok := layout(parts[1])
	if !ok || l.Lobby == nil || !l.Lobby.Adults {
		return core.Tell("that card is from an older cygnet; ask an admin to post it again")
	}
	reply := func(color int, body string, rows ...discord.ContainerSubComponent) error {
		card := brand.Card(color, "provision", "", body, rows...)
		return e.CreateMessage(discord.MessageCreate{
			Components: []discord.LayoutComponent{card}, Flags: discord.MessageFlagEphemeral | discord.MessageFlagIsComponentsV2, AllowedMentions: core.NoPings(),
		})
	}
	switch parts[2] {
	case "adult":
		return reply(brand.ColorInfo, "▸ how do you want in\n-# join the line and you're let in after a day, or ask someone you know inside to let you in now", ways())
	case "minor":
		return reply(brand.ColorWarn, "! this server is for adults only, so cygnet bans anyone under 18 from it\n-# if you pressed that by mistake, press 18 or older instead",
			discord.NewActionRow(
				discord.NewDangerButton("i'm under 18", ageID+":"+l.Name+":ban"),
				discord.NewSecondaryButton("i'm 18 or older", ageID+":"+l.Name+":adult"),
			))
	case "ban":
		guild, user := *e.GuildID(), e.User().ID
		// Mods see the lobby too; a press of theirs is a test, not an age.
		if e.Member().Permissions.Has(discord.PermissionAdministrator) || e.Member().Permissions.Has(discord.PermissionModerateMembers) {
			return core.Tell("you moderate here, so cygnet won't ban you")
		}
		if err := m.guard.Allow(guild, guard.MemberBan); err != nil {
			return core.Tell("cygnet is busy here just now; try again in a few minutes")
		}
		// Said first: once banned, they can't see the reply.
		if err := reply(brand.ColorInfo, "▸ this server is 18+, so you can't stay; take care"); err != nil {
			return err
		}
		err := e.Client().Rest.AddBan(guild, user, 0, rest.WithCtx(ctx), rest.WithReason("cygnet: said they're under 18 on the lobby card"))
		m.guard.Report(guild, struggling(err))
		return err
	}
	return core.Tell("that card is from an older cygnet; ask an admin to post it again")
}
