package metishome

import "testing"

// A rule's event that carries a not-done outcome (one no request asked for) is told by that outcome, never as
// noticed; a plain event is noticed; a result is told by its status. CONTROL: an event without a status.
func TestAnEventWithAnOutcomeIsToldByIt(t *testing.T) {
	for _, c := range []struct {
		r    map[string]any
		want string
	}{
		{map[string]any{"domain": "agenda", "kind": "event", "status": "failed", "text": "It did not reach the list."},
			"agenda failed: It did not reach the list."},
		{map[string]any{"domain": "agenda", "kind": "event", "text": "It is on the list."},
			"agenda noticed: It is on the list."},
		{map[string]any{"domain": "agenda", "kind": "result", "status": "refused", "text": "That one is yours."},
			"agenda refused: That one is yours."},
	} {
		if got := ReasoningLine(c.r); got != c.want {
			t.Errorf("%v: %q, want %q", c.r, got, c.want)
		}
	}
}
