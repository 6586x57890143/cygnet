// Package provision is how cygnet sets a server up for the flock. /provision
// opens one panel, and everything is done from it: the fleet card, which
// is every linked bird, read from its own manifest, checked against what it
// holds in this server, with the one button that fixes it; a compiled-in
// layout previewed as a diff against the server and applied by it; and how
// far cygnet goes on her own when the server drifts from it.
package provision

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/gateway"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"github.com/6586x57890143/cygnet/internal/brand"
	"github.com/6586x57890143/cygnet/internal/core"
	"github.com/6586x57890143/cygnet/internal/earn"
	"github.com/6586x57890143/cygnet/internal/guard"
	"github.com/6586x57890143/cygnet/internal/hub"
	"github.com/6586x57890143/cygnet/internal/intents"
	"github.com/6586x57890143/cygnet/link"
)

// Fleet is the hub as provision uses it: who is linked, and a call to one
// of them. Nil when the hub is off.
type Fleet interface {
	Fleet() []hub.Bird
	Call(ctx context.Context, method string, in, out any) error
}

// ask bounds a bird's manifest call, inside the response window.
const ask = 1500 * time.Millisecond

const refresh = "provision-fleet"

type Module struct {
	fleet Fleet
	// want is what cygnet's own running modules declare, read on each card.
	want  func() discord.Permissions
	admin func(discord.Interaction) bool
	guard *guard.Guard
	// applying is each guild with a layout being applied, one at a time.
	applying sync.Map
	// running is the applies in flight, for a test to wait on.
	running sync.WaitGroup

	// kept is each provisioned guild's Kept; save keeps one past a restart.
	kept sync.Map
	save func(context.Context, snowflake.ID, Kept) error
	log  *slog.Logger
	// timers is each guild's pending drift check, posted the digest of the
	// drift last reported there, so one drift is reported once.
	timers, posted sync.Map
	settle         time.Duration

	// live is the fleet cards that tick themselves off as birds join.
	live live
	// grants is what answering the birds' refusals keeps.
	grants granting
}

func New(fleet Fleet, want func() discord.Permissions, admin func(discord.Interaction) bool, g *guard.Guard) *Module {
	return &Module{fleet: fleet, want: want, admin: admin, guard: g, settle: settle}
}

func (*Module) Name() string { return "provision" }

// Want is guilds, and server members if the portal grants it, so a fleet
// card ticks itself off as each bird joins.
func (*Module) Want() intents.Want {
	return intents.Want{Required: gateway.IntentGuilds, Optional: gateway.IntentGuildMembers}
}

// Perms is what applying every compiled-in layout takes: roles, channels
// and each permission a layout hands out, which Discord lets cygnet grant
// only if she holds it.
func (*Module) Perms() discord.Permissions {
	var p discord.Permissions
	for _, l := range layouts {
		p |= needs(l)
	}
	return p
}

func (*Module) Help() core.Help {
	return core.Help{
		Color: brand.ColorPrimary,
		Line:  "sets this server up for the flock",
		About: "/provision opens a panel: the layout this server keeps and how far cygnet goes when it drifts, with the way to everything else. layout shows what a layout would change here before anything happens: roles, channels, who may post where, birds included, and what someone joining is asked. onboarding needs a community server and manage server for cygnet. apply makes exactly those changes and leaves whatever the layout doesn't name alone, and every role gets its colour. start fresh also takes away whatever the layout doesn't name: replace deletes it, archive keeps the old channels hidden in an archive category, and nothing goes before you confirm what goes. fleet shows every bird linked to her, whether it's in this server, whether it holds what it asks for and which channels shut it out, with a button that adds it, grants the rest or lets it back in. once a layout is applied she keeps an eye on it, and when the server drifts she says so in the layout's staff channel. the panel sets how far she goes: watch only says so, propose adds a button to put it back, and act puts it back and then says what she did. a change made on purpose can be left alone from the report: she stops making it here, the panel lists what's left alone, and forget them hands it back to her. start fresh forgets them too. a layout with a picker (weiss asks where members are from) has a button on the panel that posts its card in the channel it names: members pick their role there, pick again to change it or clear it. a layout with a lobby (weiss) posts its lobby card with it: the server's picture, its ways in for whoever isn't let in yet and the picker again. weiss is for adults, so the card asks first: 18 or older is shown the ways in, and under 18 is asked once more and then banned",
	}
}

