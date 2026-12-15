// Package plan answers which deeds, in which order, would bring a state about from here: a search over a planning
// sandbox (a program whose effect rules say what a deed would DO, nina-narratives ontology/plan), never over a
// running member. It is metispy's `plan GOAL` (metis/lang/plan.py) in this runtime, so a host can ask it of the
// world it holds now and hand the answer to whoever plans with it (a person, a model).
//
// A plan rule is known by its shape, not its name: it takes an option(D, K) token (a deed that may be tried,
// once) and leaves did(D, K). The search starts from the world given plus the options, branches on every enabled
// event, keeps each state once, and stops at a bound: the answer never depends on a seed. Nothing here acts: a
// plan authorises nothing, and each step's answer from the gate is imagined in the state that step would start
// from. The real gate is asked again when a step is really taken.
//
// The declaration (plan.yaml beside the sandbox) holds every name asked of the catalog: which rules say a role may
// do a deed, the gate's question and answers, and the cause check. No name of any ontology is in this package.
package plan

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"

	"github.com/metis-lang-dev/metis-runtime/internal/rt"
	"gopkg.in/yaml.v3"
)

const (
	// Cap: a plan longer than this is said to be too long to offer as one.
	Cap = 7
	// Bound: the states one search may visit.
	Bound = 20000
	// Slack: how many steps longer than the shortest way another way may be and still be sought.
	Slack = 2
)

// Option is a deed on a class.
type Option struct{ Deed, Class string }

func (o Option) String() string { return o.Deed + " " + words(o.Class) }

// Ask is a question of the catalog and the answers it may give, the first present winning.
type Ask struct {
	Ask     string      `yaml:"ask"`
	Answers [][2]string `yaml:"answers"`
	None    string      `yaml:"none"`
}

// Decl is plan.yaml.
type Decl struct {
	Self  string `yaml:"self"`
	Roles []struct {
		Rule, Role, Deed, Class string
	} `yaml:"roles"`
	Asker  string `yaml:"asker"`
	Gate   *Ask   `yaml:"gate"`
	Own    *Ask   `yaml:"own"`
	Causes *struct {
		Removes []string `yaml:"removes"`
		Level   string   `yaml:"level"`
		Ask     string   `yaml:"ask"`
		Other   []string `yaml:"other"`
	} `yaml:"causes"`
	Words `yaml:",inline"` // the translation level's part (words.go)
}

// Request is one question.
type Request struct {
	World        []string // the atoms that are so now, one token each ("at(music,here)", "level_is(noise,here,high)")
	Goal         string   // the atom to bring about
	With         []Option // the options, instead of every deed the role may do
	Without      []Option // options taken away
	Within       int      // steps (default 30)
	As           string   // the role (default: the declaration's self)
	Alternatives int      // plans wanted, at most 3 (default 3)
	// Whole: plan with every deed, not only the role's, and mark a step that is not the role's as somebody
	// else's; and go on past a step that ends one cause of several (the quality stays until the last is gone).
	// Without it the answer is metispy's: only the role's deeds, and such a step rejected.
	Whole bool
}

// Step is one deed of a plan, with the gate's imagined answer ("" when the declaration asks none).
type Step struct {
	Option
	Gate   string
	Means  string // the rule's own sentence for this step
	Leaves string // Whole: what this step does not yet change, and why ("leaves noise high: a washing here still pushes it")
}

// Found is one plan.
type Found struct {
	Steps   []Step
	Assumes []string // the rules' meanings the plan rests on
}

// Result is the answer.
type Result struct {
	Goal, Role string
	Options    []Option
	AllOptions bool     // the options are every deed the role may do
	Unknown    []Option // options no effect rule uses
	Already    bool     // the goal is so: no step is needed
	Plans      []Found
	Rejected   []string // every way ends one cause while another still holds: the reasons
	Lacking    []string // not reachable: what is lacking
	Exhausted  bool     // the search ran out of states (its "not reachable" is exact)
	States     int
	Within     int
	NoDecl     bool
	World      []string // the atoms planned from (Ask)
	Notes      []string // what was said and left out (Ask)
	Supposed   []string // what was said to be so and the host's world does not hold: taken on the asker's word (Ask)
}

// Reachable says whether a plan was found.
func (r Result) Reachable() bool { return len(r.Plans) > 0 }

