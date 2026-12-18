package metishome

import "testing"

// A caller that stopped waiting is told Pending; the outcome that comes later names its request and is Final. Progress
// and a thing noticed are not.
func TestAPendingRequestsOutcomeNamesItAndIsFinal(t *testing.T) {
	if !(Outcome{Status: "pending"}).Pending() || (Outcome{Status: "done"}).Pending() {
		t.Error("Pending")
	}
	r := Reasoning{Kind: "result", Status: "done", Reply: map[string]any{"id": "proposal-1"}}
	if !r.Final() || r.Request() != "proposal-1" {
		t.Errorf("a request's outcome: final %v, request %q", r.Final(), r.Request())
	}
	for _, c := range []Reasoning{{Kind: "result", Status: "progress"}, {Kind: "event", Status: "done"}, {Kind: "result", Status: "pending"}} {
		if c.Final() {
			t.Errorf("CONTROL: %s %s is final", c.Kind, c.Status)
		}
	}
	if (Reasoning{Kind: "event"}).Request() != "" {
		t.Error("CONTROL: a thing noticed names no request")
	}
}
