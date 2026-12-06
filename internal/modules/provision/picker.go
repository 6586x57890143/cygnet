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
	// Menus are the card's selects, each named and holding at most 25
	// choices, Discord's most for one select.
	Menus []Menu
}

// Menu is one select on the card: what it says before a pick, and its
// choices.
type Menu struct {
	Name    string
	Choices []Choice
}

// Choice is one role on offer: its name, the emoji beside it and a line
// under it.
type Choice struct {
	Role, Emoji, Line string
}

// choices is every choice on the card, menu by menu.
func (p *Picker) choices() []Choice {
	var out []Choice
	for _, m := range p.Menus {
		out = append(out, m.Choices...)
	}
	return out
}

// roles is the picker's choices as the layout's roles, each with its
// choice's emoji for an icon.
func (p *Picker) roles() []Role {
	var out []Role
	for _, c := range p.choices() {
		out = append(out, Role{Name: c.Role, Emoji: c.Emoji})
	}
	return out
}

// A Lobby is the card in the channel whoever isn't let in yet sees: the
// server's art, what it is, the ways in and the layout's picker, so they
// can pick their role while they wait.
type Lobby struct {
	Channel string
	// Art is the picture the card opens with, at a URL Discord fetches.
	Art   string
	About string
	// Adults is whether the server is 18+: the card asks first, and bans
	// whoever says they're under 18.
	Adults bool
}

// The lobby's ways in are other modules' buttons, named by their custom
// IDs: provision imports neither. launch puts the presser on the line,
// invite asks someone inside for them.
const (
	joinLineID = "launch-lobby"
	askID      = "invite-ask"
)

// card is the lobby as layout l posts it, carrying p's selects.
func (b *Lobby) card(l string, p *Picker) discord.ContainerComponent {
	parts := []discord.ContainerSubComponent{
		discord.NewMediaGallery(discord.MediaGalleryItem{Media: discord.UnfurledMediaItem{URL: b.Art}}),
		discord.NewTextDisplay(b.About),
		ways(),
	}
	if b.Adults {
		parts[2] = age(l)
	}
	if p != nil {
		parts = append(parts, discord.NewSeparator(discord.SeparatorSpacingSizeSmall), discord.NewTextDisplay("**"+p.Title+"**\n"+p.About))
		parts = append(parts, p.controls(l)...)
	}
	return discord.NewContainer(parts...).WithAccentColor(brand.ColorPrimary)
}

// chooseID is a picker card's controls: "provision-choose:<layout>:<menu>"
// for each menu, "provision-choose:<layout>:clear" for the button.
const chooseID = "provision-choose"

// card is the picker as layout l posts it.
func (p *Picker) card(l string) discord.ContainerComponent {
	return brand.Card(brand.ColorPrimary, p.Title, "", p.About, p.controls(l)...)
}

