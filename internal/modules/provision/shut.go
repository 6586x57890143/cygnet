package provision

import (
	"context"
	"fmt"
	"strings"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"github.com/6586x57890143/cygnet/internal/core"
	"github.com/6586x57890143/cygnet/internal/guard"
	"github.com/6586x57890143/cygnet/link/perms"
)

// openID is the fleet card's button that lets a bird back into the
// channels that shut it out: "provision-open:<bird>".
const openID = "provision-open"

// serverOnly is what no channel overwrite gives or takes: a bird holds it
// server wide or not at all, so a channel never shuts it out of it.
const serverOnly = discord.PermissionAdministrator | discord.PermissionKickMembers | discord.PermissionBanMembers |
	discord.PermissionManageGuild | discord.PermissionViewAuditLog | discord.PermissionViewGuildInsights |
	discord.PermissionChangeNickname | discord.PermissionManageNicknames | discord.PermissionModerateMembers |
	discord.PermissionManageGuildExpressions | discord.PermissionCreateGuildExpressions

// shut is a channel that takes from a bird some of what it holds server
// wide, and the bird's role's overwrite there now, which a grant keeps.
type shut struct {
	id          snowflake.ID
	name        string
	lacks       discord.Permissions
	allow, deny discord.Permissions
}

// shutOut is every channel that takes from the member app (holding the
// roles has, its own being role) any of want that it holds server wide.
// The archive hides its channels on purpose and is left out.
func shutOut(guild snowflake.ID, roles []discord.Role, channels []discord.GuildChannel, app snowflake.ID, has []snowflake.ID, role snowflake.ID, want discord.Permissions) []shut {
	s := perms.Server{ID: guild.String()}
	for _, r := range roles {
		s.Roles = append(s.Roles, perms.Role{ID: r.ID.String(), Perms: perms.Permissions(r.Permissions)})
	}
	who := perms.Member{ID: app.String()}
	for _, id := range has {
		who.Roles = append(who.Roles, id.String())
	}
	want &= discord.Permissions(perms.Effective(s, who, nil)) &^ serverOnly
	archive := map[snowflake.ID]bool{}
	for _, c := range channels {
		if c.Type() == discord.ChannelTypeGuildCategory && c.Name() == archiveName {
			archive[c.ID()] = true
		}
	}
	var out []shut
	for _, c := range channels {
		if c.Type() == discord.ChannelTypeGuildCategory || (c.ParentID() != nil && archive[*c.ParentID()]) {
			continue
		}
		sh := shut{id: c.ID(), name: c.Name()}
		ows := []perms.Overwrite{}
		for _, o := range c.PermissionOverwrites() {
			switch o := o.(type) {
			case discord.RolePermissionOverwrite:
				ows = append(ows, perms.Overwrite{ID: o.RoleID.String(), Allow: perms.Permissions(o.Allow), Deny: perms.Permissions(o.Deny)})
				if o.RoleID == role {
					sh.allow, sh.deny = o.Allow, o.Deny
				}
			case discord.MemberPermissionOverwrite:
				ows = append(ows, perms.Overwrite{ID: o.UserID.String(), Member: true, Allow: perms.Permissions(o.Allow), Deny: perms.Permissions(o.Deny)})
			}
		}
		if sh.lacks = want &^ discord.Permissions(perms.Effective(s, who, ows)); sh.lacks != 0 {
			out = append(out, sh)
		}
	}
	return out
}

// botRole is the role Discord made for the bot app when it was added, or 0.
func botRole(roles []discord.Role, app snowflake.ID) snowflake.ID {
	for _, r := range roles {
		if r.Managed && r.Tags != nil && r.Tags.BotID != nil && *r.Tags.BotID == app {
			return r.ID
		}
	}
	return 0
}

// shutLine is a bird's shut channels as the fleet card says them.
func shutLine(sh []shut) string {
	var chans []string
	var lacks discord.Permissions
	for i, c := range sh {
		lacks |= c.lacks
		if i < 6 {
			chans = append(chans, "#"+bare(c.name))
		}
	}
	if len(sh) > 6 {
		chans = append(chans, fmt.Sprintf("and %d more", len(sh)-6))
	}
	return "-# shut out of " + count(len(sh), "channel") + ": " + strings.Join(chans, " ") + "\n-# missing there: " + names(lacks)
}

// openPressed lets a bird back into every channel that shuts it out: on
// each, its role's overwrite keeps what it had, allows what was taken and
// denies it no more. An admin presses it, as a refusal's grant.
func (m *Module) openPressed(ctx context.Context, e *events.ComponentInteractionCreate) error {
	if e.GuildID() == nil || !m.admin(e) {
		return core.Tell("only this server's admins can grant a bird permissions")
	}
	_, name, _ := strings.Cut(e.Data.CustomID(), ":")
	if m.fleet == nil || name == "" || name == cygnet {
		return core.Tell("that button is from an older cygnet; check the fleet card")
	}
	guild, r := *e.GuildID(), e.Client().Rest
	b := row{Name: name}
	if b.manifest(ctx, m.fleet); b.Err != "" {
		return core.Tell(name + " " + b.Err)
	}
	opts := rest.WithCtx(ctx)
	roles, err := r.GetRoles(guild, opts)
	if err != nil {
		return err
	}
	channels, err := r.GetGuildChannels(guild, opts)
	if err != nil {
		return err
	}
	mem, err := r.GetMember(guild, b.App, opts)
	if err != nil {
		return core.Tell(name + " isn't in this server; add it from the fleet card")
	}
	role := botRole(roles, b.App)
	if role == 0 {
		return core.Tell(name + " has no role here; add it again from the fleet card")
	}
	for _, sh := range shutOut(guild, roles, channels, b.App, mem.RoleIDs, role, b.Want) {
		if err := m.guard.Allow(guild, guard.ChannelEdit); err != nil {
			return err
		}
		allow, deny := sh.allow|sh.lacks, sh.deny&^sh.lacks
		err := r.UpdatePermissionOverwrite(sh.id, role, discord.RolePermissionOverwriteUpdate{Allow: &allow, Deny: &deny},
			opts, rest.WithReason("cygnet: "+name+" was shut out of this channel"))
		m.guard.Report(guild, struggling(err))
		if err != nil {
			return core.Tell("couldn't let " + name + " into #" + bare(sh.name) + ": " + refusal(err))
		}
	}
	card := m.card(ctx, r, guild, e.ApplicationID())
	return e.UpdateMessage(discord.NewMessageUpdateV2(card).WithAllowedMentions(core.NoPings()))
}