func (m *Module) Commands() []core.Command {
	return []core.Command{{
		Create: discord.SlashCommandCreate{
			Name:        "provision",
			Description: "set this server up for the flock",
			Contexts:    []discord.InteractionContextType{discord.InteractionContextTypeGuild},
		},
		Tier: core.Admin,
		Run:  m.open,
	}}
}

func (m *Module) Components() []core.Component {
	return []core.Component{{ID: refresh, Run: m.again}, {ID: previewID, Run: m.previewAgain}, {ID: applyID, Run: m.applyPressed}, {ID: confirmID, Run: m.confirmPressed}, {ID: homeID, Run: m.home}, {ID: leaveID, Run: m.leavePressed}, {ID: grantID, Run: m.grantPressed}, {ID: openID, Run: m.openPressed}, {ID: chooseID, Run: m.choosePressed}, {ID: ageID, Run: m.agePressed}}
}

// again redraws the card in place, for whoever may run /provision.
func (m *Module) again(ctx context.Context, e *events.ComponentInteractionCreate) error {
	if e.GuildID() == nil || !m.admin(e) {
		return core.Tell("only this server's admins can use /provision")
	}
	card := m.card(ctx, e.Client().Rest, *e.GuildID(), e.ApplicationID())
	if err := e.UpdateMessage(discord.NewMessageUpdateV2(card).WithAllowedMentions(core.NoPings())); err != nil {
		return err
	}
	m.live.open(*e.GuildID(), e.ApplicationID(), e.Token(), time.Now())
	return nil
}

// Base is the role, by name, a join cygnet traces into guild is given: the
// base of the layout she keeps there, or "" for none.
func (m *Module) Base(guild snowflake.ID) string {
	return m.keeps(guild).Base
}

// Earn is what members let into guild earn: the rules of the layout she
// keeps there, or none.
func (m *Module) Earn(guild snowflake.ID) []earn.Rule {
	return m.keeps(guild).Earn
}

// keeps is the layout cygnet keeps guild to, or the zero one.
func (m *Module) keeps(guild snowflake.ID) Layout {
	v, ok := m.kept.Load(guild)
	if !ok {
		return Layout{}
	}
	l, _ := layout(v.(Kept).Layout)
	return l
}

// Rest is what the card reads from Discord.
type Rest interface {
	GetRoles(guildID snowflake.ID, opts ...rest.RequestOpt) ([]discord.Role, error)
	GetMember(guildID, userID snowflake.ID, opts ...rest.RequestOpt) (*discord.Member, error)
	GetGuildChannels(guildID snowflake.ID, opts ...rest.RequestOpt) ([]discord.GuildChannel, error)
}

// card reads cygnet and every linked bird as guild sees them, at once.
func (m *Module) card(ctx context.Context, r Rest, guild, self snowflake.ID) discord.ContainerComponent {
	roles, rolesErr := r.GetRoles(guild, rest.WithCtx(ctx))
	// Read once for every bird: which channels shut one out. Without them
	// the card still says what each holds server wide.
	channels, chansErr := r.GetGuildChannels(guild, rest.WithCtx(ctx))
	birds := []row{{Name: "cygnet", Build: core.Revision(), App: self, Want: m.want()}}
	if m.fleet != nil {
		for _, b := range m.fleet.Fleet() {
			birds = append(birds, row{Name: b.Name, Build: b.Build})
		}
	}
	var wg sync.WaitGroup
	for i := range birds {
		wg.Go(func() {
			b := &birds[i]
			if i > 0 {
				b.manifest(ctx, m.fleet)
			}
			if b.Err == "" && rolesErr == nil {
				b.member(ctx, r, guild, roles)
			}
			if b.In && b.Err == "" && chansErr == nil {
				b.Shut = shutOut(guild, roles, channels, b.App, b.Roles, botRole(roles, b.App), b.Want)
			}
		})
	}
	wg.Wait()
	if rolesErr != nil {
		for i := range birds {
			if birds[i].Err == "" {
				birds[i].Err = "couldn't read this server's roles"
			}
		}
	}
	return render(guild, birds, m.fleet != nil, m.hearing(self))
}

