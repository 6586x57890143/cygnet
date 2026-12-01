package provision

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"github.com/6586x57890143/cygnet/internal/brand"
	"github.com/6586x57890143/cygnet/internal/core"
	"github.com/6586x57890143/cygnet/internal/guard"
)

// A Picker is a card cygnet posts in a layout's channel where a member
// takes one of its roles for themself: picking another swaps it, clearing
// takes it off. Its roles are the layout's own, colourless, at the bottom.
type Picker struct {
	// Channel is where an admin posts it from the panel.
	Channel string
	Title   string
	About   string
	Choices []Choice
}

// Choice is one role on offer: its name, the emoji beside it and a line
// under it.
type Choice struct {
	Role, Emoji, Line string
}

// roles is the picker's choices as the layout's roles.
func (p *Picker) roles() []Role {
	var out []Role
	for _, c := range p.Choices {
		out = append(out, Role{Name: c.Role})
	}
	return out
}

// chooseID is a picker card's controls: "provision-choose:<layout>:<menu>"
// for each menu, "provision-choose:<layout>:clear" for the button.
const chooseID = "provision-choose"

// menu is how many choices one select holds: Discord's most.
const menu = 25

// card is the picker as layout l posts it.
func (p *Picker) card(l string) discord.ContainerComponent {
	var extra []discord.ContainerSubComponent
	for i := 0; i*menu < len(p.Choices); i++ {
		part := p.Choices[i*menu : min(len(p.Choices), (i+1)*menu)]
		opts := make([]discord.StringSelectMenuOption, len(part))
		for j, c := range part {
			opts[j] = discord.StringSelectMenuOption{Label: c.Role, Value: c.Role, Description: c.Line, Emoji: &discord.ComponentEmoji{Name: c.Emoji}}
		}
		place := part[0].Role + " to " + part[len(part)-1].Role
		extra = append(extra, discord.NewActionRow(discord.NewStringSelectMenu(chooseID+":"+l+":"+strconv.Itoa(i), place, opts...)))
	}
	extra = append(extra, discord.NewActionRow(discord.NewSecondaryButton("clear mine", chooseID+":"+l+":clear")))
	return brand.Card(brand.ColorPrimary, p.Title, "", p.About, extra...)
}

// choosePressed is a member picking on a picker card: the role they chose
// goes on and any other of the picker's comes off, or all of them come off
// for clear. Each change is one write through the guard.
func (m *Module) choosePressed(ctx context.Context, e *events.ComponentInteractionCreate) error {
	parts := strings.Split(e.Data.CustomID(), ":")
	if e.GuildID() == nil || e.Member() == nil || len(parts) != 3 {
		return core.Tell("that card is from an older cygnet; ask an admin to post it again")
	}
	l, ok := layout(parts[1])
	if !ok || l.Picker == nil {
		return core.Tell("that card is from an older cygnet; ask an admin to post it again")
	}
	chosen := ""
	if parts[2] != "clear" {
		v := e.StringSelectMenuInteractionData().Values
		if len(v) != 1 || !slices.ContainsFunc(l.Picker.Choices, func(c Choice) bool { return c.Role == v[0] }) {
			return core.Tell("pick one from the list")
		}
		chosen = v[0]
	}
	guild, user, r := *e.GuildID(), e.User().ID, e.Client().Rest
	opts := rest.WithCtx(ctx)
	roles, err := r.GetRoles(guild, opts)
	if err != nil {
		return err
	}
	ids := map[string]snowflake.ID{}
	for _, c := range l.Picker.Choices {
		for _, role := range roles {
			if strings.EqualFold(role.Name, c.Role) {
				ids[c.Role] = role.ID
			}
		}
	}
	if chosen != "" && ids[chosen] == 0 {
		return core.Tell("that role isn't here yet; ask an admin to apply the layout")
	}
	held := e.Member().RoleIDs
	write := func(add bool, id snowflake.ID) error {
		if err := m.guard.Allow(guild, guard.RolePick); err != nil {
			return core.Tell("too many picks here just now; try again in a few minutes")
		}
		why := rest.WithReason("cygnet: picked on the " + l.Picker.Title + " card")
		if add {
			err = r.AddMemberRole(guild, user, id, opts, why)
		} else {
			err = r.RemoveMemberRole(guild, user, id, opts, why)
		}
		m.guard.Report(guild, struggling(err))
		if err != nil {
			return core.Tell("couldn't change your role: " + refusal(err))
		}
		return nil
	}
	for name, id := range ids {
		if name != chosen && slices.Contains(held, id) {
			if err := write(false, id); err != nil {
				return err
			}
		}
	}
	say := "✓ cleared"
	if chosen != "" {
		if !slices.Contains(held, ids[chosen]) {
			if err := write(true, ids[chosen]); err != nil {
				return err
			}
		}
		say = "✓ you're **" + chosen + "**"
	}
	return e.CreateMessage(discord.MessageCreate{Content: say, Flags: discord.MessageFlagEphemeral, AllowedMentions: core.NoPings()})
}

