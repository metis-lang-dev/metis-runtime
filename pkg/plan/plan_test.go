package plan

import (
	"strings"
	"testing"
)

func open(t *testing.T) *Planner {
	t.Helper()
	pl, err := OpenImage("testdata/mini/image", "mini", "testdata/mini/plan.yaml")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pl.Close)
	return pl
}

func deeds(f Found) string {
	var out []string
	for _, s := range f.Steps {
		out = append(out, s.Option.String())
	}
	return strings.Join(out, ", ")
}

// One cause, one step, and the gate's answer for the role that asks. CONTROLS: the goal already so needs no
// step; a guest's same step is turned away; the world given is not changed by a plan (asked twice, the same).
func TestOneStepWithTheGatesAnswer(t *testing.T) {
	pl := open(t)
	world := []string{"on(music)", "level(noise,high)"}
	for i := 0; i < 2; i++ {
		r, err := pl.Plan(Request{World: world, Goal: "level(noise,fair)", As: "owner"})
		if err != nil {
			t.Fatal(err)
		}
		if len(r.Plans) != 1 || deeds(r.Plans[0]) != "end music" || r.Plans[0].Steps[0].Gate != "go" || !r.Exhausted {
			t.Fatalf("asked %d: %+v", i+1, r)
		}
		if a := r.Plans[0].Assumes; len(a) != 1 || a[0] != "End the music: the noise it makes goes with it." {
			t.Errorf("assumes: %q", a)
		}
	}
	r, _ := pl.Plan(Request{World: []string{"level(noise,fair)"}, Goal: "level(noise,fair)"})
	if !r.Already || !strings.Contains(r.Text(), "already so") {
		t.Errorf("CONTROL: already so: %+v", r)
	}
	r, _ = pl.Plan(Request{World: world, Goal: "level(noise,fair)", As: "guest", With: []Option{{"end", "music"}}})
	if len(r.Plans) != 1 || r.Plans[0].Steps[0].Gate != "turned away" {
		t.Errorf("CONTROL: a guest: %+v", r)
	}
}

// Two causes: ending one leaves the quality as it is, so no single step is a plan, and the other cause is named.
func TestAnotherCauseRejectsAStep(t *testing.T) {
	pl := open(t)
	r, err := pl.Plan(Request{World: []string{"on(music)", "on(washing)", "level(noise,high)"}, Goal: "level(noise,fair)", As: "owner"})
	if err != nil {
		t.Fatal(err)
	}
	text := r.Text()
	if r.Reachable() || len(r.Rejected) != 2 || !strings.Contains(text, "'end music' leaves noise high: a washing  still pushes it") ||
		!strings.Contains(text, "NOT REACHABLE: every way ends one cause") {
		t.Fatalf("%s\n%+v", text, r.Rejected)
	}
}

// Two steps in their order; her own steps are her ideas (suggest), and what is not hers is said to be lacking.
func TestStepsInOrderAndWhatIsNotHers(t *testing.T) {
	pl := open(t)
	world := []string{"short(food)"}
	r, err := pl.Plan(Request{World: world, Goal: "made(cooking)", As: "owner"})
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Plans) != 1 || deeds(r.Plans[0]) != "add entry, begin cooking" {
		t.Fatalf("the owner's: %s", r.Text())
	}
	r, _ = pl.Plan(Request{World: world, Goal: "made(cooking)"})
	if r.Reachable() || r.Role != "nina" || !strings.Contains(strings.Join(r.Lacking, "\n"), "'begin cooking' is not nina's to do") {
		t.Fatalf("hers: %s", r.Text())
	}
	r, _ = pl.Plan(Request{World: world, Goal: "have(food)"})
	if len(r.Plans) != 1 || r.Plans[0].Steps[0].Gate != "suggest: a person decides" {
		t.Errorf("her own step: %s", r.Text())
	}
	r, _ = pl.Plan(Request{World: world, Goal: "made(cooking)", As: "owner", Without: []Option{{"add", "entry"}}})
	if r.Reachable() || !strings.Contains(strings.Join(r.Lacking, "\n"), "'add entry' is left out (without)") {
		t.Errorf("CONTROL: without: %s", r.Text())
	}
}

// The translation level: plain fields to atoms, the host's world beside the situation said, and a refusal in words
// for what the rules have no word for. CONTROL: an unknown atom of the host's world is left out, not an error.
func TestAskInPlainFields(t *testing.T) {
	pl := open(t)
	r, err := pl.Ask([]string{"on(music)", "weather(rain)"}, Question{
		Goal: Fact{"kind": "level", "level": "fair"}, Situation: []Fact{{"kind": "level", "level": "High"}}, As: "owner"})
	if err != nil || len(r.Plans) != 1 || deeds(r.Plans[0]) != "end music" || len(r.World) != 2 {
		t.Fatalf("%v %+v", err, r)
	}
	for q, want := range map[*Question]string{
		{Goal: Fact{"kind": "done", "thing": "dinner"}}:                         `"dinner" is no thing the rules know: it is one of cooking`,
		{Goal: Fact{"dinner": "tonight"}}:                                       `it needs a "kind" and that kind's fields`,
		{Goal: Fact{"kind": "on", "thing": "music"}}:                            `{"kind": "done", "thing": one of cooking}`,
		{Goal: Fact{"kind": "done", "thing": "cooking"}, With: []string{"fly"}}: `"fly" is no deed the rules can plan with: it is one of add entry, begin cooking, end cooking, end entry, end food, end music, end washing`,
	} {
		if _, err := pl.Ask(nil, *q); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%v: %v (want %q)", q.Goal, err, want)
		}
	}
	// the same in phrases: a goal and a situation as they are said, read by the rules' own words
	r, err = pl.Ask(nil, Question{Want: "the noise fair, please", Now: []string{"Music ON", "noise high"}, As: "owner"})
	if err != nil || len(r.Plans) != 1 || deeds(r.Plans[0]) != "end music" {
		t.Errorf("phrases: %v %+v", err, r)
	}
	r, err = pl.Ask(nil, Question{Want: "cooking done", Now: []string{"food short"}, As: "owner"})
	if err != nil || len(r.Plans) != 1 || deeds(r.Plans[0]) != "add entry, begin cooking" {
		t.Errorf("phrases, two steps: %v %+v", err, r)
	}
	if _, err := pl.Ask(nil, Question{Want: "a quiet evening"}); err == nil || !strings.Contains(err.Error(), "Say it like one of: cooking done; food there; noise fair") {
		t.Errorf("CONTROL: a goal not in the rules' words: %v", err)
	}
	v := pl.Vocabulary()
	if strings.Join(v.Deeds, ",") != "add entry,begin cooking,end cooking,end entry,end food,end music,end washing" || strings.Join(v.Facts["short"]["thing"], ",") != "food" {
		t.Errorf("vocabulary: %+v", v)
	}
}
