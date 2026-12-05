package invite

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/disgoorg/disgo/discord"
	"github.com/disgoorg/snowflake/v2"

	"github.com/6586x57890143/cygnet/internal/earn"
	"github.com/6586x57890143/cygnet/internal/store"
)

const day = 24 * time.Hour

// earning is a server whose members are held to weiss's rules: weiß 900,
// pate 901, mäzen 902.
func earning(t *testing.T) (*Module, *memory, *fleet) {
	t.Helper()
	m, s := setup()
	f := m.discord.(*fleet)
	f.roles = []discord.Role{{ID: 900, Name: "weiß"}, {ID: 901, Name: "pate"}, {ID: 902, Name: "mäzen"}, {ID: 903, Name: "elfenbein"}}
	f.members[3] = []snowflake.ID{5, 50, 51, 52}
	f.held = map[snowflake.ID][]snowflake.ID{5: {900}, 50: {900, 902}, 51: {900, 901}}
	s.each[3] = 1
	s.brought = map[snowflake.ID]int{5: 3, 51: 1, 52: 5}
	s.earned[51] = store.Earned{Roles: []string{"pate"}}
	m.Base(func(snowflake.ID) string { return "weiß" }).Earn(func(g snowflake.ID) []earn.Rule {
		if g != 3 {
			return nil
		}
		return []earn.Rule{
			{Tenure: 14 * day, Every: 30 * day, Hold: 1},
			{Role: "pate", Brought: 3, Every: 14 * day, Hold: 3},
			{Role: "mäzen", Brought: 10, Every: 7 * day, Hold: 5},
			{Role: "elfenbein", Active: 50, Window: 30 * day},
		}
	})
	return m, s, f
}

func TestEarn(t *testing.T) {
	m, s, f := earning(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	m.earning(ctx) // one sweep, then stops

	// 5 brought three and is given pate; 51 brought one, and loses the
	// pate cygnet gave; 50 keeps the mäzen an admin gave; 52 isn't let in.
	if !slices.Equal(f.given, []string{"3/5/901"}) || !slices.Equal(f.taken, []string{"3/51/901"}) {
		t.Fatalf("given %v, taken %v", f.given, f.taken)
	}
	if got := s.earned[5]; !slices.Equal(got.Roles, []string{"pate"}) || got.Invites != 1 {
		t.Fatalf("5 earned %+v", got)
	}
	if got := s.earned[51]; len(got.Roles) != 0 || got.Invites != 0 {
		t.Fatalf("51 earned %+v", got)
	}
	if _, ok := s.earned[52]; ok {
		t.Fatal("52, still in the lobby, earned")
	}

	// An hour on: nothing more, as the pate's next link is two weeks off.
	f.held[5] = append(f.held[5], 901)
	m.now = func() time.Time { return joinedAt.Add(2 * time.Hour) }
	if err := m.earnIn(context.Background(), 3); err != nil {
		t.Fatal(err)
	}
	if len(f.given) != 1 || s.earned[5].Invites != 1 {
		t.Fatalf("given %v, earned %+v", f.given, s.earned[5])
	}
	// Two weeks on, another; two weeks after that, holding three unused,
	// none.
	m.now = func() time.Time { return joinedAt.Add(15 * day) }
	if err := m.earnIn(context.Background(), 3); err != nil || s.earned[5].Invites != 2 {
		t.Fatalf("%+v %v", s.earned[5], err)
	}
	m.now = func() time.Time { return joinedAt.Add(30 * day) }
	if err := m.earnIn(context.Background(), 3); err != nil || s.earned[5].Invites != 2 {
		t.Fatalf("holding three unused: %+v %v", s.earned[5], err)
	}
	// Someone took pate away from 5 by hand: it's given again, as the rule
	// still holds.
	f.held[5] = []snowflake.ID{900}
	if err := m.earnIn(context.Background(), 3); err != nil || len(f.given) != 2 {
		t.Fatalf("given %v %v", f.given, err)
	}
}

// The panel counts what a member earned, and shows the next role they can
// earn by bringing people in.
func TestEarnedPanel(t *testing.T) {
	m, s, _ := earning(t)
	s.earned[5] = store.Earned{Invites: 2}
	text, _, err := run(t, m, as("5", false))
	if err != nil || !strings.Contains(text, "3 of 3 links left to make") || !strings.Contains(text, "mäzen: 3 of 10 brought ▰▱▱▱▱") {
		t.Fatalf("%q %v", text, err)
	}
	// Links off: what they earned waits.
	s.each[3] = 0
	if text, _, _ := run(t, m, as("5", false)); !strings.Contains(text, "haven't let members make links") {
		t.Fatal(text)
	}
}

// hub is skua over the hub: how many messages each member sent, or err.
type hub struct {
	active map[string]int
	err    error
	asked  []string
}

func (h *hub) Call(_ context.Context, method string, in, out any) error {
	b, _ := json.Marshal(in)
	h.asked = append(h.asked, method+" "+string(b))
	if h.err != nil {
		return h.err
	}
	b, _ = json.Marshal(map[string]any{"active": h.active})
	return json.Unmarshal(b, out)
}

// Activity comes from skua; while she doesn't answer, the rules asking for
// it give and take nothing.
func TestEarnActive(t *testing.T) {
	m, s, f := earning(t)
	f.held[51] = append(f.held[51], 903)
	s.earned[51] = store.Earned{Roles: []string{"pate", "elfenbein"}}

	// No hub: elfenbein is neither given nor taken.
	if err := m.earnIn(context.Background(), 3); err != nil {
		t.Fatal(err)
	}
	if slices.Contains(f.taken, "3/51/903") || slices.ContainsFunc(f.given, func(g string) bool { return strings.HasSuffix(g, "/903") }) {
		t.Fatalf("given %v, taken %v", f.given, f.taken)
	}
	// skua failing: the same.
	h := &hub{err: errors.New("skua busy")}
	m.Ask(h)
	if err := m.earnIn(context.Background(), 3); err != nil || slices.Contains(f.taken, "3/51/903") {
		t.Fatalf("taken %v %v", f.taken, err)
	}
	if len(h.asked) != 1 || h.asked[0] != `skua.check {"guild":"3","days":30,"users":["5","50","51"]}` {
		t.Fatalf("asked %q", h.asked)
	}
	// skua answering: 5 sent 60 and is given elfenbein, 51 sent 10 and
	// loses the elfenbein cygnet gave.
	h.err, h.active = nil, map[string]int{"5": 60, "51": 10}
	if err := m.earnIn(context.Background(), 3); err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(f.given, "3/5/903") || !slices.Contains(f.taken, "3/51/903") || slices.Contains(s.earned[51].Roles, "elfenbein") {
		t.Fatalf("given %v, taken %v, 51 %+v", f.given, f.taken, s.earned[51])
	}
	// The panel says how close 5 is, by skua's count.
	h.active = map[string]int{"5": 12}
	text, _, err := run(t, m, as("5", false))
	if err != nil || !strings.Contains(text, "elfenbein: 12 of 50 messages") {
		t.Fatalf("%q %v", text, err)
	}
}
