package dagent

import "testing"

// An outcome a rule produces with no request open (a host's write failed after the call was answered) answers
// nobody, and is still that outcome: the event carries it as its status, so what tells it says not done, never
// noticed (revisor's narration-heldout.md: write_failed was told as [noticed]). A done with none stays a plain
// event; an outcome that answers a request is a result, as before. CONTROL: without the status, a failure reads as
// noticed.
func TestAnOutcomeNobodyAskedForIsStillThatOutcome(t *testing.T) {
	r := NewReplier("agenda", map[string]string{
		"write_failed": "It did not reach {C}, so it is not done.",
		"put_it":       "I put it on {C}.",
	}, map[string]string{"done": "done", "refused": "refused", "failed": "failed"},
		map[string]bool{"cmd_event": true}, nil, nil, nil, nil)
	one := func(ev Ev) Reply {
		out := r.Fired(ev, 1, 1, Counts{N: map[string]int{}}, "")
		if len(out) != 1 {
			t.Fatalf("%s: %d replies", ev.Name, len(out))
		}
		return out[0]
	}
	f := one(Ev{Name: "write_failed[C=shopping]", Consume: []KV{{K: "unwritten(shopping)", V: 1}},
		Produce: map[string]int{"failed(agenda)": 1}})
	if f.Get("kind") != "event" || f.Get("status") != "failed" || f.Get("id") != nil {
		t.Errorf("the failure nobody asked for: kind %v status %v id %v", f.Get("kind"), f.Get("status"), f.Get("id"))
	}
	if f.Get("reason") != "It did not reach shopping, so it is not done" {
		t.Errorf("its reason: %v", f.Get("reason"))
	}
	if d := one(Ev{Name: "put_it[C=shopping]", Produce: map[string]int{"done(agenda)": 1}}); d.Get("kind") != "event" || d.Get("status") != nil {
		t.Errorf("a done nobody asked for: kind %v status %v", d.Get("kind"), d.Get("status"))
	}
	r.Submitted("e1", "cmd_event(nina_cal)", "agenda")
	if a := one(Ev{Name: "put_it[C=nina_cal]", Consume: []KV{{K: "cmd_event(nina_cal)", V: 1}},
		Produce: map[string]int{"failed(agenda)": 1}}); a.Get("kind") != "result" || a.Get("id") != "e1" || a.Get("status") != "failed" {
		t.Errorf("the failure that answers a request: kind %v id %v status %v", a.Get("kind"), a.Get("id"), a.Get("status"))
	}
}

// An event's status is only a not-done outcome: a done would read as something asked.
func TestAnEventsStatusIsOnlyANotDoneOutcome(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("an event with status done was let through")
		}
	}()
	NewReply("agenda", "event", F{"text": "x", "status": "done"})
}