// postPicker is an admin posting layout l's picker in its channel.
func (m *Module) postPicker(ctx context.Context, r Poster, guild snowflake.ID, channels []discord.GuildChannel, l Layout) string {
	at, ok := state{channels: channels}.named(l.Picker.Channel)
	if !ok {
		return "! there's no #" + l.Picker.Channel + " yet; apply " + l.Name + " first"
	}
	if err := m.post(ctx, r, guild, at, asPanel(l.Picker.card(l.Name))); err != nil {
		return "! couldn't post it: " + refusal(err)
	}
	return "✓ posted the " + l.Picker.Title + " card in #" + l.Picker.Channel
}

// countries is weißcord's picker: Europe's countries in English, each
// with its flag and its own name, and elsewhere for everyone else.
var countries = &Picker{
	Channel: "rules",
	Title:   "where you're from",
	About:   "-# pick your country and it shows on your profile. pick again to change it, or clear it",
	Choices: []Choice{
		{"albania", "🇦🇱", "shqipëria"},
		{"andorra", "🇦🇩", "andorra"},
		{"austria", "🇦🇹", "österreich"},
		{"belarus", "🇧🇾", "беларусь"},
		{"belgium", "🇧🇪", "belgië · belgique · belgien"},
		{"bosnia and herzegovina", "🇧🇦", "bosna i hercegovina"},
		{"bulgaria", "🇧🇬", "българия"},
		{"croatia", "🇭🇷", "hrvatska"},
		{"cyprus", "🇨🇾", "κύπρος · kıbrıs"},
		{"czechia", "🇨🇿", "česko"},
		{"denmark", "🇩🇰", "danmark"},
		{"estonia", "🇪🇪", "eesti"},
		{"finland", "🇫🇮", "suomi · finland"},
		{"france", "🇫🇷", "france"},
		{"germany", "🇩🇪", "deutschland"},
		{"greece", "🇬🇷", "ελλάδα"},
		{"hungary", "🇭🇺", "magyarország"},
		{"iceland", "🇮🇸", "ísland"},
		{"ireland", "🇮🇪", "éire"},
		{"italy", "🇮🇹", "italia"},
		{"kosovo", "🇽🇰", "kosova · косово"},
		{"latvia", "🇱🇻", "latvija"},
		{"liechtenstein", "🇱🇮", "liechtenstein"},
		{"lithuania", "🇱🇹", "lietuva"},
		{"luxembourg", "🇱🇺", "lëtzebuerg"},
		{"malta", "🇲🇹", "malta"},
		{"moldova", "🇲🇩", "moldova"},
		{"monaco", "🇲🇨", "monaco"},
		{"montenegro", "🇲🇪", "crna gora"},
		{"netherlands", "🇳🇱", "nederland"},
		{"north macedonia", "🇲🇰", "северна македонија"},
		{"norway", "🇳🇴", "norge · noreg"},
		{"poland", "🇵🇱", "polska"},
		{"portugal", "🇵🇹", "portugal"},
		{"romania", "🇷🇴", "românia"},
		{"russia", "🇷🇺", "россия"},
		{"san marino", "🇸🇲", "san marino"},
		{"serbia", "🇷🇸", "србија"},
		{"slovakia", "🇸🇰", "slovensko"},
		{"slovenia", "🇸🇮", "slovenija"},
		{"spain", "🇪🇸", "españa"},
		{"sweden", "🇸🇪", "sverige"},
		{"switzerland", "🇨🇭", "schweiz · suisse · svizzera"},
		{"ukraine", "🇺🇦", "україна"},
		{"united kingdom", "🇬🇧", "united kingdom"},
		{"vatican city", "🇻🇦", "città del vaticano"},
		{"elsewhere", "🌍", "outside europe"},
	},
}
