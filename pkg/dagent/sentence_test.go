package dagent

import "testing"

// A rule's sentence is found by the rule's name, by a ground name of it, and by a numbered copy's ground name (a
// rule repeated in a stage, name-2), unbound; a rule with none, and no agent, give "". CONTROL: a ground name
// does not give another rule's sentence.
func TestARulesSentenceIsFoundByItsGroundName(t *testing.T) {
	a := &Agent{Replier: &Replier{Docs: map[string]string{
		"local": "{Q} is {L} here: a {C} is going on here.",
		"own":   "I {D} the {K}.",
	}}}
	for name, want := range map[string]string{
		"local":                                 "{Q} is {L} here: a {C} is going on here.",
		"local[Q=freshness,L=low,C=cooking]":    "{Q} is {L} here: a {C} is going on here.",
		"own-2[D=begin,K=airing]":               "I {D} the {K}.",
		"route[K=lights]":                       "",
		"localish[Q=freshness,L=low,C=cooking]": "",
	} {
		if got := a.Sentence(name); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
	if got := BindLine(a.Sentence("own[D=begin,K=water_heater]"), "own[D=begin,K=water_heater]", nil); got != "I begin the water heater." {
		t.Errorf("bound when said: %q", got)
	}
	var none *Agent
	if none.Sentence("own") != "" {
		t.Error("no agent: a sentence")
	}
}
