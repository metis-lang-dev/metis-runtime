package plan

import (
	"fmt"
	"maps"
	"slices"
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
	Facts map[string]string `yaml:"facts"` // kind -> the atom, its slots in braces
	Goals []string          `yaml:"goals"` // the kinds a goal may be
	Say   map[string]string `yaml:"say"`   // kind -> the fact as a phrase, its slots in braces
	// Right: a goal not said in the rules' words is taken as putting right what is said to be wrong now: in this
	// order, a fact of kind From in the situation gives the goal of kind To with the same slots, but for Set.
	Right []struct {
		From string            `yaml:"from"`
		To   string            `yaml:"to"`
		Set  map[string]string `yaml:"set"`
	} `yaml:"right"`
	// Stated: the kinds an asker may say are so now (Question.Now, Situation). Others are outcomes (a thing done, a
	// supply there): only the host's world holds them, or a plan could be answered "already so" by what was merely
	// said (the live gate of 2026-12-09: a model's invented situation held the goal). Empty: every kind.
	Stated []string `yaml:"stated"`
	// Read: the kinds the host reads where it can, each with the slot that is the reading's value (quality: level).
	// Where the host's world holds a reading, it stands and a different one said is left out; where it holds none,
	// what is said is taken on the asker's word, and the answer says so (the live runs of 2026-12-10: a model said
	// "humidity high outside" with no reading and nobody having said it, and the plan was made from it).
	Read     map[string]string   `yaml:"read"`
	Prefer   []string            `yaml:"prefer"`   // a phrase without a kind's own words: the first kind here it fits
	Other    map[string][]string `yaml:"words"`    // a slot's value -> other words for it ("washing": laundry)
	Defaults map[string]string   `yaml:"defaults"` // a slot left out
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

// MaxPhrase: the most words a phrase of the situation may have.
const MaxPhrase = 8

// read finds the fact a phrase says. A slot's value is there by its own word or one of its other words (the
// declaration's words). The kind whose own words (the say's, beside its slots) are all there and whose every slot
// has a value wins, the one with most own words first ("cooking done" is not a cooking going on); with no kind's own
// words, the first kind of the declaration's prefer whose slots are all there ("music playing" is a music going on).
// A slot with a default may be left out. Nothing found: the ways a fact is said.
func (pl *Planner) read(ph string, goal bool) (Fact, error) {
	w := pl.words()
	if w == nil || len(w.Say) == 0 {
		return nil, fmt.Errorf("this sandbox declares no phrases (plan.yaml: say)")
	}
	text := " " + strings.Join(strings.FieldsFunc(strings.ToLower(ph), func(r rune) bool {
		return !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9')
	}), " ") + " "
	voc := pl.Vocabulary()
	fits := func(kind string) (Fact, int, bool) {
		say := w.Say[kind]
		own, all := 0, true
		for _, t := range strings.Fields(hole.ReplaceAllString(say, " ")) {
			own++
			there := strings.Contains(text, " "+t+" ")
			for _, o := range w.Other[t] { // the kind's own word, or another word for it ("coming": planned)
				there = there || strings.Contains(text, " "+o+" ")
			}
			all = all && there
		}
		f, n := Fact{"kind": kind}, 0
		for _, h := range hole.FindAllString(say, -1) {
			s := h[1 : len(h)-1]
			for _, x := range voc.Facts[kind][s] {
				for _, word := range append([]string{words(x)}, w.Other[x]...) {
					if strings.Contains(text, " "+word+" ") && len(word) > n {
						f[s], n = x, len(word)
					}
				}
			}
			n = 0
			if f[s] == "" && w.Defaults[s] == "" {
				return nil, 0, false
			}
		}
		if !all {
			own = -1
		}
		return f, own, len(f) > 1 // a kind none of whose slots is said is not meant
	}
	var best Fact
	bestOwn := -1
	for kind := range w.Say {
		if goal && !in(w.Goals, kind) {
			continue
		}
		if f, own, ok := fits(kind); ok && own > bestOwn {
			best, bestOwn = f, own
		}
	}
	if best == nil {
		for _, kind := range w.Prefer {
			if goal && !in(w.Goals, kind) {
				continue
			}
			if f, _, ok := fits(kind); ok {
				best = f
				break
			}
		}
	}
	if best == nil {
		ways := voc.Says
		if goal {
			ways = voc.Wants
		}
		return nil, fmt.Errorf("%q is not said in the rules' words. They have: %s", ph, strings.Join(ways, "; "))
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
	var err, unread error
	if q.Want != "" {
		if q.Goal, unread = pl.read(q.Want, true); unread != nil {
			q.Goal = nil
		} else if w := pl.words(); w != nil {
			// a goal said by what is wrong ("less damp", "not so loud") names the thing, not the end: a kind that
			// is put right into itself takes the end's values (the quality, fair)
			for _, r := range w.Right {
				if r.From == q.Goal["kind"] && r.To == r.From {
					for k, v := range r.Set {
						q.Goal[k] = v
					}
				}
			}
		}
	}
	var notes []string
	stated := func(kind string) bool {
		w := pl.words()
		return w == nil || len(w.Stated) == 0 || in(w.Stated, kind)
	}
	given := q.Situation
	q.Situation = nil
	for _, f := range given { // fields: an outcome said is not taken, and that is said
		if !stated(f["kind"]) {
			notes = append(notes, fmt.Sprintf("a %q is not for the asker to say is so: left out (the home knows it or it is not known)", f["kind"]))
			continue
		}
		q.Situation = append(q.Situation, f)
	}
	for _, ph := range q.Now {
		if n := len(strings.Fields(ph)); n > MaxPhrase { // one fact a phrase: a list in one string is not read
			notes = append(notes, fmt.Sprintf("a phrase of %d words is left out: one short fact each (at most %d words)", n, MaxPhrase))
			continue
		} // what is said of now and not understood is left out and said so: the goal still stands
		f, err := pl.read(ph, false)
		if err == nil {
			_, err = pl.atom(f, false)
		}
		if err == nil && !stated(f["kind"]) {
			notes = append(notes, fmt.Sprintf("%q says an outcome, which is not for the asker to say is so: left out", ph))
			continue
		}
		if err != nil { // not in the rules' words, or a fact no rule is about (the outside being fine)
			notes = append(notes, fmt.Sprintf("%q is nothing the rules plan from and is left out of the situation", ph))
			continue
		}
		q.Situation = append(q.Situation, f)
	}
	if unread != nil { // the goal is not in the rules' words: what is said to be wrong now, put right
		if w := pl.words(); w != nil {
		right:
			for _, r := range w.Right {
				for _, f := range q.Situation {
					if f["kind"] != r.From {
						continue
					}
					g := Fact{"kind": r.To}
					for _, h := range hole.FindAllString(w.Facts[r.To], -1) {
						g[h[1:len(h)-1]] = f[h[1:len(h)-1]]
					}
					for k, v := range r.Set {
						if k == "level" && f[k] == v { // already as it should be: nothing to put right
							g = nil
							break
						}
						g[k] = v
					}
					if g == nil {
						continue
					}
					if _, err := pl.atom(g, true); err == nil {
						q.Goal = g
						notes = append(notes, fmt.Sprintf("%q is not a goal in her rules' words; planned instead for what is said to be wrong now: %s", q.Want, phrase(w.Say[r.To], g)))
						break right
					}
				}
			}
		}
		if q.Goal == nil {
			return Result{}, fmt.Errorf("(for you, not for the person) the goal: %w. Choose the nearest and ask again yourself; if none is near, her rules cannot plan this: answer the person in your own words, and never ask them to say it in these words", unread)
		}
	}
	goal, err := pl.atom(q.Goal, true)
	if err != nil {
		return Result{}, fmt.Errorf("the goal: %w", err)
	}
	r := Request{Goal: goal, As: q.As, Within: q.Within, Alternatives: q.Alternatives, Whole: true}
	seen := map[string]bool{}
	for _, a := range world {
		if pl.known[a] && !seen[a] {
			seen[a] = true
			r.World = append(r.World, a)
		}
	}
	var supposed []string
	w := pl.words()
	say := func(f Fact) string {
		if w != nil && w.Say[f["kind"]] != "" {
			return phrase(w.Say[f["kind"]], f)
		}
		return f["kind"]
	}
situation:
	for _, f := range q.Situation {
		a, err := pl.atom(f, false)
		if err != nil {
			return Result{}, fmt.Errorf("the situation: %w", err)
		}
		if seen[a] {
			continue
		}
		if w != nil && w.Read[f["kind"]] != "" {
			// what the asker wants changed is theirs to say (it is too loud for them, whatever is read): it stands
			// in the reading's place. Any other fact is a circumstance: a reading the host holds stands against it.
			slot := w.Read[f["kind"]]
			wanted := f["kind"] == q.Goal["kind"]
			for k, v := range f {
				wanted = wanted && (k == slot || q.Goal[k] == v)
			}
			for _, x := range pl.Vocabulary().Facts[f["kind"]][slot] {
				g := maps.Clone(f)
				g[slot] = x
				b, err := pl.atom(g, false)
				if err != nil || x == f[slot] || !seen[b] {
					continue
				}
				if !wanted {
					notes = append(notes, fmt.Sprintf("%q is not so and is left out: the home reads %s", say(f), say(g)))
					continue situation
				}
				notes = append(notes, fmt.Sprintf("the home reads %s; planned from %q, as the one who wants it changed says", say(g), say(f)))
				seen[b] = false
				r.World = slices.DeleteFunc(r.World, func(a string) bool { return a == b })
				seen[a] = true
				r.World = append(r.World, a)
				continue situation
			}
			if wanted { // the complaint itself, with no reading against it: the asker's own
				seen[a] = true
				r.World = append(r.World, a)
				continue
			}
		}
		seen[a] = true
		r.World = append(r.World, a)
		supposed = append(supposed, say(f))
	}
	deeds := map[string]Option{}
	for _, o := range pl.Universe() {
		deeds[o.Deed+" "+o.Class] = o
	}
	read := func(xs []string) ([]Option, error) {
		var out []Option
		var bad []string
		for _, x := range xs {
			k := strings.Join(strings.Fields(strings.ToLower(x)), " ")
			d, c, _ := strings.Cut(k, " ")
			o, ok := deeds[d+" "+strings.ReplaceAll(c, " ", "_")]
			if !ok {
				bad = append(bad, x)
				continue
			}
			out = append(out, o)
		}
		if len(out) == 0 && len(bad) > 0 { // fields, strictly: a person's or a host's mistake is said
			return nil, fmt.Errorf("%q is no deed the rules can plan with: it is one of %s", bad[0], strings.Join(pl.Vocabulary().Deeds, ", "))
		}
		for _, x := range bad {
			notes = append(notes, fmt.Sprintf("%q is no deed of the rules and is left out", x))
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
	res.World, res.Notes, res.Supposed = r.World, notes, supposed
	return res, err
}
