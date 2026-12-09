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
	Goal         Fact     `json:"goal,omitempty"`
	Want         string   `json:"want,omitempty"`      // the goal as a phrase instead ("noise fair here"): Vocabulary.Wants
	Situation    []Fact   `json:"situation,omitempty"` // what is so now, beside what the host knows
	Now          []string `json:"now,omitempty"`       // the same as phrases ("music going here", "food short")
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
	Say      map[string]string `yaml:"say"`      // kind -> the fact as a phrase, its slots in braces
	Defaults map[string]string `yaml:"defaults"` // a slot left out
}

// Vocabulary is what can be said: for each kind of fact, each slot's values (from the atoms that are a premise of
// some rule or that a plan rule leaves: what only falls out of a rule is not worth saying), and every deed that a
// plan may use.
type Vocabulary struct {
	Facts map[string]map[string][]string // kind -> slot -> values
	Goals []string
	Deeds []string // "deed class"
	Wants []string // every goal a plan rule can bring about, as a phrase (the declaration's say)
	Says  []string // one phrase of each kind, as an example of how a fact is said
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
	// the goals: what a plan rule leaves, of a kind a goal may be, said as a phrase
	made := map[string]bool{}
	for i := range pl.p.Wire.Events {
		if pl.planEv[i] {
			for _, c := range pl.p.Wire.Events[i].Produce {
				made[c.Atom] = true
			}
		}
	}
	kinds := make([]string, 0, len(w.Facts))
	for k := range w.Facts {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	for _, kind := range kinds {
		say, re := w.Say[kind], pat(w.Facts[kind])
		if say == "" {
			continue
		}
		var all []string
		for a := range pl.said {
			if b := match(re, a); b != nil {
				ph := phrase(say, b)
				all = append(all, ph)
				if made[a] && in(w.Goals, kind) {
					v.Wants = append(v.Wants, ph)
				}
			}
		}
		sort.Strings(all)
		if len(all) > 0 {
			v.Says = append(v.Says, all[0])
		}
	}
	sort.Strings(v.Wants)
	return v
}

func phrase(say string, b map[string]string) string {
	return hole.ReplaceAllStringFunc(say, func(m string) string { return words(b[m[1:len(m)-1]]) })
}

// read finds the fact a phrase says: the kind whose own words (the say's, beside its slots) are all in the phrase
// and whose every slot has one of its values there (a slot with a default may be left out). The kind with the most
// own words wins, so "cooking done" is not read as a cooking going on. Nothing found: the ways a fact is said.
func (pl *Planner) read(ph string, goal bool) (Fact, error) {
	w := pl.words()
	if w == nil || len(w.Say) == 0 {
		return nil, fmt.Errorf("this sandbox declares no phrases (plan.yaml: say)")
	}
	text := " " + strings.Join(strings.FieldsFunc(strings.ToLower(ph), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}), " ") + " "
	voc := pl.Vocabulary()
	var best Fact
	bestOwn := -1
	for kind, say := range w.Say {
		if goal && !in(w.Goals, kind) {
			continue
		}
		own, ok := 0, true
		for _, t := range strings.Fields(hole.ReplaceAllString(say, " ")) {
			own++
			ok = ok && strings.Contains(text, " "+t+" ")
		}
		f := Fact{"kind": kind}
		for _, h := range hole.FindAllString(say, -1) {
			s := h[1 : len(h)-1]
			for _, x := range voc.Facts[kind][s] {
				if strings.Contains(text, " "+words(x)+" ") && len(x) > len(f[s]) {
					f[s] = x
				}
			}
			ok = ok && (f[s] != "" || w.Defaults[s] != "")
		}
		if ok && own > bestOwn {
			best, bestOwn = f, own
		}
	}
	if best == nil {
		ways := voc.Says
		if goal {
			ways = voc.Wants
		}
		return nil, fmt.Errorf("%q is not said in the rules' words. Say it like one of: %s", ph, strings.Join(ways, "; "))
	}
	return best, nil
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
	var err error
	if q.Want != "" {
		if q.Goal, err = pl.read(q.Want, true); err != nil {
			return Result{}, fmt.Errorf("the goal: %w", err)
		}
	}
	for _, ph := range q.Now {
		f, err := pl.read(ph, false)
		if err != nil {
			return Result{}, fmt.Errorf("the situation: %w", err)
		}
		q.Situation = append(q.Situation, f)
	}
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
