package ontolink

import (
	"strings"
	"testing"
)

// An act whose end will never be known (Done with "unknown") closes its ticket as a sent one that no reading will
// confirm: nothing is noted, nothing is undone, and a person's deed stays theirs to take back.

func procedures(r *rig) (out []string) {
	for _, c := range r.Journal {
		if c.Proc != nil {
			out = append(out, c.Proc.How)
		}
	}
	return out
}

// The ticket is closed and the director hears nothing, then or later. CONTROL: the same act confirmed is noted.
func TestNotKnownClosesTheTicketAndNotesNothing(t *testing.T) {
	r := newRig(t)
	tk, o, _ := r.Ask("owner", "air", "ON", nil)
	r.control("begin airing is admitted", o.Status == "admitted")
	if err := r.Done(tk, Outcome{Status: "unknown"}); err != nil || r.going("airing") != 0 {
		t.Fatalf("not known: %v; she takes airing to be going on (%d)", err, r.going("airing"))
	}
	r.Confirmed(tk)
	r.Done(tk, Outcome{Status: "confirmed"})
	if r.going("airing") != 0 {
		t.Errorf("a closed ticket was confirmed afterwards: going %d", r.going("airing"))
	}
	said := false
	for _, c := range r.Journal {
		said = said || strings.Contains(c.What, "not known, and closed")
	}
	if !said {
		t.Errorf("the link's log does not say that it was closed as not known: %+v", r.Journal)
	}
	again, o, _ := r.Ask("owner", "air", "ON", nil)
	r.control("the same act is admitted again", o.Status == "admitted")
	if r.Done(again, Outcome{Status: "confirmed"}); r.going("airing") != 1 {
		t.Errorf("CONTROL: confirmed, going %d", r.going("airing"))
	}
}

// A sent act that is then not known: closed, and a late reading confirms nothing.
func TestSentAndThenNotKnown(t *testing.T) {
	r := newRig(t)
	tk, o, _ := r.Ask("owner", "air", "ON", nil)
	r.control("begin airing is admitted", o.Status == "admitted")
	r.Done(tk, Outcome{Status: "sent"})
	r.Done(tk, Outcome{Status: "unknown"})
	if r.Confirmed(tk); r.going("airing") != 0 {
		t.Errorf("a reading after it was closed as not known: going %d", r.going("airing"))
	}
	again, o, _ := r.Ask("owner", "air", "ON", nil)
	r.control("the same act is admitted again", o.Status == "admitted")
	r.Done(again, Outcome{Status: "sent"})
	if r.Confirmed(again); r.going("airing") != 1 {
		t.Errorf("CONTROL: sent and confirmed by a reading, going %d", r.going("airing"))
	}
}

// A procedure the request began is left as it is. CONTROL: the same begin that did not happen is undone.
func TestNotKnownLeavesTheProcedureItBegan(t *testing.T) {
	r := newRig(t)
	tk, o, err := r.Ask("owner", "kitchen", "COOK", Frame{"recipe": "pancakes"})
	if err != nil || o.Status != "admitted" || tk.Proc == "" {
		t.Fatalf("begin cooking: %+v %+v %v", tk, o, err)
	}
	r.Done(tk, Outcome{Status: "unknown"})
	if got := procedures(r); len(got) != 1 || got[0] != ProcBegins {
		t.Fatalf("procedures crossed: %v, want its beginning alone", got)
	}
	stop, o, _ := r.Ask("owner", "kitchen", "STOP", nil)
	if o.Status != "admitted" || stop.Proc != tk.Proc {
		t.Errorf("a stop after it is for %q, want the procedure that may have begun, %q: %+v", stop.Proc, tk.Proc, o)
	}

	c := newRig(t)
	tk, o, _ = c.Ask("owner", "kitchen", "COOK", Frame{"recipe": "pancakes"})
	c.control("begin cooking is admitted", o.Status == "admitted")
	c.Done(tk, Outcome{Status: "failed"})
	if got := procedures(c); len(got) != 2 || got[1] != ProcNotBegun {
		t.Errorf("CONTROL: a begin that failed: procedures %v, want it undone", got)
	}
}

