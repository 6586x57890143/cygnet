package earn

import (
	"testing"
	"time"
)

const day = 24 * time.Hour

var rules = []Rule{
	{Tenure: 14 * day, Every: 30 * day, Hold: 1},
	{Role: "pate", Brought: 3, Every: 14 * day, Hold: 3},
	{Role: "mäzen", Brought: 10, Every: 7 * day, Hold: 5},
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

func TestNext(t *testing.T) {
	for m, want := range map[Member]string{
		{Brought: 0}:  "pate: 0 of 3 brought ▱▱▱▱▱",
		{Brought: 2}:  "pate: 2 of 3 brought ▰▰▰▱▱",
		{Brought: 4}:  "mäzen: 4 of 10 brought ▰▰▱▱▱",
		{Brought: 10}: "",
	} {
		if got := Next(rules, m); got != want {
			t.Errorf("%+v: %q, want %q", m, got, want)
		}
	}
}