// Planner is a loaded sandbox. Safe for concurrent use: one question at a time.
type Planner struct {
	mu     sync.Mutex
	p      *rt.Program
	decl   *Decl
	fresh  string       // the program's state as loaded
	planEv map[int]bool // the wire events that are plan rules
	makers map[string][]int
	known  map[string]bool // every atom some event names
	said   map[string]bool // the atoms worth saying: a premise of some rule, or what a plan rule leaves
	evs    []rt.Def        // the sandbox's events, read once from the runtime: a search scans them at every step
}

// Open loads a sandbox's artifact (members/<name> of its image: ground.wire, sidecar.json) and the declaration at
// decl ("" or a missing file: none).
func Open(artifact, decl string) (*Planner, error) {
	p, err := rt.Load(artifact)
	if err != nil {
		return nil, err
	}
	pl := &Planner{p: p, planEv: map[int]bool{}, makers: map[string][]int{}, known: map[string]bool{}, said: map[string]bool{}}
	weights, err := p.Ports("weight")
	if err != nil {
		p.Close()
		return nil, err
	}
	if p.Matched() {
		p.Close()
		return nil, fmt.Errorf("%s: a search needs the program's events, and it is carried as its rules", artifact)
	}
	for _, d := range p.Defs() {
		pl.evs = append(pl.evs, d)
	}
	for _, port := range weights { // a search branches on every way: no way is likelier
		if err := p.BindWeight(port, func([]string, rt.Counts) float64 { return 1 }); err != nil {
			p.Close()
			return nil, err
		}
	}
	if pl.fresh, err = p.Snapshot(); err != nil {
		p.Close()
		return nil, err
	}
	for i, e := range pl.evs {
		takes, leaves := false, false
		for _, c := range append(append([]rt.Count{}, e.Consume...), e.Persist...) {
			takes = takes || strings.HasPrefix(c.Atom, "option(")
			pl.known[c.Atom] = true
			if e.Kind() == "clause" {
				pl.said[c.Atom] = true
			}
		}
		for _, c := range e.Produce {
			leaves = leaves || strings.HasPrefix(c.Atom, "did(")
			pl.known[c.Atom] = true
			if e.Kind() == "clause" {
				pl.makers[c.Atom] = append(pl.makers[c.Atom], i)
			}
		}
		if e.Kind() == "clause" && takes && leaves {
			pl.planEv[i] = true
			for _, c := range e.Produce {
				pl.said[c.Atom] = true
			}
		}
	}
	if decl != "" {
		if b, err := os.ReadFile(decl); err == nil {
			pl.decl = &Decl{}
			if err := yaml.Unmarshal(b, pl.decl); err != nil {
				p.Close()
				return nil, fmt.Errorf("%s: %w", decl, err)
			}
		} else if !os.IsNotExist(err) {
			p.Close()
			return nil, err
		}
	}
	return pl, nil
}

