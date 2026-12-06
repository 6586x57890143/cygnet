package provision

import (
	"strings"
	"time"
	"unicode"

	"github.com/disgoorg/disgo/discord"

	"github.com/6586x57890143/cygnet/internal/earn"
)

// A Layout is a server as cygnet builds it: roles top to bottom, then
// categories and their channels. Applying one only adds and changes what it
// names; anything else in the server is left alone, unless the admin asks
// for a fresh start.
type Layout struct {
	Name, About string
	Roles       []Role
	Categories  []Category
	// Reports is the text channel, one the layout makes, where cygnet posts
	// when the server drifts from it.
	Reports string
	// BotColor is every bot's role, the birds' first, so the bots read as
	// one in the member list beside the layout's own colours.
	BotColor int
	// Onboarding is what someone joining sees, or nil to leave the
	// server's alone.
	Onboarding *Onboarding
	// Picker is a card where members take one of the layout's roles for
	// themselves, or nil for none. Its roles are the layout's too.
	Picker *Picker
	// Lobby is the card that greets whoever isn't let in yet, or nil for
	// none: posted with the picker, which it carries too.
	Lobby *Lobby
	// Base is the role a join cygnet can trace is given, or "" for none.
	// A layout that gates on it lets an untraced join see only its lobby.
	Base string
	// Earn is what members let in earn, by rule: roles and invites
	// (internal/earn). Its roles are the layout's too.
	Earn []earn.Rule
}

// Role is one role the layout keeps. Perms are its server-wide permissions.
type Role struct {
	Name  string
	Color int
	Perms discord.Permissions
	Hoist bool
	// Emoji is the role's icon, a standard emoji, or "" for none. Discord
	// shows role icons only in a server boosted to level 2.
	Emoji string
}

// icons is whether any of l's roles has an icon.
func (l Layout) icons() bool {
	for _, r := range l.Roles {
		if r.Emoji != "" {
			return true
		}
	}
	return false
}

type Category struct {
	Name     string
	Channels []Channel
	// Staff is a category members never see. It stands outside the tree
	// the others draw down the sidebar, so the last category a member sees
	// ends it.
	Staff bool
}

// Channel is one channel. On Discord it is called Emoji, sep, Name
// ("📜│rules"); everywhere else, Name.
type Channel struct {
	Emoji       string
	Name, Topic string
	Voice       bool
	Overwrites  []Overwrite
}

// Overwrite is a channel's override for one role: "@everyone", a role of
// the layout, or a bird by name, which is that bird's own role.
type Overwrite struct {
	Role        string
	Allow, Deny discord.Permissions
}

// Everyone is the @everyone role in an Overwrite.
const Everyone = "@everyone"

// Self is cygnet's own role in an Overwrite.
const Self = "cygnet"

// Birds in an Overwrite is every linked bird but cygnet, each by its own
// role, so a channel they all need lets in whichever are here.
const Birds = "birds"

// sep goes between a channel's emoji and its name. It is visible because no
// blank one survives: Discord rewrites every whitespace character in a
// channel name to a hyphen and strips the zero-width ones, while answering
// 200 for both, and U+2502 is what came back intact when weloveyou measured
// them. A separator Discord strips would leave the plan renaming the
// channel on every run.
const sep = "│"

const (
	send     = discord.PermissionSendMessages | discord.PermissionSendMessagesInThreads | discord.PermissionCreatePublicThreads
	post     = discord.PermissionSendMessages | discord.PermissionEmbedLinks | discord.PermissionAttachFiles
	moderate = discord.PermissionManageMessages | discord.PermissionManageThreads | discord.PermissionModerateMembers
	see      = discord.PermissionViewChannel
)

// layouts are compiled in, by name.
var layouts = []Layout{flock, weiss}

