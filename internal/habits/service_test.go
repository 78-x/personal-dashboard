package habits

import (
	"strings"
	"testing"
)

func TestRange(t *testing.T) {
	for _, tc := range []struct {
		a, b string
		ok   bool
	}{
		{"2024-01-01", "2024-12-31", true}, {"2024-01-01", "2025-01-01", false},
		{"2024-02-29", "2024-02-29", true}, {"2023-02-29", "2023-03-01", false},
		{"2024-03-01", "2024-02-29", false}, {"", "2024-01-01", false}, {"0000-01-01", "0000-01-02", false},
	} {
		if validRange(tc.a, tc.b) != tc.ok {
			t.Error(tc)
		}
	}
}
func TestNames(t *testing.T) {
	for _, s := range []string{"", " \t ", strings.Repeat("界", 101), "a\nb"} {
		if (edit{Name: &s}).validate(true) == "" {
			t.Error("accepted invalid name")
		}
	}
	s := " " + strings.Repeat("界", 100) + " "
	if (edit{Name: &s}).validate(true) != "" || s != strings.TrimSpace(s) {
		t.Error("valid name")
	}
}
