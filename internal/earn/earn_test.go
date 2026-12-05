package earn

import (
	"slices"
	"testing"
	"time"
)

const day = 24 * time.Hour

var rules = []Rule{
	{Tenure: 14 * day, Every: 30 * day, Hold: 1},
	{Role: "elfenbein", Active: 50, Window: 30 * day},
	{Role: "porzellan", Active: 300, Window: 30 * day},
	{Role: "pate", Brought: 3, Every: 14 * day, Hold: 3},
	{Role: "mäzen", Brought: 10, Every: 7 * day, Hold: 5},
	{Role: "fresh", Active: 5, Window: 7 * day},
}

func TestPace(t *testing.T) {
	for _, c := range []struct {
		m     Member
		every time.Duration
		ok    bool
	}{
		{Member{Tenure: day}, 0, false},
		{Member{Tenure: 20 * day}, 30 * day, true},
		{Member{Tenure: day, Brought: 3}, 14 * day, true},
		{Member{Tenure: 20 * day, Brought: 12}, 7 * day, true},
	} {
		r, ok := Pace(rules, c.m)
		if ok != c.ok || r.Every != c.every {
			t.Errorf("%+v: %+v %v", c.m, r, ok)
		}
	}
}

// A rule asking for activity skua didn't count is unknown: it neither
// holds nor fails.
func TestKnown(t *testing.T) {
	elfenbein := rules[1]
	if elfenbein.Known(Member{}) || elfenbein.Holds(Member{}) {
		t.Fatal("unanswered, known")
	}
	if m := (Member{Active: map[time.Duration]int{30 * day: 49}}); !elfenbein.Known(m) || elfenbein.Holds(m) {
		t.Fatal("49 of 50")
	}
	if m := (Member{Active: map[time.Duration]int{30 * day: 50}}); !elfenbein.Holds(m) {
		t.Fatal("50 of 50")
	}
	if !rules[3].Known(Member{}) {
		t.Fatal("a rule asking nothing of skua, unknown")
	}
	if got := Windows(rules); !slices.Equal(got, []time.Duration{7 * day, 30 * day}) {
		t.Fatalf("windows %v", got)
	}
}

func TestNext(t *testing.T) {
	month := func(n int) map[time.Duration]int { return map[time.Duration]int{30 * day: n, 7 * day: 9} }
	for _, c := range []struct {
		m    Member
		want []string
	}{
		{Member{}, []string{"pate: 0 of 3 brought ▱▱▱▱▱"}},
		{Member{Brought: 2, Active: month(12)}, []string{"pate: 2 of 3 brought ▰▰▰▱▱", "elfenbein: 12 of 50 messages ▰▱▱▱▱"}},
		{Member{Brought: 4, Active: month(60)}, []string{"mäzen: 4 of 10 brought ▰▰▱▱▱", "porzellan: 60 of 300 messages ▰▱▱▱▱"}},
		{Member{Brought: 10, Active: month(400)}, nil},
	} {
		if got := Next(rules, c.m); !slices.Equal(got, c.want) {
			t.Errorf("%+v: %q, want %q", c.m, got, c.want)
		}
	}
}
