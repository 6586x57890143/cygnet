package provision

import (
	"strconv"
	"strings"
	"testing"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"

	"github.com/6586x57890143/cygnet/internal/core/coretest"
	"github.com/6586x57890143/cygnet/internal/hub"
	"github.com/6586x57890143/cygnet/link"
)

// shutServer is a server skua is in, holding view, send and manage
// messages on its role, with one open channel, one gated away from
// @everyone, and an archived one gated the same.
func shutServer() (*guildFake, *Module) {
	g := newGuild()
	g.roles[2].Permissions = discord.PermissionViewChannel | discord.PermissionSendMessages | discord.PermissionManageMessages
	g.members = map[snowflake.ID][]snowflake.ID{skuaApp: {skuaRole}}
	gated := []discord.RolePermissionOverwrite{{RoleID: guild, Deny: see}, {RoleID: skuaRole, Deny: discord.PermissionManageMessages}}
	g.chans = []fakeChan{
		{id: 50, name: "💬│open", typ: discord.ChannelTypeGuildText},
		{id: 51, name: "🥂│general", typ: discord.ChannelTypeGuildText, ows: gated},
		{id: 52, name: archiveName, typ: discord.ChannelTypeGuildCategory},
		{id: 53, name: "old", parent: 52, typ: discord.ChannelTypeGuildText, ows: gated},
	}
	want := discord.PermissionViewChannel | discord.PermissionSendMessages | discord.PermissionManageMessages | discord.PermissionBanMembers
	m := module(&fakeFleet{birds: []hub.Bird{{Name: "skua"}}, answers: map[string]any{
		"skua": link.Manifest{App: skuaApp.String(), Perms: strconv.FormatInt(int64(want), 10)},
	}})
	return g, m
}

func TestShutOut(t *testing.T) {
	g, _ := shutServer()
	chans, _ := g.GetGuildChannels(guild)
	want := discord.PermissionViewChannel | discord.PermissionSendMessages | discord.PermissionManageMessages | discord.PermissionBanMembers
	got := shutOut(guild, g.roles, chans, skuaApp, []snowflake.ID{skuaRole}, skuaRole, want)
	// Only #general: #open lets it in, the archive hides on purpose, and
	// ban members isn't held server wide nor a channel's to take.
	if len(got) != 1 || got[0].id != 51 || got[0].lacks != discord.PermissionViewChannel|discord.PermissionSendMessages|discord.PermissionManageMessages || got[0].deny != discord.PermissionManageMessages {
		t.Fatalf("shut %+v", got)
	}
}

// The fleet card says where a bird is shut out and offers to let it in;
// pressing it opens each channel to its role and the card comes back clean.
func TestLetBirdIn(t *testing.T) {
	g, m := shutServer()
	text := fleet(t, m, g)
	if !strings.Contains(text, "shut out of 1 channel: #general") || !strings.Contains(text, "missing there: ") {
		t.Fatalf("card:\n%s", text)
	}
	if _, err := pressOn(t, m, g, openID+":skua", "6"); err == nil {
		t.Fatal("a member who isn't an admin let a bird in")
	}
	got, err := pressOn(t, m, g, openID+":skua", "5")
	if err != nil {
		t.Fatal(err)
	}
	if w := strings.Join(g.writes, ","); w != "overwrite 🥂│general" {
		t.Fatalf("writes %s", w)
	}
	for _, o := range g.chans[1].ows {
		if o.RoleID == skuaRole && (o.Allow != discord.PermissionViewChannel|discord.PermissionSendMessages|discord.PermissionManageMessages || o.Deny != 0) {
			t.Fatalf("skua's overwrite %+v", o)
		}
	}
	after := coretest.Text("", *(*got)[0].(discord.MessageUpdate).Components)
	if strings.Contains(after, "shut out") || !strings.Contains(after, "missing ban members") {
		t.Fatalf("after:\n%s", after)
	}
	if _, err := pressOn(t, m, g, openID+":cygnet", "5"); err == nil {
		t.Fatal("cygnet let herself in")
	}
}

// A bird's overwrite that allows what the layout asks and more is the
// layout's: what a grant added stays.
func TestGrantedOverwriteIsKept(t *testing.T) {
	s := state{birds: map[string]snowflake.ID{"skua": skuaApp}}
	o := Overwrite{Role: "skua", Allow: see, Deny: discord.PermissionAttachFiles}
	if !s.granted(o, see|discord.PermissionManageMessages, discord.PermissionAttachFiles) {
		t.Fatal("an added allow is drift")
	}
	if !s.granted(o, see|discord.PermissionAttachFiles, 0) {
		t.Fatal("a granted deny is drift")
	}
	if s.granted(o, 0, discord.PermissionAttachFiles) {
		t.Fatal("an allow taken away isn't drift")
	}
	if s.granted(Overwrite{Role: "mod", Allow: see}, see|send, 0) {
		t.Fatal("a role that isn't a bird kept more")
	}
}
