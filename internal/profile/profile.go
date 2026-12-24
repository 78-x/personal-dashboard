package profile

import (
	"slices"
	"strings"
	"time"
)

type Input struct {
	BirthDate string   `json:"birthDate"`
	Interests []string `json:"interests"`
}
type View struct {
	Input
	Age    int    `json:"age"`
	Zodiac string `json:"zodiacSign"`
}

func (in Input) validate(today time.Time) map[string]string {
	fields := map[string]string{}
	d, err := time.Parse(time.DateOnly, in.BirthDate)
	if err != nil || d.Year() < 1 {
		fields["birthDate"] = "Use a valid YYYY-MM-DD date"
	} else if in.BirthDate > today.Format(time.DateOnly) {
		fields["birthDate"] = "Birth date cannot be in the future"
	}
	if in.Interests == nil {
		fields["interests"] = "Provide an array of category slugs"
	}
	slices.Sort(in.Interests)
	for i, s := range in.Interests {
		if s == "" || strings.ContainsRune(s, 0) || i > 0 && s == in.Interests[i-1] {
			fields["interests"] = "Use nonempty, unique category slugs"
			break
		}
	}
	return fields
}

// Compare calendar fields directly. A February 29 birthday advances on March 1 in common years.
func (in Input) view(today time.Time) View {
	birth, _ := time.Parse(time.DateOnly, in.BirthDate)
	age := today.Year() - birth.Year()
	if today.Month() < birth.Month() || today.Month() == birth.Month() && today.Day() < birth.Day() {
		age--
	}
	return View{in, age, zodiac(birth)}
}

func zodiac(d time.Time) string {
	starts := [...]int{20, 19, 21, 20, 21, 21, 23, 23, 23, 23, 22, 22}
	signs := [...]string{"capricorn", "aquarius", "pisces", "aries", "taurus", "gemini", "cancer", "leo", "virgo", "libra", "scorpio", "sagittarius", "capricorn"}
	m := int(d.Month()) - 1
	if d.Day() >= starts[m] {
		m++
	}
	return signs[m]
}
