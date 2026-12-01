package provision

import (
	"context"
	"strings"
	"testing"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"github.com/6586x57890143/cygnet/internal/core/coretest"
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

// The panel posts weiss's picker in #rules, once the layout has made it.
func TestPostPicker(t *testing.T) {
	g := newGuild()
	if _, err := pressOn(t, module(nil), g, postID+":weiss", "5"); err != nil {
		t.Fatal(err)
	}
	if len(g.sent) != 0 {
		t.Fatal("posted with no #rules")
	}
	g.chans = append(g.chans, fakeChan{id: 70, name: "📜│rules", typ: discord.ChannelTypeGuildText})
	got, err := pressOn(t, module(nil), g, postID+":weiss", "5")
	if err != nil || len(g.posts(70)) != 1 {
		t.Fatalf("posted %v, %v", g.posts(70), err)
	}
	if text := coretest.Text("", *(*got)[0].(discord.MessageUpdate).Components); !strings.Contains(text, "✓ posted the where you're from card in #rules") {
		t.Fatal(text)
	}
	if _, err := pressOn(t, module(nil), g, postID+":flock", "5"); err == nil {
		t.Fatal("flock has no picker to post")
	}
}
