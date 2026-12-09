package plan

import (
	"fmt"
	"sort"
	"strings"
)

// The translation level: a question in a few plain fields (what a person or a model can fill in) to the sandbox's
// atoms and back. Which kinds of fact there are and how each is written as an atom is the declaration's (plan.yaml
// `facts`): no name of the ontology is here. A fact the sandbox has no word for is refused with the words it has,
// so whoever asks can say it again in its terms, or learn that it cannot be said.

// Fact is one thing that is so, or wanted: its kind (a key of the declaration's facts) and that kind's slots.
type Fact map[string]string

// Question is a request in plain fields.
type Question struct {
	Goal         Fact     `json:"goal"`
	Situation    []Fact   `json:"situation,omitempty"` // what is so now, beside what the host knows
	With         []string `json:"with,omitempty"`      // deeds to plan with only, each "deed class"
	Without      []string `json:"without,omitempty"`   // deeds not to use
	As           string   `json:"as,omitempty"`        // whose plan: a role
	Within       int      `json:"within,omitempty"`
	Alternatives int      `json:"alternatives,omitempty"`
}

// Words is the declaration's part for the translation.
type Words struct {
	Facts    map[string]string `yaml:"facts"`    // kind -> the atom, its slots in braces
	Goals    []string          `yaml:"goals"`    // the kinds a goal may be
	Defaults map[string]string `yaml:"defaults"` // a slot left out
}

// Vocabulary is what can be said: for each kind of fact, each slot's values (from the atoms that are a premise of
// some rule or that a plan rule leaves: what only falls out of a rule is not worth saying), and every deed that a
// plan may use.
type Vocabulary struct {
	Facts map[string]map[string][]string // kind -> slot -> values
	Goals []string
	Deeds []string // "deed class"
}

// Vocabulary reads the sandbox's words.
func (pl *Planner) Vocabulary() Vocabulary {
	v := Vocabulary{Facts: map[string]map[string][]string{}}
	w := pl.words()
	if w == nil {
		return v
	}
	v.Goals = append(v.Goals, w.Goals...)
	for kind, p := range w.Facts {
		re, slots := pat(p), map[string]map[string]bool{}
		for a := range pl.said {
			for s, x := range match(re, a) {
				if slots[s] == nil {
					slots[s] = map[string]bool{}
				}
				slots[s][x] = true
			}
		}
		v.Facts[kind] = map[string][]string{}
		for s, xs := range slots {
			for x := range xs {
				v.Facts[kind][s] = append(v.Facts[kind][s], x)
			}
			sort.Strings(v.Facts[kind][s])
		}
	}
	for _, o := range pl.Universe() {
		v.Deeds = append(v.Deeds, o.Deed+" "+o.Class)
	}
	sort.Strings(v.Deeds)
	return v
}

func (pl *Planner) words() *Words {
	if pl.decl == nil || len(pl.decl.Words.Facts) == 0 {
		return nil
	}
	return &pl.decl.Words
}

// atom writes one fact as the sandbox's atom, or says why it cannot be said.
func (pl *Planner) atom(f Fact, goal bool) (string, error) {
	w := pl.words()
	if w == nil {
		return "", fmt.Errorf("this sandbox declares no facts (plan.yaml: facts)")
	}
	kind := f["kind"]
	p, ok := w.Facts[kind]
	if !ok || goal && !in(w.Goals, kind) {
		kinds := w.Goals
		if !goal {
			kinds = nil
			for k := range w.Facts {
				kinds = append(kinds, k)
			}
			sort.Strings(kinds)
		}
		// said with each kind's fields and their words, so it can be asked again rightly at once
		voc := pl.Vocabulary().Facts
		var forms []string
		for _, k := range kinds {
			var slots []string
			for _, h := range hole.FindAllString(w.Facts[k], -1) {
				s := h[1 : len(h)-1]
				xs := voc[k][s]
				if len(xs) > 12 {
					xs = append(append([]string{}, xs[:12]...), "…")
				}
				slots = append(slots, fmt.Sprintf("%q: one of %s", s, strings.Join(xs, "|")))
			}
			forms = append(forms, fmt.Sprintf("{\"kind\": %q, %s}", k, strings.Join(slots, ", ")))
		}
		return "", fmt.Errorf("it needs a \"kind\" and that kind's fields, nothing else; got kind %q. The forms: %s", kind, strings.Join(forms, "; "))
	}
	b := map[string]string{}
	for _, h := range hole.FindAllString(p, -1) {
		s := h[1 : len(h)-1]
		x := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(f[s])), " ", "_")
		if x == "" {
			x = w.Defaults[s]
		}
		if x == "" {
			return "", fmt.Errorf("a %s needs its %s", kind, s)
		}
		b[s] = x
	}
	a := fill(p, b)
	if pl.known[a] {
		return a, nil
	}
	// which slot is not a word of the sandbox's, with the words it has
	voc := pl.Vocabulary().Facts[kind]
	for s, x := range b {
		if !in(voc[s], x) {
			return "", fmt.Errorf("%q is no %s the rules know: it is one of %s", x, s, strings.Join(voc[s], ", "))
		}
	}
	return "", fmt.Errorf("nothing in the rules is about %s (%s): it cannot be said in their terms", words(a), kind)
}

// Ask answers a question in plain fields: the world the host holds (atoms), the situation added, the goal planned.
// A fact that cannot be said is an error for whoever asked, in words.
func (pl *Planner) Ask(world []string, q Question) (Result, error) {
	goal, err := pl.atom(q.Goal, true)
	if err != nil {
		return Result{}, fmt.Errorf("the goal: %w", err)
	}
	r := Request{Goal: goal, As: q.As, Within: q.Within, Alternatives: q.Alternatives}
	seen := map[string]bool{}
	for _, a := range world {
		if pl.known[a] && !seen[a] {
			seen[a] = true
			r.World = append(r.World, a)
		}
	}
	for _, f := range q.Situation {
		a, err := pl.atom(f, false)
		if err != nil {
			return Result{}, fmt.Errorf("the situation: %w", err)
		}
		if !seen[a] {
			seen[a] = true
			r.World = append(r.World, a)
		}
	}
	deeds := map[string]Option{}
	for _, o := range pl.Universe() {
		deeds[o.Deed+" "+o.Class] = o
	}
	read := func(xs []string) ([]Option, error) {
		var out []Option
		for _, x := range xs {
			k := strings.Join(strings.Fields(strings.ToLower(x)), " ")
			d, c, _ := strings.Cut(k, " ")
			o, ok := deeds[d+" "+strings.ReplaceAll(c, " ", "_")]
			if !ok {
				return nil, fmt.Errorf("%q is no deed the rules can plan with: it is one of %s", x, strings.Join(pl.Vocabulary().Deeds, ", "))
			}
			out = append(out, o)
		}
		return out, nil
	}
	if r.With, err = read(q.With); err != nil {
		return Result{}, err
	}
	if r.Without, err = read(q.Without); err != nil {
		return Result{}, err
	}
	res, err := pl.Plan(r)
	res.World = r.World
	return res, err
}
