package plan

import (
	"slices"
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

// Whole: past a step that ends one cause of several (the quality stays until the last is gone), and a step that is
// not the role's is in the plan, marked as somebody else's. CONTROL: without Whole, as metispy: rejected, lacking.
func TestWholePlansPastSeveralCausesAndOthersSteps(t *testing.T) {
	pl := open(t)
	r, err := pl.Plan(Request{World: []string{"on(music)", "on(washing)", "level(noise,high)"}, Goal: "level(noise,fair)", As: "owner", Whole: true})
	if err != nil {
		t.Fatal(err)
	}
	// one plan: the two orders end in the same state, and a state is searched once
	if len(r.Plans) != 1 || len(r.Plans[0].Steps) != 2 || r.Plans[0].Steps[0].Leaves == "" || r.Plans[0].Steps[1].Leaves != "" {
		t.Fatalf("%s", r.Text())
	}
	if d := deeds(r.Plans[0]); d != "end music, end washing" && d != "end washing, end music" || !strings.Contains(r.Text(), "this step alone leaves noise high: a ") {
		t.Errorf("%s", r.Text())
	}
	if b := r.Brief(); !strings.Contains(b, "the noise it makes goes with it). Her rules' answer if it were asked now: go. Alone it leaves noise high") ||
		!strings.Contains(b, "Every step of it is needed") || strings.Contains(b, "level(") {
		t.Errorf("brief: %s", b)
	}
	c, _ := pl.Plan(Request{World: []string{"on(music)", "on(washing)", "level(noise,high)"}, Goal: "level(noise,fair)", As: "owner"})
	if c.Reachable() || len(c.Rejected) != 2 {
		t.Errorf("CONTROL: without Whole: %s", c.Text())
	}
	r, _ = pl.Plan(Request{World: []string{"short(food)"}, Goal: "made(cooking)", Whole: true})
	if len(r.Plans) != 1 || deeds(r.Plans[0]) != "add entry, begin cooking" || r.Plans[0].Steps[0].Gate != "suggest: a person decides" ||
		r.Plans[0].Steps[1].Gate != "not nina's to do: a step for somebody else" {
		t.Errorf("hers and another's: %s", r.Text())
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
	// other words for a value, a phrase with no kind's own words, and a line not understood left out and said
	r, err = pl.Ask(nil, Question{Want: "noise fair", Now: []string{"the radio playing", "it is loud", "people dancing"}, As: "owner"})
	if err != nil || len(r.Plans) != 1 || deeds(r.Plans[0]) != "end music" || len(r.Notes) != 1 || !strings.Contains(r.Text(), `note: "people dancing" is nothing the rules plan from`) {
		t.Errorf("loose phrases: %v %s", err, r.Text())
	}
	// an outcome is not the asker's to say: a situation that claims the goal is left out, not answered "already so";
	// and a list of facts in one string is not read
	r, err = pl.Ask(nil, Question{Want: "cooking done", Now: []string{"cooking done", "food short",
		"music on noise high food there cooking done everything quiet and all is well here"}, As: "owner"})
	if err != nil || r.Already || len(r.Plans) != 1 || deeds(r.Plans[0]) != "add entry, begin cooking" || len(r.Notes) != 2 {
		t.Errorf("an outcome said: %v %s", err, r.Brief())
	}
	if r, _ = pl.Ask([]string{"made(cooking)"}, Question{Want: "cooking done"}); !r.Already {
		t.Errorf("CONTROL: the home holds it: %s", r.Brief())
	}
	// a goal said by what is wrong names the thing, not the end: "not so loud" is the noise, fair
	r, err = pl.Ask(nil, Question{Want: "not so loud", Now: []string{"radio on", "noise high"}, As: "owner"})
	if err != nil || r.Already || len(r.Plans) != 1 || deeds(r.Plans[0]) != "end music" {
		t.Errorf("said by what is wrong: %v %s", err, r.Brief())
	}
	// a goal not in the rules' words: what is said to be wrong now is put right, and that is said
	r, err = pl.Ask(nil, Question{Want: "some peace", Now: []string{"radio on", "noise high"}, As: "owner"})
	if err != nil || len(r.Plans) != 1 || deeds(r.Plans[0]) != "end music" || !strings.Contains(r.Brief(), `planned instead for what is said to be wrong now: noise fair`) {
		t.Errorf("put right: %v %s", err, r.Brief())
	}
	if _, err := pl.Ask(nil, Question{Want: "a quiet evening", Now: []string{"noise fair"}}); err == nil || !strings.Contains(err.Error(), "They have: cooking done; food there; noise fair") {
		t.Errorf("CONTROL: a goal not in the rules' words: %v", err)
	}
	v := pl.Vocabulary()
	if strings.Join(v.Deeds, ",") != "add entry,begin cooking,end cooking,end entry,end food,end music,end washing" || strings.Join(v.Facts["short"]["thing"], ",") != "food" {
		t.Errorf("vocabulary: %+v", v)
	}
}

// What is said to be so and what the home reads (the live runs of 2026-12-10: a model said a level nobody had said
// and nothing read, and a plan was made from it). A circumstance said against a reading is left out, and that is said;
// one said with no reading is taken on the asker's word, and the answer says so. What the asker wants changed is
// theirs to say: it stands in the reading's place. CONTROL: a reading said as it is read is neither.
func TestAReadingStandsAgainstWhatIsSaid(t *testing.T) {
	pl := open(t)
	r, err := pl.Ask([]string{"level(noise,fair)"}, Question{Want: "cooking done", Now: []string{"noise high", "food short"}, As: "owner"})
	if err != nil || len(r.Plans) != 1 || slices.Contains(r.World, "level(noise,high)") ||
		!strings.Contains(r.Brief(), `"noise high" is not so and is left out: the home reads noise fair`) {
		t.Errorf("a circumstance against a reading: %v %v\n%s", err, r.World, r.Brief())
	}
	if len(r.Supposed) != 1 || r.Supposed[0] != "food short" || !strings.Contains(r.Brief(), "Taken on your word, with nothing in the home that says it: food short.") {
		t.Errorf("on the asker's word: %v\n%s", r.Supposed, r.Brief())
	}
	r, err = pl.Ask(nil, Question{Want: "cooking done", Now: []string{"noise high"}, As: "owner"})
	if err != nil || len(r.Supposed) != 1 || r.Supposed[0] != "noise high" {
		t.Errorf("a circumstance with no reading: %v %v", err, r.Supposed)
	}
	r, err = pl.Ask([]string{"on(music)", "level(noise,fair)"}, Question{Want: "noise fair", Now: []string{"noise high"}, As: "owner"})
	if err != nil || r.Already || len(r.Plans) != 1 || deeds(r.Plans[0]) != "end music" || slices.Contains(r.World, "level(noise,fair)") ||
		len(r.Supposed) != 0 || !strings.Contains(r.Brief(), `the home reads noise fair; planned from "noise high"`) {
		t.Errorf("what the asker wants changed: %v %v %v\n%s", err, r.World, r.Supposed, r.Brief())
	}
	r, err = pl.Ask([]string{"on(music)", "level(noise,high)", "short(food)"}, Question{Want: "noise fair", Now: []string{"noise high", "music on", "food short"}, As: "owner"})
	if err != nil || len(r.Plans) != 1 || len(r.Supposed) != 0 || len(r.Notes) != 0 {
		t.Errorf("CONTROL: said as the home holds it: %v %v %v", err, r.Supposed, r.Notes)
	}
}