// controls is the picker's selects and its clear button.
func (p *Picker) controls(l string) []discord.ContainerSubComponent {
	var extra []discord.ContainerSubComponent
	for i, mn := range p.Menus {
		opts := make([]discord.StringSelectMenuOption, len(mn.Choices))
		for j, c := range mn.Choices {
			opts[j] = discord.StringSelectMenuOption{Label: c.Role, Value: c.Role, Description: c.Line, Emoji: &discord.ComponentEmoji{Name: c.Emoji}}
		}
		extra = append(extra, discord.NewActionRow(discord.NewStringSelectMenu(chooseID+":"+l+":"+strconv.Itoa(i), mn.Name, opts...)))
	}
	return append(extra, discord.NewActionRow(discord.NewSecondaryButton("clear mine", chooseID+":"+l+":clear")))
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
		if len(v) != 1 || !slices.ContainsFunc(l.Picker.choices(), func(c Choice) bool { return c.Role == v[0] }) {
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
	for _, c := range l.Picker.choices() {
		for _, role := range roles {
			// The flag leads the name until the server may show icons.
			if strings.EqualFold(bare(role.Name), c.Role) {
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

// postPicker is an admin posting layout l's picker in its channel, and its
// lobby card, which carries the picker too, in the lobby.
func (m *Module) postPicker(ctx context.Context, r Poster, guild snowflake.ID, channels []discord.GuildChannel, l Layout) string {
	type card struct {
		what, channel string
		card          discord.ContainerComponent
	}
	cards := []card{{"the " + l.Picker.Title + " card", l.Picker.Channel, l.Picker.card(l.Name)}}
	if l.Lobby != nil {
		cards = append(cards, card{"the lobby card", l.Lobby.Channel, l.Lobby.card(l.Name, l.Picker)})
	}
	at := make([]snowflake.ID, len(cards))
	for i, c := range cards {
		var ok bool
		if at[i], ok = (state{channels: channels}).named(c.channel); !ok {
			return "! there's no #" + c.channel + " yet; apply " + l.Name + " first"
		}
	}
	var said []string
	for i, c := range cards {
		if err := m.post(ctx, r, guild, at[i], asPanel(c.card)); err != nil {
			return "! couldn't post " + c.what + ": " + refusal(err)
		}
		said = append(said, c.what+" in #"+c.channel)
	}
	return "✓ posted " + strings.Join(said, " and ")
}

// countries is weißcord's picker: Europe's countries in English, each
// with its flag and its own name, then the world's larger ones, and
// elsewhere for everyone else.
var countries = &Picker{
	Channel: "rules",
	Title:   "where you're from",
	About:   "-# pick your country and it shows on your profile. pick again to change it, or clear it",
	Menus: []Menu{
		{Name: "europe · a to l", Choices: []Choice{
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
		}},
		{Name: "europe · m to z", Choices: []Choice{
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
		}},
		{Name: "the americas and oceania", Choices: []Choice{
			{"argentina", "🇦🇷", "argentina"},
			{"australia", "🇦🇺", "australia"},
			{"bolivia", "🇧🇴", "bolivia"},
			{"brazil", "🇧🇷", "brasil"},
			{"canada", "🇨🇦", "canada"},
			{"chile", "🇨🇱", "chile"},
			{"colombia", "🇨🇴", "colombia"},
			{"costa rica", "🇨🇷", "costa rica"},
			{"cuba", "🇨🇺", "cuba"},
			{"dominican republic", "🇩🇴", "república dominicana"},
			{"ecuador", "🇪🇨", "ecuador"},
			{"guatemala", "🇬🇹", "guatemala"},
			{"jamaica", "🇯🇲", "jamaica"},
			{"mexico", "🇲🇽", "méxico"},
			{"new zealand", "🇳🇿", "aotearoa"},
			{"panama", "🇵🇦", "panamá"},
			{"paraguay", "🇵🇾", "paraguay · paraguái"},
			{"peru", "🇵🇪", "perú"},
			{"puerto rico", "🇵🇷", "puerto rico"},
			{"united states", "🇺🇸", "united states"},
			{"uruguay", "🇺🇾", "uruguay"},
			{"venezuela", "🇻🇪", "venezuela"},
		}},
		{Name: "asia, the middle east and africa", Choices: []Choice{
			{"bangladesh", "🇧🇩", "বাংলাদেশ"},
			{"china", "🇨🇳", "中国"},
			{"egypt", "🇪🇬", "مصر"},
			{"hong kong", "🇭🇰", "香港"},
			{"india", "🇮🇳", "भारत"},
			{"indonesia", "🇮🇩", "indonesia"},
			{"iran", "🇮🇷", "ایران"},
			{"israel", "🇮🇱", "ישראל"},
			{"japan", "🇯🇵", "日本"},
			{"kenya", "🇰🇪", "kenya"},
			{"malaysia", "🇲🇾", "malaysia"},
			{"morocco", "🇲🇦", "المغرب · ⵍⵎⵖⵔⵉⴱ"},
			{"nigeria", "🇳🇬", "nigeria"},
			{"pakistan", "🇵🇰", "پاکستان"},
			{"philippines", "🇵🇭", "pilipinas"},
			{"saudi arabia", "🇸🇦", "السعودية"},
			{"singapore", "🇸🇬", "singapore · 新加坡"},
			{"south africa", "🇿🇦", "south africa"},
			{"south korea", "🇰🇷", "대한민국"},
			{"taiwan", "🇹🇼", "臺灣"},
			{"thailand", "🇹🇭", "ประเทศไทย"},
			{"turkey", "🇹🇷", "türkiye"},
			{"united arab emirates", "🇦🇪", "الإمارات"},
			{"vietnam", "🇻🇳", "việt nam"},
			{"elsewhere", "🌍", "somewhere not listed"},
		}},
	},
}
