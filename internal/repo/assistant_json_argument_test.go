package repo

import "testing"

// MariaDB rejects MySQL's CAST(... AS JSON), so every JSON_SET argument has to
// use a form both servers accept. Guard the dialect mapping itself: the write
// sites only differ by the value they pass in.
func TestAssistantJSONArgumentIsPortable(t *testing.T) {
	cases := []struct {
		dialector string
		arg       string
		want      string
	}{
		{"sqlite", "?", "json(?)"},
		{"sqlite", "'true'", "json('true')"},
		{"mysql", "?", "JSON_EXTRACT(?, '$')"},
		{"mysql", "'true'", "JSON_EXTRACT('true', '$')"},
		{"mysql", "(JSON_ARRAYAGG(x))", "JSON_EXTRACT((JSON_ARRAYAGG(x)), '$')"},
	}
	for _, c := range cases {
		if got := assistantJSONArgument(c.dialector, c.arg); got != c.want {
			t.Fatalf("%s %q: got %q, want %q", c.dialector, c.arg, got, c.want)
		}
	}
}
