package recommendations

import (
	"testing"
	"time"
)

func TestFreshness(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for age, want := range map[time.Duration]int{-72 * time.Hour: 20, 0: 20, Step - 1: 20, Step: 19, 119 * time.Hour: 1, 120 * time.Hour: 0, 999 * time.Hour: 0} {
		r := Evaluate(now, now.Add(-age), "science", false, 0, 0)
		if r.Score != want || len(r.Reasons) == 0 {
			t.Error(age, r)
		}
	}
}

func TestScores(t *testing.T) {
	now := time.Unix(0, 0)
	for _, tc := range []struct {
		interest         bool
		weight, v, total int
	}{
		{false, 0, 0, 18}, {true, 3, 0, 54}, {false, -10, -1, -62}, {true, 10, 1, 108},
	} {
		r := Evaluate(now, now.Add(-12*time.Hour), "science", tc.interest, tc.weight, tc.v)
		b := r.Explanation
		if r.Score != tc.total || r.Score != b.Direct+b.Freshness+b.Interest+b.Learned {
			t.Error(tc, r)
		}
	}
}
