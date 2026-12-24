package recommendations

import (
	"fmt"
	"time"
)

const (
	Interest   = 30
	Multiplier = 2
	Bound      = 10
	Positive   = 40
	Negative   = -60
	FreshMax   = 20
	Step       = 6 * time.Hour
)

type Breakdown struct {
	Interest  int `json:"interestBonus"`
	Learned   int `json:"learnedPreference"`
	Freshness int `json:"freshnessBonus"`
	Direct    int `json:"articleFeedback"`
}
type Ranking struct {
	Score       int       `json:"score"`
	Feedback    string    `json:"feedback"`
	Explanation Breakdown `json:"explanation"`
	Reasons     []string  `json:"reasons"`
}

func label(v int) string {
	switch v {
	case 1:
		return "interesting"
	case -1:
		return "not_interesting"
	}
	return "none"
}

func Evaluate(now, published time.Time, category string, interested bool, weight, value int) Ranking {
	b := Breakdown{Learned: Multiplier * weight, Freshness: FreshMax - int(min(max(now.Sub(published)/Step, 0), FreshMax))}
	var reasons []string
	if interested {
		b.Interest = Interest
		reasons = append(reasons, fmt.Sprintf("You selected %s as an interest (+%d).", category, b.Interest))
	}
	if b.Learned != 0 {
		reasons = append(reasons, fmt.Sprintf("Your feedback on %s contributes %+d points.", category, b.Learned))
	}
	switch value {
	case 1:
		b.Direct = Positive
		reasons = append(reasons, fmt.Sprintf("You marked this article interesting (%+d).", b.Direct))
	case -1:
		b.Direct = Negative
		reasons = append(reasons, fmt.Sprintf("You marked this article not interesting (%+d).", b.Direct))
	}
	reasons = append(reasons, fmt.Sprintf("Publication time adds %d of %d freshness points.", b.Freshness, FreshMax))
	return Ranking{b.Interest + b.Learned + b.Freshness + b.Direct, label(value), b, reasons}
}