// A person's deed that is not known is theirs to take back, whether it was sent before or not, and once.
// CONTROLS: one that failed is not; her own is nobody's.
func TestNotKnownIsAPersonsToTakeBack(t *testing.T) {
	end := Frame{"number": "1", "force": "withdrawal"}
	for _, sentFirst := range []bool{false, true} {
		r := newRig(t)
		set, o, err := r.Ask("owner", "timers", "SET", Frame{"minutes": "10"})
		r.control("a timer is set at the owner's request", err == nil && o.Status == "admitted")
		if sentFirst {
			r.Done(set, Outcome{Status: "sent"})
		}
		r.Done(set, Outcome{Status: "unknown"})
		if n := len(r.DoneDeeds()); n != 1 {
			t.Errorf("sent first %v: %d deeds kept, want 1: %+v", sentFirst, n, r.DoneDeeds())
		}
		back, o, err := r.Ask("owner", "timers", "CANCEL", end)
		if err != nil || o.Status != "admitted" || o.Deed != "end" || o.Class != "timer" {
			t.Fatalf("sent first %v: the withdrawal after a deed not known: %+v %v", sentFirst, o, err)
		}
		r.Done(back, Outcome{Status: "unknown"}) // the withdrawal's own end is not known either: it took it back once
		if _, o, _ := r.Ask("owner", "timers", "CANCEL", end); o.Status != "declined" || o.Reason != "left" {
			t.Errorf("sent first %v: taken back once, a second withdrawal ended a timer again: %+v", sentFirst, o)
		}
	}

	r := newRig(t)
	set, o, _ := r.Ask("owner", "timers", "SET", Frame{"minutes": "10"})
	r.control("a timer is set at the owner's request", o.Status == "admitted")
	r.Done(set, Outcome{Status: "failed"})
	if _, o, _ := r.Ask("owner", "timers", "CANCEL", end); o.Status != "declined" || o.Reason != "left" {
		t.Errorf("CONTROL: a deed that failed was taken back: %+v", o)
	}
	hers, o, _ := r.Ask("nina", "timers", "SET", Frame{"minutes": "5"})
	if o.Status == "admitted" {
		r.Done(hers, Outcome{Status: "unknown"})
		if _, o, _ := r.Ask("owner", "timers", "CANCEL", end); o.Status != "declined" {
			t.Errorf("CONTROL: her own timer, not known, was a person's request to withdraw: %+v", o)
		}
	}
}

// A person's deed that was sent and then confirmed by a reading is kept once, not once at each of the two (claudia,
// s-9421bfa0 step 6, real processes: one play of the radio stood twice in what her host keeps). Kept twice, a second
// withdrawal took back what the first had taken back already. CONTROL: a deed confirmed at once is kept once too.
func TestSentAndConfirmedIsKeptOnce(t *testing.T) {
	end := Frame{"number": "1", "force": "withdrawal"}
	for _, sentFirst := range []bool{true, false} {
		r := newRig(t)
		set, o, err := r.Ask("owner", "timers", "SET", Frame{"minutes": "10"})
		r.control("a timer is set at the owner's request", err == nil && o.Status == "admitted")
		if sentFirst {
			r.Done(set, Outcome{Status: "sent"})
			r.Confirmed(set)
		} else {
			r.Done(set, Outcome{Status: "confirmed"})
		}
		if ds := r.DoneDeeds(); len(ds) != 1 {
			t.Errorf("sent first %v: %d deeds kept after one deed, want 1: %+v", sentFirst, len(ds), ds)
		}
		back, o, err := r.Ask("owner", "timers", "CANCEL", end)
		if err != nil || o.Status != "admitted" {
			t.Fatalf("sent first %v: the withdrawal: %+v %v", sentFirst, o, err)
		}
		r.Done(back, Outcome{Status: "confirmed"}) // the taking back is done at once, as a radio's stop is
		if _, o, _ := r.Ask("owner", "timers", "CANCEL", end); o.Status != "declined" || o.Reason != "left" {
			t.Errorf("sent first %v: taken back once, a second withdrawal was let through: %+v", sentFirst, o)
		}
		// and the withdrawal's own deed, sent and then confirmed, is kept once as well
		again, o, _ := r.Ask("owner", "timers", "SET", Frame{"minutes": "10"})
		r.control("a timer is set again", o.Status == "admitted")
		r.Done(again, Outcome{Status: "confirmed"})
		back, o, _ = r.Ask("owner", "timers", "CANCEL", end)
		r.control("the second timer's withdrawal is admitted", o.Status == "admitted")
		before := len(r.DoneDeeds())
		r.Done(back, Outcome{Status: "sent"})
		r.Confirmed(back)
		if n := len(r.DoneDeeds()) - before; n != 1 {
			t.Errorf("sent first %v: a withdrawal sent and confirmed added %d deeds, want 1: %+v", sentFirst, n, r.DoneDeeds())
		}
	}
}