// row is one bird as a server sees it.
type row struct {
	Name, Build string
	App         snowflake.ID
	In          bool
	Have, Want  discord.Permissions
	// Wants is the intents its modules ask for, and Intents the ones it
	// identified with: the difference waits on its portal.
	Wants, Intents gateway.Intents
	// Err is why it couldn't be read, in a member's words.
	Err string
	// Roles is the roles it holds here, and Shut the channels that take
	// from it what it holds server wide.
	Roles []snowflake.ID
	Shut  []shut
}

func (b *row) manifest(ctx context.Context, f Fleet) {
	ctx, cancel := context.WithTimeout(ctx, ask)
	defer cancel()
	var mf link.Manifest
	if err := f.Call(ctx, b.Name+"."+link.ManifestMethod, nil, &mf); err != nil {
		b.Err = "didn't say what it needs: " + reason(err)
		return
	}
	app, err := snowflake.Parse(mf.App)
	if err != nil {
		b.Err = "its build doesn't say which app it is yet"
		return
	}
	want, err := strconv.ParseInt(mf.Perms, 10, 64)
	if err != nil {
		b.Err = "it sent permissions that don't read as a number"
		return
	}
	b.App, b.Want = app, discord.Permissions(want)
	b.Wants, b.Intents = gateway.Intents(mf.Wants), gateway.Intents(mf.Intents)
	if mf.Build != "" {
		b.Build = mf.Build
	}
}

func (b *row) member(ctx context.Context, r Rest, guild snowflake.ID, roles []discord.Role) {
	mem, err := r.GetMember(guild, b.App, rest.WithCtx(ctx))
	switch {
	case isUnknownMember(err):
		return
	case err != nil:
		b.Err = "couldn't look it up here"
		return
	}
	b.In, b.Have, b.Roles = true, permsOf(guild, roles, mem.RoleIDs), mem.RoleIDs
}

func isUnknownMember(err error) bool {
	re, ok := errors.AsType[*rest.Error](err)
	return ok && re.Code == rest.JSONErrorCodeUnknownMember
}

// reason is a call's error code as a member reads it.
func reason(err error) string {
	var le *link.Error
	if errors.As(err, &le) {
		switch le.Code {
		case link.Offline:
			return "it's not linked right now"
		case link.Timeout:
			return "it took too long to answer"
		case link.Busy:
			return "it's busy or still starting"
		case link.Invalid:
			return "its build doesn't serve a manifest yet"
		}
	}
	return "something went wrong asking"
}

// permsOf is what a member holds server wide: @everyone's (the role whose
// ID is the guild's) and each of its roles', all of them under
// Administrator.
//
// A channel's overwrites can still take one away: shutOut finds where.
func permsOf(guild snowflake.ID, roles []discord.Role, has []snowflake.ID) discord.Permissions {
	var p discord.Permissions
	for _, r := range roles {
		if r.ID == guild || slices.Contains(has, r.ID) {
			p |= r.Permissions
		}
	}
	if p.Has(discord.PermissionAdministrator) {
		return discord.PermissionsAll
	}
	return p
}

