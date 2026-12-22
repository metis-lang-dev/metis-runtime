package metishome

import (
	"errors"
	"fmt"
	"reflect"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/metis-lang-dev/metis-runtime/pkg/dagent"
)

type whyRef struct {
	Run   string
	Seq   int
	Event string
}

func refOf(r Reasoning) (whyRef, bool) {
	ref, _ := r.Reply["ref"].(map[string]any)
	run, _ := ref["run"].(string)
	seq, _ := ref["seq"].(float64)
	ev, _ := ref["event"].(string)
	return whyRef{run, int(seq), ev}, run != "" && ev != "" && seq > 0
}

// opened: the fixture (fixture_test.go), with every reasoning's ref of the domain kept.
func opened(t *testing.T, o Options, domain string) (*Service, func() []whyRef) {
	t.Helper()
	return openedWith(t, o, domain, nil, nil)
}

// openedWith: opened, edit given the domains before they are built, prep after (a host binding file beside them).
func openedWith(t *testing.T, o Options, domain string, edit, prep func(domains string)) (*Service, func() []whyRef) {
	t.Helper()
	var mu sync.Mutex
	var refs []whyRef
	o.OnReasoning = func(r Reasoning) {
		if r.Domain != domain {
			return
		}
		if ref, ok := refOf(r); ok {
			mu.Lock()
			refs = append(refs, ref)
			mu.Unlock()
		}
	}
	s, _ := openFixture(t, o, edit, prep)
	return s, func() []whyRef {
		mu.Lock()
		defer mu.Unlock()
		return append([]whyRef(nil), refs...)
	}
}

func widgetOn(t *testing.T, s *Service) {
	t.Helper()
	// done the first time, refused once it is on: either is a rule's row with a cone
	if o := switchOn(s, "", 10*time.Second); o.Status != "done" && o.Status != "refused" {
		t.Fatalf("the first widget on: %+v", o)
	}
}

// TestWhyChecksRunRowAndRule: a reply's ref names its run, row and rule; Why answers that one, and refuses another
// run, a row not kept and another rule with their reasons. Two services opened within one second have two runs.
func TestWhyChecksRunRowAndRule(t *testing.T) {
	s, refs := opened(t, Options{}, fixturePackage)
	defer beating(s)()
	widgetOn(t, s)
	rs := refs()
	if len(rs) == 0 {
		t.Fatal("no widget reasoning with a ref")
	}
	r := rs[len(rs)-1]
	if r.Run != s.WhyRun(fixturePackage) {
		t.Fatalf("ref run %q, the shell's %q", r.Run, s.WhyRun(fixturePackage))
	}
	c := s.Why(fixturePackage, r.Run, r.Seq, r.Event, WhyStopRule{})
	if c.Status != "ok" || len(c.Entries) == 0 || c.Entries[len(c.Entries)-1].Row != r.Seq {
		t.Fatalf("the cone of %+v: %+v", r, c)
	}
	for _, x := range []struct {
		run, rule string
		row       int
		want      string
	}{
		{"another-run", r.Event, r.Seq, "another run"},
		{r.Run, r.Event + "_not", r.Seq, "not that rule"},
		{r.Run, r.Event, r.Seq + 100000, "not kept"},
	} {
		if c := s.Why(fixturePackage, x.run, x.row, x.rule, WhyStopRule{}); c.Status != x.want || len(c.Entries) != 0 {
			t.Fatalf("%+v: %+v", x, c)
		}
	}
	s2, _ := opened(t, Options{}, fixturePackage)
	if s2.WhyRun(fixturePackage) == s.WhyRun(fixturePackage) || s2.WhyRun(fixturePackage) == "" {
		t.Fatalf("two runs share an id: %q", s.WhyRun(fixturePackage))
	}
	if c := s2.Why(fixturePackage, r.Run, r.Seq, r.Event, WhyStopRule{}); c.Status != "another run" {
		t.Fatalf("the other service answered: %+v", c)
	}
}

// TestAReloadedPackageRefusesTheOldReference: a reload makes a new shell, whose rows are numbered from 1 again.
func TestAReloadedPackageRefusesTheOldReference(t *testing.T) {
	s, refs := opened(t, Options{}, fixturePackage)
	stop := beating(s)
	widgetOn(t, s)
	stop()
	r := refs()[len(refs())-1]
	before := s.WhyRun(fixturePackage)
	s.Reload([]string{fixturePackage}, "test")
	if s.WhyRun(fixturePackage) == before {
		t.Fatalf("the reload kept the run %q", before)
	}
	if c := s.Why(fixturePackage, r.Run, r.Seq, r.Event, WhyStopRule{}); c.Status != "another run" {
		t.Fatalf("the old reference: %+v", c)
	}
}

