package launch

import (
	"context"
	"errors"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/events"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"github.com/6586x57890143/cygnet/internal/core/coretest"
	"github.com/6586x57890143/cygnet/internal/store"
)

// reported wires m to post its staff cards to a channel the test reads.
func reported(m *Module) chan discord.ContainerComponent {
	cards := make(chan discord.ContainerComponent, 8)
	m.Report(func(_ context.Context, g snowflake.ID, card discord.ContainerComponent) error {
		if g != guild {
			return errors.New("another test's server")
		}
		cards <- card
		return nil
	})
	return cards
}

// staffCard is the next staff card, its text and its button.
func staffCard(t *testing.T, cards chan discord.ContainerComponent) (string, string) {
	t.Helper()
	select {
	case c := <-cards:
		id := ""
		for _, s := range c.Components {
			if row, ok := s.(discord.ActionRowComponent); ok {
				id = row.Components[0].(discord.ButtonComponent).CustomID
			}
		}
		return coretest.Text("", []discord.LayoutComponent{c}), id
	case <-time.After(5 * time.Second):
		t.Fatal("no card in the staff channel")
	}
	return "", ""
}

// letInPress is user pressing let them in on customID's card.
func letInPress(t *testing.T, m *Module, customID, user string) (string, error) {
	t.Helper()
	return cardPress(t, m.letIn, customID, user)
}

// cardPress is user pressing customID's button on a staff card, which run
// answers.
func cardPress(t *testing.T, run func(context.Context, *events.ComponentInteractionCreate) error, customID, user string) (string, error) {
	t.Helper()
	e, _ := coretest.Button(t, customID, func(p map[string]any) {
		p["member"].(map[string]any)["user"] = map[string]any{"id": user, "username": "u"}
	})
	var got string
	e.Respond = func(_ discord.InteractionResponseType, d discord.InteractionResponseData, _ ...rest.RequestOpt) error {
		got = coretest.Text("", *d.(discord.MessageUpdate).Components)
		return nil
	}
	return got, run(context.Background(), e)
}

// Everyone new on the line is announced in the staff channel, however they
// got on, and an admin can let them in from the card.
func TestNewOnTheLine(t *testing.T) {
	m, _ := running(t)
	ctx := context.Background()
	d := &door{}
	m.Let(d.let, "secret")
	cards := reported(m)
	if err := m.store.Register(ctx, "silcord", guild, t0); err != nil {
		t.Fatal(err)
	}
	pool, err := store.Open(ctx, os.Getenv("CYGNET_TEST_DATABASE_URL"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	if _, err := store.NewCodes(pool).Arrive(ctx, guild, 200, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := lobbyPress(t, m, "200"); err != nil {
		t.Fatal(err)
	}
	text, button := staffCard(t, cards)
	if !strings.Contains(text, "<@200> is #1 on the line") || !strings.Contains(text, "from the lobby card · in the server already") || !strings.Contains(text, "> i grew up between vienna and trieste") || button != letInID+":silcord:200" {
		t.Fatalf("%q %q", text, button)
	}
	if _, err := ask(t, m, "join", map[string]any{"launch": "silcord", "user": "201", "held": "email"}); err != nil {
		t.Fatal(err)
	}
	if text, _ := staffCard(t, cards); !strings.Contains(text, "on cygnet.lol, held") {
		t.Fatal(text)
	}

	if _, err := letInPress(t, m, button, "7"); err == nil || !strings.Contains(err.Error(), "only this server's admins") {
		t.Fatalf("a member let someone in: %v", err)
	}
	said, err := letInPress(t, m, button, "5")
	if err != nil || !strings.Contains(said, "✓ <@5> let <@200> in") {
		t.Fatalf("%q %v", said, err)
	}
	if tok, ok := d.in[200]; !ok || tok != "" {
		t.Fatalf("200 is in the server and wasn't let through the door: %v", d.in)
	}
	if said, _ := letInPress(t, m, button, "5"); !strings.Contains(said, "was let in already") {
		t.Fatal(said)
	}
	if said, _ := letInPress(t, m, letInID+":silcord:201", "5"); !strings.Contains(said, "their page on cygnet.lol") || len(d.in) != 1 {
		t.Fatalf("%q %v", said, d.in)
	}
	if said, _ := letInPress(t, m, letInID+":silcord:299", "5"); !strings.Contains(said, "isn't on the line") {
		t.Fatal(said)
	}
	for _, id := range []string{letInID + ":silcord", letInID + ":silcord:x", letInID + ":elsewhere:200"} {
		if _, err := letInPress(t, m, id, "5"); err == nil {
			t.Fatalf("%s: let in", id)
		}
	}

	// Turned away: an admin takes someone waiting off the line.
	if _, err := cardPress(t, m.turnAway, turnAwayID+":silcord:201", "7"); err == nil || !strings.Contains(err.Error(), "only this server's admins can turn someone away") {
		t.Fatalf("a member turned someone away: %v", err)
	}
	if said, _ := cardPress(t, m.turnAway, turnAwayID+":silcord:200", "5"); !strings.Contains(said, "was let in already") {
		t.Fatal(said)
	}
	if _, err := ask(t, m, "join", map[string]any{"launch": "silcord", "user": "202"}); err != nil {
		t.Fatal(err)
	}
	if _, button := staffCard(t, cards); button != letInID+":silcord:202" {
		t.Fatal(button)
	}
	said, err = cardPress(t, m.turnAway, turnAwayID+":silcord:202", "5")
	if err != nil || !strings.Contains(said, "✕ <@5> turned <@202> away") {
		t.Fatalf("%q %v", said, err)
	}
	if said, _ := cardPress(t, m.turnAway, turnAwayID+":silcord:202", "5"); !strings.Contains(said, "isn't on the line") {
		t.Fatal(said)
	}
	if _, err := cardPress(t, m.turnAway, turnAwayID+":elsewhere:202", "5"); err == nil {
		t.Fatal("turned away on another server's line")
	}
}
