package update

import "testing"

func TestNewer(t *testing.T) {
	cases := []struct {
		a, b string
		want bool
	}{
		{"v0.2.2", "0.2.1", true},
		{"v0.2.1", "0.2.1", false},
		{"v0.2.1", "0.2.2", false},
		{"v0.2.10", "0.2.9", true},
		{"v1.0", "0.9.9", true},
		{"v0.3.0-beta", "0.2.9", true},
		{"bozuk", "0.2.1", false},
		{"v0.2.2", "", false},
	}
	for _, c := range cases {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %v, beklenen %v", c.a, c.b, got, c.want)
		}
	}
}