// TestDirectorQuestionsLeaveOtherConesAlone: questions to the composition's director (Tick.Question), answered
// and put back between beats, change no cone of a widget's row before them.
func TestDirectorQuestionsLeaveOtherConesAlone(t *testing.T) {
	s, refs := opened(t, Options{Composed: true}, fixturePackage)
	stop := beating(s)
	widgetOn(t, s)
	stop()
	rs := refs()
	if len(rs) == 0 {
		t.Fatal("no widget reasoning")
	}
	r := rs[len(rs)-1]
	before := s.Why(fixturePackage, r.Run, r.Seq, r.Event, WhyStopRule{})
	if before.Status != "ok" {
		t.Fatalf("%+v", before)
	}
	owns, keep := func(string) bool { return true }, func(string) bool { return false }
	left, err := s.Question(owns, keep, "by(member)", "request(start,alpha)")
	if err != nil || !contains(left, "granted(start,alpha)") {
		t.Fatalf("a member asks to start alpha: %v, err %v (want granted(start,alpha))", left, err)
	}
	s.Beat()
	left2, err := s.Question(owns, keep, "by(stranger)", "request(stop,beta)")
	if err != nil || !contains(left2, "denied(stop,beta)") || contains(left2, "request(stop,beta)") {
		t.Fatalf("a stranger asks to stop beta: %v, err %v (want denied(stop,beta), and nothing unanswered)", left2, err)
	}
	s.Beat()
	after := s.Why(fixturePackage, r.Run, r.Seq, r.Event, WhyStopRule{})
	if !reflect.DeepEqual(after, before) {
		t.Fatalf("the questions changed the cone:\n before %+v\n after  %+v", before, after)
	}
	t.Logf("asked: %v, then %v; the cone of %s row %d is the same", left, left2, r.Event, r.Seq)
}

// TestWhyWhileItBeats: Why and beats at once (run with -race).
func TestWhyWhileItBeats(t *testing.T) {
	s, refs := opened(t, Options{}, fixturePackage)
	stop := beating(s)
	defer stop()
	widgetOn(t, s)
	r := refs()[len(refs())-1]
	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				if c := s.Why(fixturePackage, r.Run, r.Seq, r.Event, WhyStopRule{Kind: WhyRepeat}); c.Status != "ok" {
					t.Errorf("%+v", c)
					return
				}
			}
		}()
	}
	wg.Wait()
}

func contains(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// TestAPutBackQuestionIsNoMaker: a question whose beat routed is taken back whole, so it made nothing. In the
// director's OWN cones (a question changes no other shell), what it made is no later row's maker, and what it used up
// and got back has the makers it had. To make its beat route, with no rule changed, hint is said not to be the
// asker's (follow_on then makes an atom of the director's own). The control is the same run without that question.
func TestAPutBackQuestionIsNoMaker(t *testing.T) {
	cones := func(put bool) (out map[string][]string) {
		s, _ := opened(t, Options{Composed: true}, fixturePackage)
		name := s.tick.Dir.Name
		sh := dagent.ServedAgent(s.srv, name).Sh
		keep := func(x string) bool { return strings.HasPrefix(x, "running(") }
		all := func(string) bool { return true }
		ask := func(owns func(string) bool, want error, atoms ...string) {
			t.Helper()
			if _, err := s.Question(owns, keep, atoms...); !errors.Is(err, want) {
				t.Fatalf("%v: %v, want %v", atoms, err, want)
			}
		}
		ask(all, nil, "mark(began,alpha)")
		ask(all, nil, "mark(began,beta)")
		if put {
			n := len(sh.Rows)
			ask(func(x string) bool { return !strings.HasPrefix(x, "hint(") }, ErrDirectorBusy, "mark(began,alpha)", "mark(ended,beta)")
			if len(sh.Rows) < n+5 || sh.Counts.N["running(alpha)"] != 1 || sh.Counts.N["running(beta)"] != 1 {
				t.Fatalf("the question did not run and go back: %d rows, %v", len(sh.Rows)-n, sh.Counts.Map())
			}
		}
		out = map[string][]string{}
		for _, k := range []string{"alpha", "beta"} {
			n := len(sh.Rows)
			ask(all, nil, "mark(ended,"+k+")")
			for i := n; i < len(sh.Rows); i++ {
				ev := sh.Rows[i].Ev.Name
				if sh.Rows[i].Kind == "exo" || !strings.HasPrefix(ev, "see_end") {
					continue
				}
				c := s.Why(name, sh.Run, i+1, ev, WhyStopRule{})
				if c.Status != "ok" {
					t.Fatalf("%s: %+v", ev, c)
				}
				for _, e := range c.Entries {
					for _, g := range e.Gave {
						out[k] = append(out[k], fmt.Sprintf("%s gave %s, one of %v", e.Rule, g.Atom, g.OneOf))
					}
				}
				for _, x := range c.Stops {
					out[k] = append(out[k], fmt.Sprintf("%s %s for %s, one of %v", x.Kind, x.Rule, x.Atom, x.OneOf))
				}
				sort.Strings(out[k])
			}
		}
		return out
	}
	want, got := cones(false), cones(true)
	for _, k := range []string{"alpha", "beta"} {
		if len(want[k]) == 0 || !reflect.DeepEqual(got[k], want[k]) {
			t.Errorf("the end of %s:\n  with the question put back %q\n  without it                 %q", k, got[k], want[k])
		}
	}
	t.Logf("the cones: %q", want)
}

// What the director holds is read without changing it: the same list twice, and a question in between (answered and
// taken away again) leaves it the same. CONTROL: a service that is no composition has no director to read.
func TestDirectorHoldsIsARead(t *testing.T) {
	s, _ := opened(t, Options{Composed: true}, fixturePackage)
	before := s.DirectorHolds()
	if len(before) == 0 {
		t.Fatal("the director holds nothing")
	}
	all, none := func(string) bool { return true }, func(string) bool { return false }
	if _, err := s.Question(all, none, "by(member)", "request(start,alpha)"); err != nil {
		t.Fatal(err)
	}
	if after := s.DirectorHolds(); !reflect.DeepEqual(after, before) {
		t.Errorf("changed by reading or a question:\n before %v\n after  %v", before, after)
	}
	plain, _ := opened(t, Options{}, fixturePackage)
	if h := plain.DirectorHolds(); h != nil {
		t.Errorf("CONTROL: no composition, yet %v", h)
	}
}