// flock is a small community server the birds work in together: read-only
// announcements skua's notify can still post to, a place to talk, rooms
// someone joining picks in onboarding, a room to hang out in, and a staff
// channel where cygnet reports drift.
var flock = Layout{
	Name:     "flock",
	About:    "a small community: announcements, chatter, a voice room, and a nest where staff and the birds report",
	Reports:  "cygnet",
	BotColor: 0x8F96B8,
	Roles: []Role{
		{Name: "mod", Color: 0xD1A06A, Perms: moderate, Hoist: true},
		{Name: "member", Color: 0x7FA08C},
	},
	Categories: []Category{
		{Name: "welcome", Channels: []Channel{
			{Emoji: "📜", Name: "rules", Topic: "how this server works", Overwrites: []Overwrite{
				{Role: Everyone, Deny: send},
				{Role: "mod", Allow: send},
			}},
			{Emoji: "📣", Name: "announcements", Topic: "news from the server and the people it follows", Overwrites: []Overwrite{
				{Role: Everyone, Deny: send},
				{Role: "mod", Allow: send},
				{Role: "skua", Allow: post},
			}},
		}},
		{Name: "chatter", Channels: []Channel{
			{Emoji: "💬", Name: "general"},
			{Emoji: "📷", Name: "media"},
			{Emoji: "🎨", Name: "studio", Topic: "things people are making"},
			{Emoji: "🎮", Name: "play", Topic: "games and who's up for one"},
		}},
		{Name: "song", Channels: []Channel{
			{Emoji: "🔊", Name: "lounge", Voice: true},
		}},
		{Name: "nest", Staff: true, Channels: []Channel{
			{Emoji: "🦢", Name: "cygnet", Topic: "where the birds report on this server, and cygnet says when it drifts from its layout", Overwrites: []Overwrite{
				{Role: Everyone, Deny: see},
				{Role: "mod", Allow: see},
				{Role: Self, Allow: see | post},
				{Role: Birds, Allow: see | post},
			}},
		}},
	},
	Onboarding: &Onboarding{
		Defaults: []string{"rules", "announcements", "general", "media", "lounge"},
		Questions: []Question{{
			Title: "what do you come here for",
			Multi: true,
			Answers: []Answer{
				{Emoji: "🎨", Title: "making things", Channels: []string{"studio"}},
				{Emoji: "🎮", Title: "playing games", Channels: []string{"play"}},
				{Emoji: "💬", Title: "just talking", Channels: []string{"general"}},
			},
		}},
	},
}

// day is a day, for rules.
const day = 24 * time.Hour

// risky is what a member can bring in from outside the server: links that
// unfurl, files, other servers' emoji, stickers and sounds, and apps they
// installed themselves. weiss holds it back until a member has earned the
// hidden role vertraut, by a rule whose threshold no member is told.
const risky = discord.PermissionEmbedLinks | discord.PermissionAttachFiles | discord.PermissionUseExternalEmojis |
	discord.PermissionUseExternalStickers | discord.PermissionUseExternalSounds | discord.PermissionUseExternalApps

// inside is a channel only the base role sees: whoever joined untraced is
// left in the lobby, and only the trusted bring anything in from outside.
// cygnet and the birds see it too: a channel hidden from cygnet is one she
// can't find again, and she would make it a second time.
func inside(more ...Overwrite) []Overwrite {
	return append([]Overwrite{
		{Role: Everyone, Deny: see | risky},
		{Role: "weiß", Allow: see},
		{Role: "vertraut", Allow: risky},
		{Role: Self, Allow: see},
		{Role: Birds, Allow: see},
	}, more...)
}

