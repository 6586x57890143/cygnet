package invite

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/disgo/rest"
	"github.com/disgoorg/snowflake/v2"

	"github.com/6586x57890143/cygnet/internal/core/coretest"
)

// A dm is the user's own channel, numbered 9000 and their ID.
func (f *fleet) CreateDMChannel(user snowflake.ID, _ ...rest.RequestOpt) (*discord.DMChannel, error) {
	if f.dmErr != nil {
		return nil, f.dmErr
	}
	var ch discord.DMChannel
	err := json.Unmarshal([]byte(`{"id":"`+snowflake.ID(9000+user).String()+`","type":1}`), &ch)
	return &ch, err
}

func (f *fleet) CreateMessage(ch snowflake.ID, msg discord.MessageCreate, _ ...rest.RequestOpt) (*discord.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.dms == nil {
		f.dms = map[snowflake.ID][]discord.MessageCreate{}
	}
	f.dms[ch-9000] = append(f.dms[ch-9000], msg)
	return &discord.Message{}, nil
}

// lobbied is guild 3 keeping weiß (role 40) as its base: 5 is in the lobby,
// 50 and 51 are inside, 52 is a bot inside.
func lobbied() (*Module, *memory, *fleet) {
	m, s := setup()
	f := m.discord.(*fleet)
	f.roles = []discord.Role{{ID: 3, Name: "@everyone"}, {ID: 40, Name: "weiß"}}
	f.members[3] = []snowflake.ID{5, 50, 51, 52}
	f.held = map[snowflake.ID][]snowflake.ID{50: {40}, 51: {40}, 52: {40}}
	m.Base(func(g snowflake.ID) string {
		if g == 3 {
			return "weiß"
		}
		return ""
	})
	return m, s, f
}

// asking is user pressing customID, with the reply they get: a new message
// or the one the button is on, updated.
func asking(t *testing.T, m *Module, customID string, edit func(map[string]any)) (string, error) {
	t.Helper()
	e, sent := coretest.Button(t, customID, edit)
	var got []discord.LayoutComponent
	e.Respond = func(_ discord.InteractionResponseType, d discord.InteractionResponseData, _ ...rest.RequestOpt) error {
		switch v := d.(type) {
		case discord.MessageCreate:
			*sent = append(*sent, v)
			got = v.Components
		case discord.MessageUpdate:
			got = *v.Components
		}
		return nil
	}
	if err := m.ask(context.Background(), e); err != nil {
		return "", err
	}
	return coretest.Text("", got), nil
}

// picked is user 5 picking who in the user select, a bot if bot.
func picked(who string, bot bool) func(map[string]any) {
	return func(p map[string]any) {
		p["data"] = map[string]any{
			"custom_id": askID + ":who:3", "component_type": 5, "values": []any{who},
			"resolved": map[string]any{"users": map[string]any{who: map[string]any{"id": who, "username": "u", "bot": bot}}},
		}
	}
}

func told(t *testing.T, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Fatalf("got %v, want %q", err, want)
	}
}

func TestAskSomeoneInside(t *testing.T) {
	m, s, f := lobbied()
	text, err := asking(t, m, askID, nil)
	if err != nil || !strings.Contains(text, "who do you know inside") {
		t.Fatalf("%q %v", text, err)
	}
	for _, c := range []struct {
		who  string
		bot  bool
		want string
	}{
		{"5", false, "someone other than you"},
		{"52", true, "not a bot"},
		{"7", false, "isn't inside"},
	} {
		_, err := asking(t, m, askID+":who:3", picked(c.who, c.bot))
		told(t, err, c.want)
	}
	f.dmErr = &rest.Error{Code: rest.JSONErrorCodeCannotSendMessagesToThisUser}
	_, err = asking(t, m, askID+":who:3", picked("50", false))
	told(t, err, "doesn't take dms")
	f.dmErr = nil
	if text, err := asking(t, m, askID+":who:3", picked("50", false)); err != nil || !strings.Contains(text, "✓ asked <@50>") {
		t.Fatalf("%q %v", text, err)
	}
	dm := f.dms[50]
	if len(dm) != 1 || !strings.Contains(coretest.Text("", dm[0].Components), "is in the lobby and asks you to let them in") {
		t.Fatalf("dm %v", dm)
	}
	if ids(dm[0].Components) != "invite-ask:yes:3:5 invite-ask:no:3:5 " {
		t.Fatalf("dm buttons %s", ids(dm[0].Components))
	}
	_, err = asking(t, m, askID+":who:3", picked("51", false))
	told(t, err, "a moment ago")

	// Not now; then yes, with no links to give, then with one.
	if text, _ := asking(t, m, askID+":no:3:5", as("50", true)); !strings.Contains(text, "not now") {
		t.Fatal(text)
	}
	_, err = asking(t, m, askID+":yes:3:5", as("50", true))
	told(t, err, "no links left")
	s.each[3] = 1
	text, err = asking(t, m, askID+":yes:3:5", as("50", true))
	if err != nil || !strings.Contains(text, "✓ you let <@5> in") {
		t.Fatalf("%q %v", text, err)
	}
	if strings.Join(f.given, ",") != "3/5/40" {
		t.Fatalf("given %v", f.given)
	}
	if by, _ := s.Traced(context.Background(), 3, 5); !by || s.codes[0].Owner != 50 {
		t.Fatal("not traced to 50's link")
	}
	f.held[5] = []snowflake.ID{40}
	if text, _ := asking(t, m, askID+":yes:3:5", as("51", true)); !strings.Contains(text, "is in already") {
		t.Fatal(text)
	}
	if _, err := asking(t, m, askID, func(p map[string]any) { p["member"].(map[string]any)["roles"] = []any{"40"} }); err == nil {
		t.Fatal("someone inside asked")
	}
}

func TestAskRefusals(t *testing.T) {
	m, _, f := lobbied()
	_, err := asking(t, m, askID+":yes:3:5", as("7", true))
	told(t, err, "not inside")
	f.members[3] = []snowflake.ID{50}
	if text, _ := asking(t, m, askID+":yes:3:5", as("50", true)); !strings.Contains(text, "left the server") {
		t.Fatal(text)
	}
	for id, want := range map[string]string{
		askID + ":who:x":   "older cygnet",
		askID + ":who:99":  "isn't in that server",
		askID + ":nope":    "older cygnet",
		askID + ":yes:3:x": "older cygnet",
		askID + ":who:30":  "lets everyone in",
	} {
		_, err := asking(t, m, id, nil)
		told(t, err, want)
	}
	_, err = asking(t, m, askID, as("5", true))
	told(t, err, "works in the server")
	m.Gate(func(snowflake.ID) bool { return false })
	_, err = asking(t, m, askID, nil)
	told(t, err, "invite is off")
}
