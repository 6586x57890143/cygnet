package provision

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"github.com/6586x57890143/cygnet/internal/core/coretest"
	"github.com/6586x57890143/cygnet/internal/guard"
)

func (g *guildFake) AddMemberRole(_, user, role snowflake.ID, _ ...rest.RequestOpt) error {
	g.writes = append(g.writes, "add "+role.String())
	return g.fail["pick"]
}

func (g *guildFake) RemoveMemberRole(_, user, role snowflake.ID, _ ...rest.RequestOpt) error {
	g.writes = append(g.writes, "remove "+role.String())
	return g.fail["pick"]
}

func TestCountriesCard(t *testing.T) {
	card := countries.card("weiss")
	var menus []int
	for _, c := range card.Components {
		row, ok := c.(discord.ActionRowComponent)
		if !ok {
			continue
		}
		if s, ok := row.Components[0].(discord.StringSelectMenuComponent); ok {
			menus = append(menus, len(s.Options))
			if len(s.Options) > 25 || len(s.Placeholder) > 150 {
				t.Fatalf("menu %q holds %d", s.Placeholder, len(s.Options))
			}
			for _, o := range s.Options {
				if len(o.Label) > 100 || len(o.Description) > 100 || o.Emoji == nil {
					t.Fatalf("option %+v", o)
				}
			}
		}
	}
	if len(menus) != 4 || menus[0] != 25 || menus[1] != 21 || menus[2] != 22 || menus[3] != 25 {
		t.Fatalf("menus %v", menus)
	}
	names := map[string]bool{}
	for _, r := range weiss.Roles {
		names[r.Name] = true
	}
	seen := map[string]bool{}
	for _, c := range countries.choices() {
		if seen[c.Role] {
			t.Fatalf("%s twice", c.Role)
		}
		seen[c.Role] = true
		if !names[c.Role] {
			t.Fatalf("%s isn't one of weiss's roles", c.Role)
		}
	}
}

// pickOn is member 9, holding roles, picking value on weiss's picker (""
// presses clear).
func pickOn(t *testing.T, g *guildFake, held []snowflake.ID, value string) (string, error) {
	id := chooseID + ":weiss:0"
	if value == "" {
		id = chooseID + ":weiss:clear"
	}
	e, _ := coretest.Button(t, id, func(p map[string]any) {
		var roles []string
		for _, r := range held {
			roles = append(roles, r.String())
		}
		p["member"].(map[string]any)["user"] = map[string]any{"id": "9", "username": "u"}
		p["member"].(map[string]any)["roles"] = roles
		if value != "" {
			p["data"] = map[string]any{"custom_id": id, "component_type": 3, "values": []any{value}}
		}
	})
	e.Client().Rest = g
	var said string
	e.Respond = func(_ discord.InteractionResponseType, d discord.InteractionResponseData, _ ...rest.RequestOpt) error {
		said = d.(discord.MessageCreate).Content
		return nil
	}
	return said, module(nil).choosePressed(context.Background(), e)
}

func TestChoose(t *testing.T) {
	g := newGuild()
	g.roles = append(g.roles, discord.Role{ID: 60, Name: "germany"}, discord.Role{ID: 61, Name: "france"})
	said, err := pickOn(t, g, []snowflake.ID{61}, "germany")
	if err != nil || said != "✓ you're **germany**" || strings.Join(g.writes, ",") != "remove 61,add 60" {
		t.Fatalf("%q %v %v", said, err, g.writes)
	}
	g.writes = nil
	if said, _ := pickOn(t, g, []snowflake.ID{60}, "germany"); said != "✓ you're **germany**" || len(g.writes) != 0 {
		t.Fatalf("picking what you hold wrote %v", g.writes)
	}
	if said, _ := pickOn(t, g, []snowflake.ID{60, 61}, ""); said != "✓ cleared" || strings.Join(g.writes, ",") != "remove 60,remove 61" && strings.Join(g.writes, ",") != "remove 61,remove 60" {
		t.Fatalf("clear %q %v", said, g.writes)
	}
	if _, err := pickOn(t, g, nil, "atlantis"); err == nil {
		t.Fatal("picked a country that isn't on the card")
	}
	if _, err := pickOn(t, g, nil, "spain"); err == nil || !strings.Contains(err.Error(), "isn't here yet") {
		t.Fatalf("a role the server hasn't got: %v", err)
	}
}

