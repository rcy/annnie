package topic

import "testing"

func TestPrepend(t *testing.T) {
	for _, tc := range []struct{ text, current, want string }{
		{"new", "", "new"},
		{"new", "old", "new | old"},
		{"new", "b | a", "new | b | a"},
	} {
		if got := Prepend(tc.text, tc.current); got != tc.want {
			t.Errorf("Prepend(%q, %q) = %q, want %q", tc.text, tc.current, got, tc.want)
		}
	}
}
