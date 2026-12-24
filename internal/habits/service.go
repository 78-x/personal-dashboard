package habits

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

type edit struct {
	Name        *string `json:"name"`
	Description *string `json:"description"`
}

func (in edit) validate(create bool) string {
	if in.Name == nil {
		if create || in.Description == nil {
			return "Provide a name or an editable field"
		}
	} else {
		s := strings.TrimSpace(*in.Name)
		if s == "" || utf8.RuneCountInString(s) > 100 || strings.IndexFunc(s, unicode.IsControl) >= 0 {
			return "Name must contain 1 to 100 printable characters"
		}
		*in.Name = s
	}
	if in.Description != nil && strings.ContainsRune(*in.Description, 0) {
		return "Description cannot contain NUL"
	}
	return ""
}

func parseDate(s string) (time.Time, bool) {
	d, err := time.Parse(time.DateOnly, s)
	return d, err == nil && d.Year() > 0
}

// UTC here represents civil dates, so DST never changes the length of a range.
func validRange(from, to string) bool {
	a, ok := parseDate(from)
	b, valid := parseDate(to)
	return ok && valid && !b.Before(a) && b.Before(a.AddDate(0, 0, 366))
}
