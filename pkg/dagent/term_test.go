package dagent

import (
	"encoding/json"
	"reflect"
	"testing"
)

func TestParseTermRoundTrips(t *testing.T) {
	for _, s := range []string{"looked", "pursuing(wish,temperature,fair)", "p(a)"} {
		x, ok := ParseTerm(s)
		if !ok || x.String() != s {
			t.Fatalf("%q: %+v %v", s, x, ok)
		}
	}
	x, _ := ParseTerm(" pursuing( wish , temperature,fair ) ")
	if !reflect.DeepEqual(x, Term{"pursuing", []string{"wish", "temperature", "fair"}}) {
		t.Fatalf("spaces: %+v", x)
	}
	for _, bad := range []string{"", "(a)", "p(a", "p(a,)", "p(q(a))", "p)", "p()", "a b(c)", "a b"} {
		if _, ok := ParseTerm(bad); ok {
			t.Fatalf("%q read as a term", bad)
		}
	}
}

// the sidecar's entries as metisc writes them (spec 21 §6): args always, marks only when there are any
const script = `[{"name":"d","relation":"served","text":null,"clauses":[],"atoms":[
 {"name":"pursuing","doc":"it is open","args":["aim","quality","level"],"marks":[{"name":"kept","args":[]},{"name":"held","args":[]}]},
 {"name":"satisfied","doc":"","args":["aim","quality","level"],"marks":[{"name":"ends","args":["pursuing"]}]},
 {"name":"raise","doc":"","args":["quality","level","quality","level"]},
 {"name":"looked","doc":"","args":[]}]},
 {"name":"sib","relation":"sibling","text":"","clauses":[],"atoms":[{"name":"looked","doc":"the sibling's","args":[]}]}]`

func TestPredsByDeclaredType(t *testing.T) {
	ps, err := Preds(json.RawMessage(script))
	if err != nil {
		t.Fatal(err)
	}
	if ps["looked"].Doc != "" {
		t.Fatalf("the served card's entry wins: %+v", ps["looked"])
	}
	x, _ := ParseTerm("pursuing(wish,temperature,fair)")
	if q, ok := x.By(ps["pursuing"], "quality"); !ok || q != "temperature" {
		t.Fatalf("quality %q %v", q, ok)
	}
	r, _ := ParseTerm("raise(humidity,high,temperature,fair)")
	if q, _ := r.ByN(ps["raise"], "quality", 1); q != "temperature" {
		t.Fatalf("the second quality %q", q)
	}
	if _, ok := x.By(ps["raise"], "quality"); ok {
		t.Fatal("By with another pred's declaration")
	}
	if args, ok := ps["satisfied"].Mark("ends"); !ok || !reflect.DeepEqual(args, []string{"pursuing"}) {
		t.Fatalf("ends %v %v", args, ok)
	}
	if _, ok := ps["raise"].Mark("kept"); ok {
		t.Fatal("raise has no marks")
	}
	var names []string
	for _, p := range Marked(ps, "kept") {
		names = append(names, p.Name)
	}
	if !reflect.DeepEqual(names, []string{"pursuing"}) {
		t.Fatalf("kept %v", names)
	}
}

// an old sidecar (no args, no marks) reads as before: names and docs
func TestPredsOfAnOldSidecar(t *testing.T) {
	ps, err := Preds(json.RawMessage(`[{"name":"d","relation":"served","atoms":[{"name":"looked","doc":"seen"}]}]`))
	if err != nil || ps["looked"].Doc != "seen" || ps["looked"].Args != nil || len(Marked(ps, "kept")) != 0 {
		t.Fatalf("%+v %v", ps, err)
	}
}

func TestParseFiredReadsARuleAndItsBindings(t *testing.T) {
	rule, b, ok := ParseFired("take[R=kitchen,Q=temperature]")
	if !ok || rule != "take" || len(b) != 2 || b["R"] != "kitchen" || b["Q"] != "temperature" {
		t.Fatalf("%q %v %v", rule, b, ok)
	}
	if rule, b, ok := ParseFired("settle"); !ok || rule != "settle" || b != nil {
		t.Fatalf("a rule with no variables: %q %v %v", rule, b, ok)
	}
	for _, bad := range []string{"", "[R=a]", "take[]", "take[R=a", "take[R]", "take[R=a,R=b]", "take[=a]", "take[R=]", "ta ke[R=a]", "take[R=a]]"} {
		if _, _, ok := ParseFired(bad); ok {
			t.Errorf("%q read as a fired rule", bad)
		}
	}
	// CONTROL: a value is read by its variable, not its place: R is kitchen however the name orders them
	if _, b, _ := ParseFired("take[Q=temperature,R=kitchen]"); b["R"] != "kitchen" {
		t.Errorf("by place: %v", b)
	}
}