// render is the card: one line a bird, the fix for each as a button.
func render(guild snowflake.ID, birds []row, hubOn bool, notes ...discord.ContainerSubComponent) discord.ContainerComponent {
	color := brand.ColorOK
	var lines []string
	var fix []discord.ActionRowSubComponent
	for _, b := range birds {
		head := "**" + b.Name + "**"
		if b.Build != "" {
			head += " · `" + b.Build + "`"
		}
		missing := b.Want &^ b.Have
		switch {
		case b.Err != "":
			color = brand.ColorError
			lines = append(lines, "✗ "+head+"\n-# "+b.Err)
		case !b.In:
			color = worse(color, brand.ColorWarn)
			lines = append(lines, "▸ "+head+"\n-# not in this server yet")
			fix = append(fix, discord.NewLinkButton("add "+b.Name, install(b.App, b.Want, guild)))
		case missing != 0:
			color = worse(color, brand.ColorWarn)
			lines = append(lines, "! "+head+"\n-# missing "+names(missing))
			fix = append(fix, discord.NewLinkButton("grant "+b.Name, install(b.App, b.Want, guild)))
		default:
			lines = append(lines, "✓ "+head+"\n-# "+holds(b.Want))
		}
		// A channel that takes away what the bird holds server wide: a
		// button lets it back in everywhere. cygnet can't open a channel to
		// herself that she can't see; the card says so for a person to do.
		if len(b.Shut) > 0 {
			color = worse(color, brand.ColorWarn)
			at := len(lines) - 1
			lines[at] = strings.Replace(lines[at], "✓ ", "! ", 1) + "\n" + shutLine(b.Shut)
			if b.Name != cygnet {
				fix = append(fix, discord.NewPrimaryButton("let "+b.Name+" in", openID+":"+b.Name))
			}
		}
		// Only a person can switch a privileged intent on, in the bird's
		// own portal: the card says which and links there.
		if gap := b.Wants &^ b.Intents; gap != 0 && b.Err == "" {
			color = worse(color, brand.ColorWarn)
			lines[len(lines)-1] += "\n-# its portal hasn't granted " + intentNames(gap)
			fix = append(fix, discord.NewLinkButton(b.Name+" portal", "https://discord.com/developers/applications/"+b.App.String()+"/bot"))
		}
	}
	if !hubOn {
		color = worse(color, brand.ColorWarn)
		lines = append(lines, "-# the hub is off, so no other bird can show up here")
	}
	body := strings.Join(lines, "\n")
	extra := append(notes, discord.NewSeparator(discord.SeparatorSpacingSizeSmall))
	for len(fix) > 4 {
		extra = append(extra, discord.NewActionRow(fix[:5]...))
		fix = fix[5:]
	}
	extra = append(extra, discord.NewActionRow(append(fix, discord.NewSecondaryButton("check again", refresh))...))
	return withBack(brand.Card(color, "provision", "fleet", body, extra...))
}

// intentNames is the privileged intents in g, the only ones a portal
// holds back, as the portal names them.
func intentNames(g gateway.Intents) string {
	var out []string
	for _, i := range []struct {
		bit  gateway.Intents
		name string
	}{{gateway.IntentGuildMembers, "server members"}, {gateway.IntentGuildPresences, "presence"}, {gateway.IntentMessageContent, "message content"}} {
		if g.Has(i.bit) {
			out = append(out, i.name)
		}
	}
	if len(out) == 0 {
		return "an intent it asks for"
	}
	return strings.Join(out, ", ")
}

// worse keeps whichever mood says more is wrong.
func worse(a, b int) int {
	rank := map[int]int{brand.ColorOK: 0, brand.ColorWarn: 1, brand.ColorError: 2}
	if rank[b] > rank[a] {
		return b
	}
	return a
}

func holds(want discord.Permissions) string {
	if want == 0 {
		return "asks for nothing and has it"
	}
	n := 0
	for bit := range 64 {
		if want&(1<<bit) != 0 {
			n++
		}
	}
	if n == 1 {
		return "has the one permission it asks for"
	}
	return fmt.Sprintf("has all %d permissions it asks for", n)
}

// names lists permissions lowercase, in bit order, so a card reads the same
// every time.
func names(p discord.Permissions) string {
	var out []string
	for bit := range 64 {
		one := discord.Permissions(1) << bit
		if p&one != 0 {
			out = append(out, strings.ToLower(one.String()))
		}
	}
	return strings.Join(out, ", ")
}

// install is the bird's own install link for this server, asking for what
// it declares. For a bird already here, Discord applies the new permissions
// to its role.
func install(app snowflake.ID, want discord.Permissions, guild snowflake.ID) string {
	return fmt.Sprintf("https://discord.com/oauth2/authorize?client_id=%s&scope=bot+applications.commands&permissions=%d&guild_id=%s&disable_guild_select=true", app, want, guild)
}
