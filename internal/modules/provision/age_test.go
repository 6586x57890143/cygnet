package provision

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"github.com/6586x57890143/cygnet/internal/core/coretest"
)

func (g *guildFake) AddBan(guild, user snowflake.ID, _ time.Duration, opts ...rest.RequestOpt) error {
	if err := g.fail["ban"]; err != nil {
		return err
	}
	g.writes = append(g.writes, fmt.Sprintf("ban %d %s", user, coretest.Reason(opts...)))
	return nil
}

// aged is member 9 answering weiss's age question with customID: what
// they're told, and the buttons it shows.
func aged(t *testing.T, g *guildFake, customID string) (string, string, error) {
	t.Helper()
	e, sent := coretest.Button(t, customID, func(p map[string]any) {
		p["member"].(map[string]any)["user"] = map[string]any{"id": "9", "username": "u"}
	})
	e.Client().Rest = g
	if err := module(nil).agePressed(context.Background(), e); err != nil {
		return "", "", err
	}
	var ids []string
	for _, c := range (*sent)[0].Components[0].(discord.ContainerComponent).Components {
		if row, ok := c.(discord.ActionRowComponent); ok {
			for _, x := range row.Components {
				ids = append(ids, x.(discord.ButtonComponent).CustomID)
			}
		}
	}
	if (*sent)[0].Flags&discord.MessageFlagEphemeral == 0 {
		t.Fatal("the answer is for them alone")
	}
	return coretest.Text("", (*sent)[0].Components), strings.Join(ids, " "), nil
}

// 18 or older is shown the ways in; under 18 is asked to be sure, then
// banned, with nothing banned before they confirm.
func TestAgeQuestion(t *testing.T) {
	g := newGuild()
	text, ids, err := aged(t, g, ageID+":weiss:adult")
	if err != nil || ids != "launch-lobby invite-ask" || !strings.Contains(text, "how do you want in") {
		t.Fatalf("%q %q %v", text, ids, err)
	}
	text, ids, err = aged(t, g, ageID+":weiss:minor")
	if err != nil || ids != "provision-age:weiss:ban provision-age:weiss:adult" || !strings.Contains(text, "adults only") || len(g.writes) != 0 {
		t.Fatalf("%q %q %v %v", text, ids, err, g.writes)
	}
	if _, _, err := aged(t, g, ageID+":weiss:ban"); err != nil || strings.Join(g.writes, ",") != "ban 9 cygnet: said they're under 18 on the lobby card" {
		t.Fatalf("%v %v", err, g.writes)
	}
	g.writes = nil
	e, _ := coretest.Button(t, ageID+":weiss:ban", func(p map[string]any) { p["member"].(map[string]any)["permissions"] = "1099511627776" })
	e.Client().Rest = g
	if err := module(nil).agePressed(context.Background(), e); err == nil || len(g.writes) != 0 {
		t.Fatalf("banned a mod: %v %v", err, g.writes)
	}
	g.fail = map[string]error{"ban": fmt.Errorf("missing permissions")}
	if _, _, err := aged(t, g, ageID+":weiss:ban"); err == nil {
		t.Fatal("a refused ban went unsaid")
	}
	for _, id := range []string{ageID + ":flock:adult", ageID + ":weiss:what", ageID + ":nope:adult", ageID} {
		if _, _, err := aged(t, g, id); err == nil || !strings.Contains(err.Error(), "older cygnet") {
			t.Fatalf("%s: %v", id, err)
		}
	}
	if needs(weiss)&discord.PermissionBanMembers == 0 || needs(flock)&discord.PermissionBanMembers != 0 {
		t.Fatal("ban members is asked for by the wrong layout")
	}
}
