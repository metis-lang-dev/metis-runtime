package ontolink

import "testing"

// A procedure's crossing is typed (Crossing.Proc), and its journal line is the one the link always wrote: a log
// reader sees no change, and a host never reads the line again (nina-narratives s-30d5fdc4 X2).
func TestAProcedureCrossingIsTypedAndItsLineIsAsBefore(t *testing.T) {
	for _, c := range []struct {
		p    Procedure
		line string
	}{
		{Procedure{ID: "p3", Plugin: "kitchen", How: ProcBegins, Class: "cooking"}, "procedure p3 of kitchen begins (cooking)"},
		{Procedure{ID: "p3", Plugin: "kitchen", How: ProcNotBegun}, "procedure p3 did not begin"},
		{Procedure{ID: "p3", Plugin: "kitchen", How: ProcOver}, "procedure p3 is over"},
		{Procedure{ID: "p3", Plugin: "kitchen", How: ProcWaitOver, Wait: "rest"}, "procedure p3: wait rest is over"},
	} {
		if got := c.p.text(); got != c.line {
			t.Errorf("%+v: %q, not %q", c.p, got, c.line)
		}
	}
	var l Link
	l.logProc(Procedure{ID: "p1", Plugin: "kitchen", How: ProcBegins, Class: "cooking"}, "")
	l.log("link", "host", "procedure p1 of kitchen begins (cooking)", "") // CONTROL: the same words, no procedure
	if len(l.Journal) != 2 || l.Journal[0].Proc == nil || l.Journal[0].Proc.Class != "cooking" || l.Journal[1].Proc != nil {
		t.Fatalf("journal: %+v", l.Journal)
	}
}

func TestABeginAndItsUndoingCrossTyped(t *testing.T) {
	r := newRig(t)
	tk, o, err := r.Ask("owner", "kitchen", "COOK", Frame{"recipe": "pancakes"})
	if err != nil || o.Status != "admitted" || tk.Proc == "" {
		t.Fatalf("begin cooking: %+v %+v %v", tk, o, err)
	}
	r.Done(tk, Outcome{Status: "declined"})
	var got []Procedure
	for _, c := range r.Journal {
		if c.Proc != nil {
			if c.What != c.Proc.text() || c.From != "link" || c.To != "link" {
				t.Errorf("a crossing that says another thing than its procedure: %+v %+v", c, *c.Proc)
			}
			got = append(got, *c.Proc)
		}
	}
	want := []Procedure{{ID: tk.Proc, Plugin: "kitchen", How: ProcBegins, Class: "cooking"}, {ID: tk.Proc, Plugin: "kitchen", How: ProcNotBegun}}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Fatalf("procedures crossed: %+v, not %+v", got, want)
	}
}
