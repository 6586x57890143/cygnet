package store

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/disgoorg/snowflake/v2"
)

func TestWavesLetTheFrontInWithWhoeverTheyBrought(t *testing.T) {
	s, _ := launches(t, "wav", 913)
	ctx := context.Background()
	line(t, s, "wav", 1, 101, 102, 103)
	_ = s.Issue(ctx, "wav", hash("wav0"), 101, t0, t0.Add(48*time.Hour))
	if _, err := s.Vouch(ctx, hash("wav0"), 104, "", t0); err != nil {
		t.Fatal(err)
	}
	// 104 brought 105 in turn.
	if _, err := s.Release(ctx, "wav", 1, 1, admin, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.pool.Exec(ctx, "update line set released = 1 where launch = 'wav' and user_id = 104"); err != nil {
		t.Fatal(err)
	}
	if err := s.Issue(ctx, "wav", hash("wav1"), 104, t0, t0.Add(48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Vouch(ctx, hash("wav1"), 105, "", t0); err != nil {
		t.Fatal(err)
	}

	if w, err := s.Last(ctx, "wav"); err != nil || w.ID != 0 {
		t.Fatalf("no waves yet: %+v %v", w, err)
	}
	if err := s.SetStage(ctx, "wav", StageOpen, admin, t0); err != nil {
		t.Fatal(err)
	}
	flowing, _ := s.Flowing(ctx)
	if !hasLaunch(flowing, "wav") {
		t.Fatal("an open launch isn't flowing")
	}
	w, err := s.Admit(ctx, "wav", 2, "two to start", t0, 0)
	if err != nil || w.ID == 0 || w.Size != 2 || w.Admitted != 4 {
		t.Fatalf("first wave: %+v %v", w, err)
	}
	for _, u := range []int64{101, 102, 104, 105} {
		if p, _ := s.Where(ctx, "wav", snowflakeOf(u), t0); p.Admitted.IsZero() {
			t.Fatalf("%d not let in", u)
		}
	}
	if p, _ := s.Where(ctx, "wav", 103, t0); !p.Admitted.IsZero() {
		t.Fatal("103 let in early")
	}

	// They arrive; the wave counts them.
	c := &Codes{s.pool}
	for _, u := range []int64{101, 104} {
		if _, err := c.Arrive(ctx, 913, snowflakeOf(u), t0.Add(time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	if p, _ := s.Where(ctx, "wav", 101, t0); !p.Here {
		t.Fatal("101 arrived, not here")
	}
	if p, _ := s.Where(ctx, "wav", 102, t0); p.Here {
		t.Fatal("102 hasn't arrived, here")
	}
	last, _ := s.Last(ctx, "wav")
	if last.ID != w.ID || last.Admitted != 4 || last.Arrived != 2 || last.Why != "two to start" {
		t.Fatalf("last %+v", last)
	}
	var wave *int64
	var code []byte
	_ = s.pool.QueryRow(ctx, "select wave, code from joined where guild_id = 913 and user_id = 101").Scan(&wave, &code)
	if wave == nil || *wave != w.ID || code != nil {
		t.Fatalf("101 traced to wave %v, code %x", wave, code)
	}
	_ = s.pool.QueryRow(ctx, "select wave, code from joined where guild_id = 913 and user_id = 104").Scan(&wave, &code)
	if wave != nil || code == nil {
		t.Fatalf("104 traced to wave %v, code %x: their code is their cause", wave, code)
	}
	if err := s.Settle(ctx, w.ID, t0.Add(2*time.Minute)); err != nil {
		t.Fatal(err)
	}
	if last, _ = s.Last(ctx, "wav"); last.Settled.IsZero() {
		t.Fatal("not settled")
	}

	// The next wave takes who's left; then there's nobody.
	if w2, _ := s.Admit(ctx, "wav", 5, "the rest", t0, 0); w2.Size != 1 {
		t.Fatalf("second wave %+v", w2)
	}
	if w3, err := s.Admit(ctx, "wav", 5, "nobody", t0, 0); err != nil || w3.ID != 0 {
		t.Fatalf("a wave with nobody: %+v %v", w3, err)
	}
	if last, _ = s.Last(ctx, "wav"); last.Why != "the rest" {
		t.Fatalf("an empty wave was kept: %+v", last)
	}

	// An invite taken after its giver is in follows them.
	if _, err := s.pool.Exec(ctx, "update line set released = 2 where launch = 'wav' and user_id = 102"); err != nil {
		t.Fatal(err)
	}
	if err := s.Issue(ctx, "wav", hash("wav2"), 102, t0, t0.Add(48*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Vouch(ctx, hash("wav2"), 106, "", t0); err != nil {
		t.Fatal(err)
	}
	if n, err := s.Follow(ctx, "wav", t0); err != nil || n != 1 {
		t.Fatalf("follow: %d %v", n, err)
	}
	if v, _ := s.Verify(ctx, "wav"); v.Broken != 0 {
		t.Fatalf("ledger broken at %d", v.Broken)
	}
}

func TestValveAndSealedSignIns(t *testing.T) {
	s, _ := launches(t, "val", 914)
	ctx := context.Background()
	line(t, s, "val", 0, 111, 112)
	_ = s.Seal(ctx, "val", 112, []byte("sealed"), t0)
	if err := s.Valve(ctx, "val", 20, true, admin, t0); err != nil {
		t.Fatal(err)
	}
	if err := s.Valve(ctx, "val", 20, true, admin, t0); err != nil {
		t.Fatal(err)
	}
	l, _ := s.Get(ctx, "val")
	if l.Ceiling != 20 || !l.Paused {
		t.Fatalf("valve %+v", l)
	}
	_ = s.SetStage(ctx, "val", StageOpen, admin, t0)
	if flowing, _ := s.Flowing(ctx); hasLaunch(flowing, "val") {
		t.Fatal("a paused launch flows")
	}
	if got, _ := s.Sealed(ctx, "val", 10); len(got) != 0 {
		t.Fatalf("sealed before anyone's in: %v", got)
	}
	if _, err := s.Admit(ctx, "val", 2, "both", t0, 0); err != nil {
		t.Fatal(err)
	}
	got, _ := s.Sealed(ctx, "val", 10)
	if len(got) != 1 || got[0] != 112 {
		t.Fatalf("sealed %v", got)
	}
	ct, err := s.Unseal(ctx, "val", 112, t0)
	if err != nil || string(ct) != "sealed" {
		t.Fatalf("unseal: %q %v", ct, err)
	}
	if _, err := s.Unseal(ctx, "val", 112, t0); !errors.Is(err, ErrNotOnList) {
		t.Fatalf("unsealing twice: %v", err)
	}
	if got, _ := s.Sealed(ctx, "val", 10); len(got) != 0 {
		t.Fatalf("still sealed: %v", got)
	}
}

func hasLaunch(ls []Launch, name string) bool {
	for _, l := range ls {
		if l.Name == name {
			return true
		}
	}
	return false
}

func snowflakeOf(u int64) snowflake.ID { return snowflake.ID(u) }

// Someone already in the server some other way, untraced, whom a wave lets
// in is Inside until they're recorded as let in, and then traced to their
// wave with the time they really joined.
func TestInsideTracesWhoWasAlreadyIn(t *testing.T) {
	const guild = 921
	s, _ := launches(t, "ins", guild)
	ctx := context.Background()
	c := &Codes{s.pool}
	line(t, s, "ins", 1, 101, 102, 103)
	for _, u := range []int64{101, 103} {
		if _, err := c.Arrive(ctx, guild, snowflakeOf(u), t0); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := s.Inside(ctx, "ins"); err != nil || len(got) != 0 {
		t.Fatalf("inside before a wave: %v %v", got, err)
	}
	if err := s.SetStage(ctx, "ins", StageOpen, admin, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Admit(ctx, "ins", 2, "two", t0, 0); err != nil {
		t.Fatal(err)
	}
	// 101 is in and let in; 102 is let in but not here; 103 isn't let in.
	got, err := s.Inside(ctx, "ins")
	if err != nil || len(got) != 1 || got[0] != 101 {
		t.Fatalf("inside: %v %v", got, err)
	}
	if _, err := c.Arrive(ctx, guild, 101, t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if by, err := c.Traced(ctx, guild, 101); err != nil || !by {
		t.Fatalf("traced %v %v", by, err)
	}
	if got, _ := s.Inside(ctx, "ins"); len(got) != 0 {
		t.Fatalf("still inside once traced: %v", got)
	}
	if by, _ := c.Traced(ctx, guild, 103); by {
		t.Fatal("someone no wave let in is traced")
	}
	tree, _ := c.Tree(ctx, guild)
	if len(tree) != 2 || tree[0].User != 101 || !tree[0].At.Equal(t0) {
		t.Fatalf("tree: %+v", tree)
	}
}

// Someone let in by hand is in a wave of their own, with whoever they
// brought, and the valve's last wave is still the one it opened.
func TestLetInByHand(t *testing.T) {
	s, _ := launches(t, "hand", 922)
	ctx := context.Background()
	line(t, s, "hand", 1, 101, 102)
	if err := s.SetStage(ctx, "hand", StageOpen, admin, t0); err != nil {
		t.Fatal(err)
	}
	w, err := s.Admit(ctx, "hand", 1, "one", t0, 0)
	if err != nil || w.ID == 0 {
		t.Fatalf("%+v %v", w, err)
	}
	if err := s.LetIn(ctx, "hand", 102, admin, t0.Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	if p, _ := s.Where(ctx, "hand", 102, t0); p.Admitted.IsZero() {
		t.Fatal("not let in")
	}
	if last, _ := s.Last(ctx, "hand"); last.ID != w.ID {
		t.Fatalf("the valve reads the hand's wave as its last: %+v", last)
	}
	if err := s.LetIn(ctx, "hand", 102, admin, t0); !errors.Is(err, ErrLetIn) {
		t.Fatalf("twice: %v", err)
	}
	if err := s.LetIn(ctx, "hand", 199, admin, t0); !errors.Is(err, ErrNotOnList) {
		t.Fatalf("someone not on it: %v", err)
	}
	// Turned away: someone let in can't be, someone waiting is taken off.
	if err := s.TurnAway(ctx, "hand", 102, admin, t0); !errors.Is(err, ErrLetIn) {
		t.Fatalf("turning away someone let in: %v", err)
	}
	line(t, s, "hand", 3, 103)
	if err := s.TurnAway(ctx, "hand", 103, admin, t0); err != nil {
		t.Fatal(err)
	}
	if err := s.TurnAway(ctx, "hand", 103, admin, t0); !errors.Is(err, ErrNotOnList) {
		t.Fatalf("twice: %v", err)
	}
	if v, err := s.Verify(ctx, "hand"); err != nil || v.Broken != 0 || len(v.Mismatches) != 0 {
		t.Fatalf("ledger %+v %v", v, err)
	}
}

// The line takes people while the server is open, not once it's closed,
// and a wave lets in only whoever has waited long enough.
func TestWavesWait(t *testing.T) {
	s, _ := launches(t, "wait", 923)
	ctx := context.Background()
	if err := s.SetStage(ctx, "wait", StageOpen, admin, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Join(ctx, "wait", 101, "", nil, t0); err != nil {
		t.Fatalf("joining while open: %v", err)
	}
	if w, err := s.Admit(ctx, "wait", 5, "early", t0.Add(time.Hour), 24*time.Hour); err != nil || w.ID != 0 {
		t.Fatalf("a wave before anyone waited a day: %+v %v", w, err)
	}
	if w, err := s.Admit(ctx, "wait", 5, "a day on", t0.Add(25*time.Hour), 24*time.Hour); err != nil || w.Size != 1 {
		t.Fatalf("a day on: %+v %v", w, err)
	}
	if err := s.SetStage(ctx, "wait", StageClosed, admin, t0); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Join(ctx, "wait", 102, "", nil, t0); !errors.Is(err, ErrClosed) {
		t.Fatalf("joining once closed: %v", err)
	}
}