// OpenImage loads the sandbox from its image directory (IMAGE/members/<member>) with plan.yaml beside the image
// or, when it has none, at decl.
func OpenImage(image, member, decl string) (*Planner, error) {
	if own := filepath.Join(image, "plan.yaml"); decl == "" || fileExists(own) {
		decl = own
	}
	return Open(filepath.Join(image, "members", member), decl)
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// Close frees the sandbox.
func (pl *Planner) Close() { pl.p.Close() }

// Knows says whether the sandbox has a word for the atom (some rule takes or leaves it): a goal it does not know
// cannot be stated in its terms.
func (pl *Planner) Knows(atom string) bool { return pl.known[atom] }

// Universe is every option a plan rule can use.
func (pl *Planner) Universe() []Option {
	seen, out := map[Option]bool{}, []Option{}
	for i := range pl.evs {
		if !pl.planEv[i] {
			continue
		}
		e := pl.evs[i]
		for _, c := range append(append([]rt.Count{}, e.Consume...), e.Persist...) {
			if p, xs := args(c.Atom); p == "option" && len(xs) == 2 && !seen[Option{xs[0], xs[1]}] {
				seen[Option{xs[0], xs[1]}] = true
				out = append(out, Option{xs[0], xs[1]})
			}
		}
	}
	return out
}

// Allows is what the role may do, from the rules the declaration names.
func (pl *Planner) Allows(role string) map[Option]bool {
	out := map[Option]bool{}
	if pl.decl == nil {
		return out
	}
	for _, e := range pl.evs {
		if e.Kind() != "clause" {
			continue
		}
		head, b := bind(e.Name)
		for _, r := range pl.decl.Roles {
			if r.Rule != head {
				continue
			}
			who := r.Role
			if who != strings.ToLower(who) {
				who = b[r.Role]
			}
			if who == role {
				out[Option{b[r.Deed], b[r.Class]}] = true
			}
		}
	}
	return out
}

type state struct {
	stage  int
	counts map[string]int
	snap   string
}

func (s state) key() string {
	ks := make([]string, 0, len(s.counts))
	for a, n := range s.counts {
		if n > 0 {
			ks = append(ks, fmt.Sprintf("%s=%d", a, n))
		}
	}
	sort.Strings(ks)
	return fmt.Sprintf("%d|%s", s.stage, strings.Join(ks, ","))
}

func (pl *Planner) here() (state, error) {
	st, _, err := pl.p.Stage()
	if err != nil {
		return state{}, err
	}
	cs, err := pl.p.Counts()
	if err != nil {
		return state{}, err
	}
	m := make(map[string]int, len(cs))
	for _, c := range cs {
		if c.N > 0 {
			m[c.Atom] = c.N
		}
	}
	snap, err := pl.p.Snapshot()
	return state{st, m, snap}, err
}

type link struct {
	from   string // the parent's key
	ev     int
	leaves string // the step left the quality as it was, another cause holding it: why
}

// Plan answers one request.
func (pl *Planner) Plan(q Request) (Result, error) {
	pl.mu.Lock()
	defer pl.mu.Unlock()
	if q.Within <= 0 {
		q.Within = 30
	}
	if q.Alternatives <= 0 || q.Alternatives > 3 {
		q.Alternatives = 3
	}
	role := q.As
	if role == "" && pl.decl != nil {
		role = pl.decl.Self
	}
	res := Result{Goal: q.Goal, Role: role, Within: q.Within, NoDecl: pl.decl == nil}
	if err := pl.p.Restore(pl.fresh); err != nil {
		return res, err
	}
	if err := pl.assert(q.World...); err != nil {
		return res, err
	}
	base, err := pl.here()
	if err != nil {
		return res, err
	}
	if base.counts[q.Goal] > 0 {
		res.Already = true
		return res, nil
	}
	universe := pl.Universe()
	inU := map[Option]bool{}
	for _, o := range universe {
		inU[o] = true
	}
	without := map[Option]bool{}
	for _, o := range q.Without {
		without[o] = true
	}
	notRole := map[Option]bool{}
	var options []Option
	switch {
	case len(q.With) > 0:
		options = append(options, q.With...)
	case pl.decl != nil && len(pl.decl.Roles) > 0:
		allows := pl.Allows(role)
		for _, o := range universe {
			if allows[o] || q.Whole {
				options = append(options, o)
			}
			if !allows[o] {
				notRole[o] = true
			}
		}
		res.AllOptions = true
	default:
		options = append(options, universe...)
		res.AllOptions = true
	}
	kept := options[:0:0]
	for _, o := range options {
		if without[o] {
			continue
		}
		kept = append(kept, o)
		if !inU[o] {
			res.Unknown = append(res.Unknown, o)
		}
	}
	res.Options = kept
	if err := pl.p.Restore(base.snap); err != nil {
		return res, err
	}
	var lines []string
	for _, o := range kept {
		lines = append(lines, fmt.Sprintf("option(%s,%s)", o.Deed, o.Class))
	}
	if err := pl.assert(lines...); err != nil {
		return res, err
	}
	start, err := pl.here()
	if err != nil {
		return res, err
	}
	found, parent, states, rejected, exhausted, err := pl.search(start, q.Goal, q.Within, q.Whole)
	if err != nil {
		return res, err
	}
	res.Exhausted, res.States = exhausted, len(parent)
	for _, goalKey := range found {
		var path []link
		for k := goalKey; parent[k].from != ""; k = parent[k].from {
			path = append(path, parent[k])
		}
		for i, j := 0, len(path)-1; i < j; i, j = i+1, j-1 {
			path[i], path[j] = path[j], path[i]
		}
		f, starts := pl.steps(q.Goal, path)
		if len(f.Steps) == 0 || has(res.Plans, f) || more(res.Plans, f) {
			continue
		}
		for i := range f.Steps {
			if q.Whole && notRole[f.Steps[i].Option] { // not asked of the gate: it is nobody's request yet
				f.Steps[i].Gate = fmt.Sprintf("not %s's to do: a step for somebody else", role)
				continue
			}
			if f.Steps[i].Gate, err = pl.gate(role, f.Steps[i].Option, states[starts[i]]); err != nil {
				return res, err
			}
		}
		res.Plans = append(res.Plans, f)
		if len(res.Plans) >= q.Alternatives {
			break
		}
	}
	if q.Whole { // the role's own way before one that waits for somebody else (else as found: not ranked)
		others := func(f Found) (n int) {
			for _, st := range f.Steps {
				if notRole[st.Option] {
					n++
				}
			}
			return
		}
		sort.SliceStable(res.Plans, func(i, j int) bool { return others(res.Plans[i]) < others(res.Plans[j]) })
	}
	if len(res.Plans) == 0 {
		res.Rejected = uniq(rejected)
		if len(res.Rejected) == 0 && exhausted {
			res.Lacking = pl.lacking(q.Goal, base.counts, kept, without, notRole, role)
		}
	}
	return res, nil
}

func has(ps []Found, f Found) bool {
	for _, p := range ps {
		if len(p.Steps) != len(f.Steps) {
			continue
		}
		same := true
		for i := range p.Steps {
			same = same && p.Steps[i].Option == f.Steps[i].Option
		}
		if same {
			return true
		}
	}
	return false
}

func (pl *Planner) assert(atoms ...string) error {
	if len(atoms) == 0 {
		return nil
	}
	lines := make([]string, len(atoms))
	for i, a := range atoms {
		lines[i] = "+" + strings.TrimSpace(a)
	}
	_, err := pl.p.Do(lines...)
	return err
}

// search: breadth first from start over (stage, counts), every enabled event a branch, each state once.
func (pl *Planner) search(start state, goal string, within int, whole bool) (found []string, parent map[string]link, states map[string]state, rejected []string, exhausted bool, err error) {
	sk := start.key()
	parent, states = map[string]link{sk: {}}, map[string]state{sk: start}
	frontier := []string{sk}
	for depth := 0; len(frontier) > 0 && depth < within; depth++ {
		// A way found: other ways are sought no more than Slack steps longer than the shortest. Without this the
		// search went on to its bound after the first way (20000 states, 6 to 8 s for a one-step plan in a house's
		// sandbox; the live gate, 2026-12-10), looking for ways nobody would be offered.
		if len(found) > 0 && within > depth+Slack {
			within = depth + Slack
		}
		var next []string
		for _, k := range frontier {
			st := states[k]
			if err = pl.p.Restore(st.snap); err != nil {
				return
			}
			var cands []rt.Candidate
			if cands, err = pl.p.Enabled(); err != nil {
				return
			}
			for _, c := range cands {
				ev := pl.evs[c.Index]
				var leaves string
				if pl.planEv[c.Index] {
					if why := pl.otherCauses(ev, st); len(why) > 0 {
						rejected = append(rejected, why...)
						if !whole {
							continue
						}
						leaves = strings.Join(why, "; ")
					}
				}
				if err = pl.p.Restore(st.snap); err != nil {
					return
				}
				if _, err = pl.p.Fire(c.Index); err != nil {
					return
				}
				if leaves != "" { // the step is taken, and the level it would have changed put back: another cause holds it
					lvl := pat(pl.decl.Causes.Level)
					var back []string
					for _, x := range ev.Consume {
						if lvl.MatchString(x.Atom) {
							back = append(back, fmt.Sprintf("+%s %d", x.Atom, x.N))
						}
					}
					for _, x := range ev.Produce {
						if lvl.MatchString(x.Atom) {
							back = append(back, fmt.Sprintf("-%s %d", x.Atom, x.N))
						}
					}
					if _, err = pl.p.Do(back...); err != nil {
						return
					}
				}
				var n state
				if n, err = pl.here(); err != nil {
					return
				}
				nk := n.key()
				if _, seen := parent[nk]; seen {
					continue
				}
				parent[nk], states[nk] = link{k, c.Index, leaves}, n
				if n.counts[goal] > 0 {
					found = append(found, nk)
				} else {
					next = append(next, nk)
				}
				if len(parent) >= Bound {
					return found, parent, states, rejected, false, nil
				}
			}
		}
		frontier = next
		if len(frontier) == 0 || len(found) > 0 && depth+1 >= within {
			exhausted = true // nothing more to visit, or nothing more worth visiting: not cut short by the bound
		}
	}
	return
}

// otherCauses: a step that takes a cause away, while the sandbox's own why-rules find another cause of the same
// quality and level in the state after it: the reasons.
func (pl *Planner) otherCauses(ev rt.Def, st state) []string {
	if pl.decl == nil || pl.decl.Causes == nil {
		return nil
	}
	cz := pl.decl.Causes
	var did []string
	for _, c := range ev.Produce {
		if p, xs := args(c.Atom); p == "did" && len(xs) == 2 {
			did = xs
			break
		}
	}
	if did == nil || !in(cz.Removes, did[0]) {
		return nil
	}
	lvl := pat(cz.Level)
	var ql map[string]string
	for _, c := range append(append([]rt.Count{}, ev.Consume...), ev.Persist...) {
		if m := match(lvl, c.Atom); m != nil {
			ql = m
			break
		}
	}
	if ql == nil {
		return nil
	}
	k := did[1]
	h := make(map[string]int, len(st.counts)+2)
	for a, n := range st.counts {
		h[a] = n
	}
	for _, c := range ev.Consume {
		h[c.Atom] -= c.N
	}
	for _, c := range ev.Produce {
		h[c.Atom] += c.N
	}
	h[fill(cz.Ask, ql)]++
	evPersist := map[string]bool{}
	for _, c := range ev.Persist {
		evPersist[c.Atom] = true
	}
	var others []*regexp.Regexp
	for _, o := range cz.Other {
		others = append(others, pat(o))
	}
	var out []string
	for _, c := range pl.evs {
		if c.Kind() != "clause" {
			continue
		}
		ok := true
		for _, x := range c.Consume {
			ok = ok && h[x.Atom] >= x.N
		}
		for _, x := range c.Persist {
			ok = ok && h[x.Atom] >= x.N
		}
		if !ok {
			continue
		}
		for _, a := range c.Produce {
			for _, o := range others {
				b := match(o, a.Atom)
				if b == nil || b["Q"] != ql["Q"] || b["L"] != ql["L"] {
					continue
				}
				if b["C"] == k { // its own class: only another occurrence than the one the step eases
					short := false
					for _, x := range append(append([]rt.Count{}, c.Consume...), c.Persist...) {
						if evPersist[x.Atom] && h[x.Atom] < x.N+1 {
							short = true
						}
					}
					if short {
						continue
					}
				}
				q, s := words(ql["Q"]), words(b["S"])
				var src string
				switch {
				case b["C"] == k:
					src = fmt.Sprintf("another %s %s still pushes it", words(b["C"]), s)
				case b["C"] != "":
					src = fmt.Sprintf("a %s %s still pushes it", words(b["C"]), s)
				default:
					src = fmt.Sprintf("it is %s %s too, and comes in", ql["L"], s)
				}
				out = append(out, fmt.Sprintf("'%s %s' leaves %s %s: %s", did[0], words(k), q, ql["L"], src))
			}
		}
	}
	return uniq(out)
}

// steps: the plan events the goal depends on along one path (walked back over what each event takes and leaves),
// in order; the rules' meanings; the key of the state each step starts from.
func (pl *Planner) steps(goal string, path []link) (Found, []string) {
	need := map[string]bool{goal: true}
	type kept struct {
		from, leaves string
		ev           int
	}
	var keep []kept
	for i := len(path) - 1; i >= 0; i-- {
		ev := pl.evs[path[i].ev]
		hit := false
		for _, c := range ev.Produce {
			hit = hit || need[c.Atom]
		}
		if !hit && path[i].leaves == "" { // a step that left the quality is kept: the last cause's end rests on it
			continue
		}
		keep = append(keep, kept{path[i].from, path[i].leaves, path[i].ev})
		for _, c := range ev.Consume {
			need[c.Atom] = true
		}
		for _, c := range ev.Persist {
			need[c.Atom] = true
		}
	}
	var f Found
	var starts []string
	for i := len(keep) - 1; i >= 0; i-- {
		if !pl.planEv[keep[i].ev] {
			continue
		}
		ev := pl.evs[keep[i].ev]
		for _, c := range ev.Produce {
			if p, xs := args(c.Atom); p == "did" && len(xs) == 2 {
				f.Steps = append(f.Steps, Step{Option: Option{xs[0], xs[1]}, Leaves: strings.TrimPrefix(keep[i].leaves, fmt.Sprintf("'%s %s' ", xs[0], words(xs[1])))})
				starts = append(starts, keep[i].from)
			}
		}
		if line := pl.p.Doc(keep[i].ev).Line; line != "" {
			_, b := bind(ev.Name)
			means := hole.ReplaceAllStringFunc(line, func(m string) string {
				if v, ok := b[m[1:len(m)-1]]; ok {
					return words(v)
				}
				return m[1 : len(m)-1]
			})
			f.Assumes = append(f.Assumes, means)
			if n := len(f.Steps); n > 0 && f.Steps[n-1].Means == "" {
				f.Steps[n-1].Means = means
			}
		}
	}
	f.Assumes = uniq(f.Assumes)
	return f, starts
}

// gate: the gate's answer for one step in the state it would start from, the plan's bookkeeping taken out: the
// declaration's `own` question for the self role (her idea), `gate` for any other (that role's request, every
// other asker removed first).
func (pl *Planner) gate(role string, o Option, st state) (string, error) {
	if pl.decl == nil {
		return "", nil
	}
	g, own := pl.decl.Gate, role == pl.decl.Self
	if own {
		g = pl.decl.Own
	}
	if g == nil {
		return "", nil
	}
	if err := pl.p.Restore(st.snap); err != nil {
		return "", err
	}
	var asker *regexp.Regexp
	if pl.decl.Asker != "" {
		asker = pat(pl.decl.Asker)
	}
	var lines []string
	for a, n := range st.counts {
		if strings.HasPrefix(a, "option(") || strings.HasPrefix(a, "did(") || asker != nil && asker.MatchString(a) {
			lines = append(lines, fmt.Sprintf("-%s %d", a, n))
		}
	}
	sort.Strings(lines)
	b := map[string]string{"D": o.Deed, "K": o.Class, "R": role}
	if asker != nil && !own {
		lines = append(lines, "+"+fill(pl.decl.Asker, b))
	}
	lines = append(lines, "+"+fill(g.Ask, b))
	if _, err := pl.p.Do(lines...); err != nil {
		return "", err
	}
	for i := 0; i < 200; i++ {
		r, _, err := pl.p.Step()
		if err != nil {
			return "", err
		}
		if r != rt.Fired {
			break
		}
	}
	cs, err := pl.p.Counts()
	if err != nil {
		return "", err
	}
	now := map[string]int{}
	for _, c := range cs {
		now[c.Atom] = c.N
	}
	for _, a := range g.Answers {
		if now[fill(a[0], b)] > 0 {
			return a[1], nil
		}
	}
	if g.None != "" {
		return g.None, nil
	}
	return "no answer", nil
}

// lacking: why the goal cannot be assembled from here: for each rule that could make it, the premise nothing
// provides (an option not given, not the role's, or an atom no rule makes).
func (pl *Planner) lacking(goal string, world map[string]int, options []Option, without, notRole map[Option]bool, role string) []string {
	held := make(map[string]int, len(world)+len(options))
	for a, n := range world {
		held[a] = n
	}
	for _, o := range options {
		held[fmt.Sprintf("option(%s,%s)", o.Deed, o.Class)] = 1
	}
	evs := pl.evs
	premises := func(i int) []string {
		var out []string
		for _, c := range append(append([]rt.Count{}, evs[i].Consume...), evs[i].Persist...) {
			if held[c.Atom] <= 0 {
				out = append(out, c.Atom)
			}
		}
		return out
	}
	var missing func(atom string, d int, seen map[int]bool) []string
	missing = func(atom string, d int, seen map[int]bool) []string {
		if held[atom] > 0 {
			return nil
		}
		if p, xs := args(atom); p == "option" && len(xs) == 2 {
			o := Option{xs[0], xs[1]}
			switch {
			case without[o]:
				return []string{fmt.Sprintf("'%s' is left out (without)", o)}
			case notRole[o]:
				return []string{fmt.Sprintf("'%s' is not %s's to do (no rule allows it): a step for somebody else", o, role)}
			}
			return []string{fmt.Sprintf("the deed '%s' is not among the options", o)}
		}
		var ms []int
		for _, i := range pl.makers[atom] {
			if !seen[i] {
				ms = append(ms, i)
			}
		}
		if len(ms) == 0 {
			return []string{atom + ": nothing here makes it, and it is not so now"}
		}
		if d == 0 {
			return []string{atom + ": not so now"}
		}
		if len(ms) > 12 {
			ms = ms[:12]
		}
		var best []string
		first := true
		for _, i := range ms {
			s2 := map[int]bool{i: true}
			for k := range seen {
				s2[k] = true
			}
			var why []string
			for _, a := range premises(i) {
				why = append(why, missing(a, d-1, s2)...)
			}
			if first || len(why) < len(best) {
				best, first = why, false
			}
		}
		return best
	}
	var out []string
	ms := pl.makers[goal]
	if len(ms) > 20 {
		ms = ms[:20]
	}
	for _, i := range ms {
		if !pl.planEv[i] {
			continue
		}
		var why []string
		for _, a := range premises(i) {
			why = append(why, missing(a, 2, map[int]bool{i: true})...)
		}
		line := "by " + evs[i].Name + ": every premise is there, but no run within the steps given reaches it"
		if why = uniq(why); len(why) > 0 {
			line = "by " + evs[i].Name + ": " + strings.Join(why, "; ")
		}
		if !in(out, line) {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		return []string{fmt.Sprintf("no effect rule makes %s: it cannot be planned for in these terms", goal)}
	}
	if len(out) > 6 {
		out = out[:6]
	}
	return out
}

// Text is the answer in the words of metispy's shell (a person or a model reads it as it is).
func (r Result) Text() string {
	head := "plan " + r.Goal
	if r.Already {
		return head + "\n  already so: no step is needed."
	}
	who := "no role; "
	if r.Role != "" {
		who = "as " + r.Role + "; "
	}
	var os []string
	for _, o := range r.Options {
		os = append(os, o.String())
	}
	opts := strings.Join(os, ", ")
	switch {
	case len(os) == 0:
		opts = "none"
	case r.AllOptions:
		opts = fmt.Sprintf("every deed %s may do (%d)", orShe(r.Role), len(os))
	}
	out := []string{head + "  (" + who + "options: " + opts + ")"}
	if len(r.World) > 0 {
		out = append(out, "  from: "+strings.Join(r.World, " "))
	}
	for _, n := range r.Notes {
		out = append(out, "  note: "+n)
	}
	if r.NoDecl {
		out = append(out, "  note: no plan.yaml beside the catalog: every option, no gate, no check of other causes")
	}
	if len(r.Unknown) > 0 {
		var us []string
		for _, o := range r.Unknown {
			us = append(us, o.String())
		}
		out = append(out, "  note: no effect rule uses "+strings.Join(us, ", "))
	}
	switch {
	case len(r.Plans) > 0:
		gated := false
		for n, p := range r.Plans {
			if n == 0 {
				out = append(out, "  REACHABLE. Plan:")
			} else {
				out = append(out, fmt.Sprintf("  Alternative %d (not ranked):", n))
			}
			for j, s := range p.Steps {
				line := fmt.Sprintf("    %d. %s", j+1, s.Option)
				if s.Gate != "" {
					line += "  — " + s.Gate
					gated = true
				}
				out = append(out, line)
				if s.Leaves != "" {
					out = append(out, "       this step alone "+s.Leaves)
				}
			}
			for _, a := range p.Assumes {
				out = append(out, "     assumes, by her rules: "+a)
			}
			if len(p.Steps) > Cap {
				out = append(out, fmt.Sprintf("     note: %d steps, more than %d: too long to offer as one plan", len(p.Steps), Cap))
			}
		}
		if gated {
			out = append(out, "  (each answer is the gate's in the state that step would start from, imagined: "+
				"the real gate is asked again when a step is really taken)")
		}
		if len(r.Plans) > 1 {
			out = append(out, "  (alternatives, not ranked)")
		} else if r.Exhausted {
			out = append(out, "  (one plan: no other way with these options)")
		} else {
			out = append(out, fmt.Sprintf("  (one plan: no other way with these options, within the %d states searched)", r.States))
		}
	case len(r.Rejected) > 0:
		out = append(out, "  NOT REACHABLE: every way ends one cause while another still holds the quality.")
		for _, l := range r.Rejected {
			out = append(out, "  lacking: "+l)
		}
	case r.Exhausted:
		out = append(out, fmt.Sprintf("  NOT REACHABLE from here within %d steps.", r.Within))
		for _, l := range r.Lacking {
			out = append(out, "  lacking: "+l)
		}
	default:
		out = append(out, fmt.Sprintf("  NOT FOUND within the %d states searched (the search was cut, not "+
			"exhausted: it may still be reachable; try within N)", r.States))
	}
	cut := ""
	if !r.Exhausted {
		cut = " (cut at the bound)"
	}
	out = append(out, fmt.Sprintf("  searched %d states%s", r.States, cut))
	return strings.Join(out, "\n")
}

func orShe(role string) string {
	if role == "" {
		return "anybody"
	}
	return role
}

var (
	atomRe = regexp.MustCompile(`^([a-z_]+)\((.*)\)$`)
	hole   = regexp.MustCompile(`\{\w+\}`)
)

// args: option(begin,airing) -> ("option", [begin airing]).
func args(atom string) (string, []string) {
	m := atomRe.FindStringSubmatch(atom)
	if m == nil {
		return atom, nil
	}
	xs := strings.Split(m[2], ",")
	for i := range xs {
		xs[i] = strings.TrimSpace(xs[i])
	}
	return m[1], xs
}

func words(s string) string { return strings.ReplaceAll(s, "_", " ") }

// bind: admit[D=begin,K=airing,R=owner] -> ("admit", {D: begin, …}).
func bind(name string) (string, map[string]string) {
	head, rest, _ := strings.Cut(name, "[")
	b := map[string]string{}
	for _, x := range strings.Split(strings.TrimSuffix(rest, "]"), ",") {
		if k, v, ok := strings.Cut(x, "="); ok {
			b[k] = v
		}
	}
	return head, b
}

var pats sync.Map

// pat: "cause({Q},{L},{C},{S})" -> a regexp with named groups.
func pat(p string) *regexp.Regexp {
	if r, ok := pats.Load(p); ok {
		return r.(*regexp.Regexp)
	}
	var b strings.Builder
	pos := 0
	for _, m := range hole.FindAllStringIndex(p, -1) {
		b.WriteString(regexp.QuoteMeta(p[pos:m[0]]))
		b.WriteString("(?P<" + p[m[0]+1:m[1]-1] + ">[a-z0-9_]+)")
		pos = m[1]
	}
	b.WriteString(regexp.QuoteMeta(p[pos:]))
	r := regexp.MustCompile("^" + b.String() + "$")
	pats.Store(p, r)
	return r
}

func match(r *regexp.Regexp, atom string) map[string]string {
	m := r.FindStringSubmatch(atom)
	if m == nil {
		return nil
	}
	out := map[string]string{}
	for i, n := range r.SubexpNames() {
		if n != "" {
			out[n] = m[i]
		}
	}
	return out
}

func fill(p string, b map[string]string) string {
	return hole.ReplaceAllStringFunc(p, func(m string) string { return b[m[1:len(m)-1]] })
}

func in(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

func uniq(xs []string) []string {
	seen, out := map[string]bool{}, xs[:0:0]
	for _, x := range xs {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

// more: a plan that holds every step of one already found, and others: no other way, the same with a step too many.
func more(plans []Found, f Found) bool {
	for _, p := range plans {
		n := 0
		for _, a := range p.Steps {
			for _, b := range f.Steps {
				if a.Option == b.Option {
					n++
					break
				}
			}
		}
		if n == len(p.Steps) && len(f.Steps) > n {
			return true
		}
	}
	return false
}

// Brief is the answer for a model to read before it speaks: each way with its steps in order, each step with the
// rule's own sentence, what the gate would say to it and what it alone leaves undone; or why there is no way. No
// atoms: nothing here is to be said back to a person as it stands.
func (r Result) Brief() string {
	var out []string
	for _, n := range r.Notes {
		out = append(out, "note: "+n)
	}
	if len(r.Supposed) > 0 {
		out = append(out, "Taken on your word, with nothing in the home that says it: "+strings.Join(r.Supposed, "; ")+
			". That holds only if the person said it or your home's lines did; if it is your guess, this answer is "+
			"worth nothing: ask the person, or plan again without it. Telling the way, say what it rests on.")
	}
	switch {
	case r.Already:
		out = append(out, "It is already so: nothing to do.")
	case len(r.Plans) > 0:
		for n, p := range r.Plans {
			head := "A way, in this order:"
			if len(r.Plans) > 1 {
				head = fmt.Sprintf("Way %d of %d, in this order:", n+1, len(r.Plans))
			}
			out = append(out, head)
			for j, s := range p.Steps {
				line := fmt.Sprintf("  %d. %s", j+1, s.Option)
				if s.Means != "" {
					line += " (" + strings.TrimSuffix(s.Means, ".") + ")"
				}
				if s.Gate != "" {
					line += ". Her rules' answer if it were asked now: " + s.Gate
				}
				if s.Leaves != "" {
					line += ". Alone it " + s.Leaves + ": the next step is needed too"
				}
				out = append(out, line+".")
			}
		}
		if len(r.Plans) > 1 {
			out = append(out, "The ways are alternatives: any one is enough. Nothing has been done yet.")
		} else {
			out = append(out, "Every step of it is needed. Nothing has been done yet.")
		}
	default:
		out = append(out, "No way to it by her rules from what is known now.")
		for i, l := range r.Lacking {
			if i == 4 {
				break
			}
			out = append(out, "  lacking: "+l)
		}
		out = append(out, "If the person or your home's lines told you more of what is so now, ask again with it; never with a guess. Else answer the person without a plan, or ask them what you would need to know; do not ask them for other words.")
	}
	return strings.Join(out, "\n")
}
