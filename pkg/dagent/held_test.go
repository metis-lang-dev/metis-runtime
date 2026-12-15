package dagent

import "testing"

// A move held at the gate says whose it is and what it lacks: the domain, and the resources it does not hold (nina's
// narration: "no grant: not the holder" had no subject, and the model that told it made itself the holder).
func TestAHeldMoveSaysWhoDoesNotHoldWhat(t *testing.T) {
	for _, c := range []struct {
		d    string
		res  []string
		want string
	}{
		{"music", []string{"speaker"}, "no grant: music does not hold the speaker"},
		{"lights", []string{"living_room", "hall"}, "no grant: lights does not hold the living room or the hall"},
	} {
		if got := heldWhy(c.d, c.res); got != c.want {
			t.Errorf("%s %v: %q, want %q", c.d, c.res, got, c.want)
		}
	}
}