// The panel posts weiss's picker in #rules and its lobby card, the art,
// the ways in and the picker again, in #lobby, once the layout has made
// them.
func TestPostPicker(t *testing.T) {
	g := newGuild()
	if _, err := pressOn(t, module(nil), g, postID+":weiss", "5"); err != nil {
		t.Fatal(err)
	}
	if len(g.sent) != 0 {
		t.Fatal("posted with no #rules")
	}
	g.chans = append(g.chans, fakeChan{id: 70, name: "📜│rules", typ: discord.ChannelTypeGuildText})
	got, _ := pressOn(t, module(nil), g, postID+":weiss", "5")
	if text := coretest.Text("", *(*got)[0].(discord.MessageUpdate).Components); !strings.Contains(text, "! there's no #lobby yet") || len(g.posts(70)) != 0 {
		t.Fatalf("posted %d before finding no lobby: %s", len(g.posts(70)), text)
	}
	g.chans = append(g.chans, fakeChan{id: 71, name: "🚪│lobby", typ: discord.ChannelTypeGuildText})
	got, err := pressOn(t, module(nil), g, postID+":weiss", "5")
	if err != nil || len(g.posts(70)) != 1 || len(g.posts(71)) != 1 {
		t.Fatalf("posted %v %v, %v", g.posts(70), g.posts(71), err)
	}
	if text := coretest.Text("", *(*got)[0].(discord.MessageUpdate).Components); !strings.Contains(text, "✓ posted the where you're from card in #rules and the lobby card in #lobby") {
		t.Fatal(text)
	}
	lobby := g.posts(71)[0].Components[0].(discord.ContainerComponent)
	if art, ok := lobby.Components[0].(discord.MediaGalleryComponent); !ok || art.Items[0].Media.URL != weiss.Lobby.Art {
		t.Fatalf("the lobby card opens with %T", lobby.Components[0])
	}
	var ids []string
	for _, c := range lobby.Components {
		if row, ok := c.(discord.ActionRowComponent); ok {
			for _, x := range row.Components {
				switch v := x.(type) {
				case discord.ButtonComponent:
					ids = append(ids, v.CustomID)
				case discord.StringSelectMenuComponent:
					ids = append(ids, v.CustomID)
				}
			}
		}
	}
	if got := strings.Join(ids, " "); got != "provision-age:weiss:minor provision-age:weiss:adult provision-choose:weiss:0 provision-choose:weiss:1 provision-choose:weiss:2 provision-choose:weiss:3 provision-choose:weiss:clear" {
		t.Fatalf("the lobby card's controls: %s", got)
	}
	if _, err := pressOn(t, module(nil), g, postID+":flock", "5"); err == nil {
		t.Fatal("flock has no picker to post")
	}
}

// In a server that may show role icons, every country is made with its
// flag, and nothing is left to do after. Before it may, the icons wait
// rather than stand as drift, and come once it reaches level 2.
func TestCountryIcons(t *testing.T) {
	g := newGuild()
	m := module(nil)
	read := func() planned {
		p, err := m.read(context.Background(), g, guild, self, weiss, false)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	p := read()
	if !slices.Contains(p.waiting, "role icons wait for boost level 2; until then each emoji leads its role's name") {
		t.Fatalf("waiting %v", p.waiting)
	}
	if _, err := apply(context.Background(), g, guard.New(), p.s, weiss, p.changes, func(int) {}); err != nil {
		t.Fatal(err)
	}
	if again := read(); len(again.changes) != 0 {
		t.Fatalf("icons that wait are drift:\n%s", lines(again.changes))
	}
	for _, r := range g.roles {
		if r.Name == "germany" || (r.Name == "🇩🇪 germany") != (r.Emoji == nil && strings.HasSuffix(r.Name, "germany")) {
			t.Fatalf("before level 2, germany is %q with icon %v", r.Name, r.Emoji)
		}
	}
	g.icons = true
	p = read()
	icons := 0
	for _, c := range p.changes {
		if c.kind == roleUpdate && slices.Equal(c.fields, []string{"name", "icon"}) {
			icons++
		}
		if c.kind == roleCreate || c.kind == remove {
			t.Fatalf("reaching level 2 made or removed a role: %s", c.line())
		}
	}
	if icons != len(countries.choices()) {
		t.Fatalf("%d icon changes:\n%s", icons, lines(p.changes))
	}
	if _, err := apply(context.Background(), g, guard.New(), p.s, weiss, p.changes, func(int) {}); err != nil {
		t.Fatal(err)
	}
	for _, r := range g.roles {
		if strings.HasSuffix(r.Name, "germany") && (r.Name != "germany" || r.Emoji == nil || *r.Emoji != "🇩🇪") {
			t.Fatalf("at level 2, germany is %q with icon %v", r.Name, r.Emoji)
		}
	}
	if again := read(); len(again.changes) != 0 {
		t.Fatalf("left after icons:\n%s", lines(again.changes))
	}
}