// weiss is weißcord: a closed salon for people who love Europe, a few
// rooms and one lively table. Everyone let in through cygnet is weiß,
// plain white; activity and bringing people colour a member a little; a
// join cygnet can't trace sees only the lobby, which points to the
// waitlist.
var weiss = Layout{
	Name:     "weiss",
	About:    "a closed salon: a lobby for whoever isn't let in yet, one lively general, white for everyone in, outside links and media for the trusted",
	Reports:  "cygnet",
	BotColor: 0x9AA3B5,
	Base:     "weiß",
	// One link every 30 days after two weeks in; bringing people who stay
	// earns a role and links sooner; talking colours a member a little,
	// by what skua counts in the last 30 days.
	Earn: []earn.Rule{
		{Tenure: 14 * day, Every: 30 * day, Hold: 1},
		{Role: "elfenbein", Active: 50, Window: 30 * day},
		{Role: "porzellan", Active: 300, Window: 30 * day},
		{Role: "pastell", Active: 1000, Window: 30 * day},
		{Role: "pate", Brought: 3, Every: 14 * day, Hold: 3},
		{Role: "mäzen", Brought: 10, Every: 7 * day, Hold: 5},
	},
	Picker: countries,
	Lobby: &Lobby{
		Channel: "lobby",
		Art:     "https://cygnet.lol/art/meadow-og.gif?v=1",
		About:   "invite-only, list based and a little different\nan apolitical home for european culture and heritage\n-# join the line, or skip it if you know someone inside",
		Adults:  true,
	},
	Roles: append([]Role{
		{Name: "mod", Color: 0x2B4FA3, Perms: moderate, Hoist: true},
		{Name: "mäzen", Color: 0xE6D3A3, Hoist: true},
		{Name: "pate", Color: 0xEDE2C4, Hoist: true},
		{Name: "pastell", Color: 0xC9DCCB, Hoist: true},
		{Name: "porzellan", Color: 0xDCE6F0, Hoist: true},
		{Name: "elfenbein", Color: 0xF3ECDD, Hoist: true},
		{Name: "weiß", Color: 0xFFFFFF},
		{Name: "vertraut"},
	}, countries.roles()...),
	Categories: []Category{
		{Name: "welcome", Channels: []Channel{
			// Hidden from the lobby: a channel everyone sees lists everyone
			// in its member list.
			{Emoji: "📜", Name: "rules", Topic: "how the salon works", Overwrites: []Overwrite{
				{Role: Everyone, Deny: see | send},
				{Role: "weiß", Allow: see},
				{Role: "mod", Allow: see | send},
				{Role: Self, Allow: see | post},
				{Role: Birds, Allow: see},
			}},
			{Emoji: "🚪", Name: "lobby", Topic: "invitation only: join the line or ask someone inside, on the card here", Overwrites: []Overwrite{
				{Role: Everyone, Deny: send},
				{Role: "weiß", Deny: see},
				{Role: "mod", Allow: see | send},
				{Role: Self, Allow: see | post},
			}},
			{Emoji: "📣", Name: "announcements", Topic: "news from the salon", Overwrites: inside(
				Overwrite{Role: "mod", Allow: send},
				Overwrite{Role: "skua", Allow: post},
			)},
		}},
		{Name: "salon", Channels: []Channel{
			{Emoji: "🥂", Name: "general", Topic: "the long table: everyone, everything, every language. what's said here is gone after five days", Overwrites: inside()},
			{Emoji: "🤳", Name: "selfies", Topic: "faces of the salon: the trusted post, everyone answers in a thread", Overwrites: []Overwrite{
				{Role: Everyone, Deny: see | risky | discord.PermissionSendMessages},
				{Role: "weiß", Allow: see},
				{Role: "vertraut", Allow: risky | discord.PermissionSendMessages},
				{Role: Self, Allow: see},
				{Role: Birds, Allow: see},
			}},
			{Emoji: "🎨", Name: "culture", Topic: "art, music, books, food, places", Overwrites: inside()},
			{Emoji: "☕", Name: "kaffeehaus", Voice: true, Overwrites: inside()},
		}},
		{Name: "nest", Staff: true, Channels: []Channel{
			{Emoji: "🦢", Name: "cygnet", Topic: "where the birds report on this server, and cygnet says when it drifts from its layout", Overwrites: []Overwrite{
				{Role: Everyone, Deny: see},
				{Role: "mod", Allow: see},
				{Role: Self, Allow: see | post},
				{Role: Birds, Allow: see | post},
			}},
		}},
	},
}

// archived is the category a fresh start moves the old channels into, when
// the admin keeps them. Its mark sits outside the tree.
const archived = "archive"

const archiveName = "┄ " + archived

// full is c's name on Discord.
func (c Channel) full() string {
	if c.Emoji == "" {
		return c.Name
	}
	return c.Emoji + sep + c.Name
}

// categoryName is the i-th of n categories' name on Discord: its name
// behind a mark that draws the categories down the sidebar as a tree
// ("╭ welcome", "├ chatter", "╰ nest").
func categoryName(name string, i, n int) string {
	mark := "├"
	switch {
	case n == 1:
		mark = "─"
	case i == 0:
		mark = "╭"
	case i == n-1:
		mark = "╰"
	}
	return mark + " " + name
}

// category is the i-th category's name on Discord. The ones members see
// are drawn as one tree; a staff category stands outside it, behind the
// archive's mark.
func (l Layout) category(i int) string {
	c := l.Categories[i]
	if c.Staff {
		return "┄ " + c.Name
	}
	at, n := 0, 0
	for j, o := range l.Categories {
		if o.Staff {
			continue
		}
		if j < i {
			at++
		}
		n++
	}
	return categoryName(c.Name, at, n)
}

// bare is a name without its decoration, whatever leads it that isn't a
// letter or a digit, so restyling a server renames its channels instead of
// making new ones beside them.
func bare(name string) string {
	return strings.TrimLeftFunc(name, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

// layout is the compiled-in layout called name.
func layout(name string) (Layout, bool) {
	for _, l := range layouts {
		if l.Name == name {
			return l, true
		}
	}
	return Layout{}, false
}

// Grants is every permission l hands out, in a role or an overwrite either
// way. Discord lets a bot hand out only what it holds itself, so cygnet asks
// for these on install.
func (l Layout) Grants() discord.Permissions {
	var p discord.Permissions
	for _, r := range l.Roles {
		p |= r.Perms
	}
	for _, c := range l.Categories {
		for _, ch := range c.Channels {
			for _, o := range ch.Overwrites {
				p |= o.Allow | o.Deny
			}
		}
	}
	return p
}
