package dagent

import (
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// A question is one beat of the composition's own director that is no arrival: rules it includes beside its routing
// (Nina's ontology) are asked something (asked(..), became(..), noted(..)), and what they conclude is read and taken
// away again. It is a transaction on the director's REAL counts; nothing is worked out from the trace, whose rows
// hold the lines put in as well.

// ErrDirectorBusy: the director is routing, or has something waiting. It is well: ask again at a later beat.
var ErrDirectorBusy = errors.New("the director is busy")

// ErrDirectorFailed: the director did not answer. Never silence, and never a "no". When what was asked could not be
// taken away again its state is unknown, and every later question fails too, until the composition is loaded again.
var ErrDirectorFailed = errors.New("the director failed")

// Asked says what in the director's program is the asker's: Owns an atom (all else is the director's own, and is
// never touched), Keep those of them that are the rules' memory.
type Asked struct {
	Owns, Keep func(atom string) bool
	// Fired (nil: not asked for) is told the rules the question's beat fired, in order (Agent.FiredSince), when it
	// answered: the base of her host's narration of what the rules concluded.
	Fired func([]TraceRow)
	// Seed (0: none, the rng as it is) seeds the director's normative rng before the question's beat, so that the
	// same question on the same kept state answers the same when it is asked again from a log (a replay).
	Seed uint64
}

func (t *Tick) directorCounts(a *Agent) map[string]int {
	out := map[string]int{}
	for x, n := range a.Sh.Counts.Map() {
		if n != 0 {
			out[x] = n
		}
	}
	return out
}

// busy: something of the director's own is under way or waits. A host that cannot say whether lines wait for its next
// tick cannot be asked at all.
func (t *Tick) busy(a *Agent, now map[string]int) (string, error) {
	var h any = a.Sh.Plugin
	if g, ok := h.(gatedHost); ok {
		h = g.Host
	}
	q, ok := h.(interface{ Queued() bool })
	switch {
	case !ok:
		return "", fmt.Errorf("%w: its host does not say whether lines wait (%T)", ErrDirectorFailed, h)
	case len(t.Dir.Queue) > 0:
		return "an arrival waits", nil
	case q.Queued():
		return "a line waits for its tick", nil
	case a.cut:
		return "its last beat was cut short", nil
	case t.dirTraces != nil:
		return "it is in a beat", nil
	}
	for x := range now {
		switch kindOfAtom(x) {
		case "seen", "idle", "pending", "rerouted":
			return x, nil
		}
	}
	return "", nil
}

// askBeat puts the lines in and gives the director one beat: its trace rows, or the first thing that went wrong. Every
// reply of both is read.
func (t *Tick) askBeat(name string, a *Agent, lines []string) (rows []TraceRow, err error) {
	var traces [][]TraceRow
	t.dirTraces = &traces
	defer func() { t.dirTraces = nil }()
	ls := make([]any, len(lines))
	for i, l := range lines {
		ls[i] = l
	}
	for _, msg := range []map[string]any{{"world": ls}, {"clock": "beat"}} {
		for _, r := range t.serve(name, msg) {
			if r["kind"] == "error" {
				if err == nil {
					err = fmt.Errorf("%w: %v", ErrDirectorFailed, r["error"])
				}
				continue
			}
			t.sift(name, r)
		}
		if err != nil {
			return nil, err
		}
	}
	for _, tr := range traces {
		rows = append(rows, tr...)
	}
	switch {
	case a.Over:
		return rows, fmt.Errorf("%w: its run is over", ErrDirectorFailed)
	case a.cut:
		return rows, fmt.Errorf("%w: its beat did not finish", ErrDirectorFailed)
	}
	return rows, nil
}

// Question asks, as one beat. → what the rules left that was not there before (so not what they used up), already
// taken away again but for their memory. ErrDirectorBusy: not asked, or asked in a beat that turned out to route (that
// is carried out, and nothing of the question stays). ErrDirectorFailed: no answer. Not for use within a beat.
func (t *Tick) Question(atoms []string, of Asked) (left []string, err error) {
	if t.Dir == nil {
		return nil, fmt.Errorf("%w: there is none", ErrDirectorFailed)
	}
	name := t.Dir.Name
	why := ""
	defer func() {
		f := F{"director": name, "atoms": atoms, "left": left, "beat": t.Beat}
		if err != nil {
			f["error"] = err.Error()
		}
		if why != "" {
			f["busy"] = why
		}
		t.journal("tick-question", f)
	}()
	if t.broken != "" {
		return nil, fmt.Errorf("%w: its state is unknown since: %s", ErrDirectorFailed, t.broken)
	}
	a := t.D.Agents[name]
	if a == nil {
		return nil, fmt.Errorf("%w: no member %s", ErrDirectorFailed, name)
	}
	for _, x := range atoms {
		if !atomForm.MatchString(x) {
			return nil, fmt.Errorf("%w: %q is no atom", ErrDirectorFailed, x)
		}
		if !of.Owns(x) {
			return nil, fmt.Errorf("%w: %s is not the asker's to put in", ErrDirectorFailed, x)
		}
	}
	before := t.directorCounts(a)
	if why, err = t.busy(a, before); err != nil {
		return nil, err
	} else if why != "" {
		return nil, ErrDirectorBusy
	}
	var owned []string
	for x := range before {
		if of.Owns(x) {
			owned = append(owned, x)
		}
	}
	made := a.Sh.Why.makersOf(owned)
	if of.Seed != 0 {
		if err := a.Sh.P.Seed(of.Seed); err != nil {
			return nil, fmt.Errorf("%w: its seed: %v", ErrDirectorFailed, err)
		}
	}
	lines := make([]string, len(atoms))
	for i, x := range atoms {
		lines[i] = "+" + x
	}
	n0 := len(a.Sh.Rows)
	rows, err := t.askBeat(name, a, lines)
	fired := a.FiredSince(n0) // the question's own beat: not the beat that takes its atoms away again
	if err != nil {
		// a question the rules cannot take (an atom they do not know) is refused whole; no more are asked only when it
		// cannot be seen that nothing of it stayed
		now := t.directorCounts(a)
		still, e := t.busy(a, now)
		if e != nil || still != "" || a.Over || len(t.putBack(before, now, of, func(x string) int { return before[x] })) > 0 || t.routes(rows, of) {
			t.broken = err.Error()
		}
		return nil, err
	}
	routed := t.routes(rows, of)
	after := t.directorCounts(a)
	for x, n := range after {
		if of.Owns(x) && n > before[x] {
			left = append(left, x)
		}
	}
	sort.Strings(left)
	// put back: only the asker's atoms, by what they are now; a beat that routed keeps none of its memory either (the
	// question is asked again)
	want := func(x string) int {
		if !routed && of.Keep(x) {
			return after[x]
		}
		return before[x]
	}
	if back := t.putBack(before, after, of, want); len(back) > 0 {
		more, e := t.askBeat(name, a, back)
		if e == nil {
			routed = t.routes(more, of) || routed
			rows = append(rows, more...)
			now := t.directorCounts(a)
			if off := t.putBack(before, now, of, want); len(off) > 0 {
				e = fmt.Errorf("%w: still to be taken away: %s", ErrDirectorFailed, strings.Join(off, " "))
			}
		}
		if e != nil {
			t.broken = e.Error()
			if routed {
				t.Dir.Absorb(rows)
			}
			return nil, e
		}
	}
	for x := range made { // the memory a question keeps has the makers it has now
		if !routed && of.Keep(x) {
			delete(made, x)
		}
	}
	a.Sh.Why.putBack(made, before)
	if routed {
		why = "its beat routed"
		t.Dir.Absorb(rows)
		return nil, ErrDirectorBusy
	}
	if of.Fired != nil {
		of.Fired(fired)
	}
	return left, nil
}

// routes: a rule of the director's own fired (its rows use or make an atom that is not the asker's). The lines a host
// puts in are no rule's.
func (t *Tick) routes(rows []TraceRow, of Asked) bool {
	for _, r := range rows {
		if r.Kind == "exo" {
			continue
		}
		for _, x := range append(append([]string{}, r.Consume...), r.Produce...) {
			if !of.Owns(x) {
				return true
			}
		}
	}
	return false
}

// putBack: the lines that make each of the asker's atoms what it must be.
func (t *Tick) putBack(before, now map[string]int, of Asked, want func(string) int) (lines []string) {
	all := map[string]bool{}
	for x := range before {
		all[x] = true
	}
	for x := range now {
		all[x] = true
	}
	for x := range all {
		if !of.Owns(x) {
			continue
		}
		if d := now[x] - want(x); d > 0 {
			lines = append(lines, fmt.Sprintf("-%s %d", x, d))
		} else if d < 0 {
			lines = append(lines, fmt.Sprintf("+%s %d", x, -d))
		}
	}
	sort.Strings(lines)
	return lines
}

// Kept is what the director holds of the asker's memory now: the atoms of.Owns and of.Keep, each with its count. nil:
// no director.
func (t *Tick) Kept(of Asked) map[string]int {
	if t.Dir == nil || t.D.Agents[t.Dir.Name] == nil {
		return nil
	}
	out := map[string]int{}
	for x, n := range t.directorCounts(t.D.Agents[t.Dir.Name]) {
		if n > 0 && of.Owns(x) && of.Keep(x) {
			out[x] = n
		}
	}
	return out
}

// atomForm: what an asker may put in, a predicate's name and its constants (name, or name(c1,...,cn)). Its owner check
// reads the name only, so a line that is no atom (an argument left open, empty or spaced) reached the director: taken as
// an atom of its own, or a line its host refuses, after which its state is unknown until the composition is loaded
// again (nina-live, rules-run-on step 3: a kept row that does not parse).
var atomForm = regexp.MustCompile(`^[a-z_][A-Za-z0-9_]*(\([A-Za-z0-9_.+-]+(,[A-Za-z0-9_.+-]+)*\))?$`)

// Restore puts a kept memory back into the director (a start that restores what an earlier run kept): it is put in as
// a question's put back is, by a beat, before the director is asked anything. Each atom must be the asker's and its
// memory. After it the director holds of the asker's memory exactly kept, or it is an error (its rules made something
// else of it: the state is then unknown, and no question is answered until the composition is loaded again).
func (t *Tick) Restore(kept map[string]int, of Asked) error {
	if t.Dir == nil || t.D.Agents[t.Dir.Name] == nil {
		return fmt.Errorf("%w: there is none", ErrDirectorFailed)
	}
	a := t.D.Agents[t.Dir.Name]
	now := t.Kept(of)
	all := map[string]bool{}
	for x, n := range kept {
		if !atomForm.MatchString(x) {
			return fmt.Errorf("%q is no atom", x)
		}
		if n < 0 || !of.Owns(x) || !of.Keep(x) {
			return fmt.Errorf("%s is no memory of the asker's", x)
		}
		all[x] = true
	}
	for x := range now {
		all[x] = true
	}
	var lines []string
	for x := range all {
		if d := kept[x] - now[x]; d > 0 {
			lines = append(lines, fmt.Sprintf("+%s %d", x, d))
		} else if d < 0 {
			lines = append(lines, fmt.Sprintf("-%s %d", x, -d))
		}
	}
	if len(lines) == 0 {
		return nil
	}
	sort.Strings(lines)
	rows, err := t.askBeat(a.Name, a, lines)
	if err == nil && t.routes(rows, of) {
		err = fmt.Errorf("%w: its restore routed", ErrDirectorFailed)
	}
	if err == nil {
		if got := t.Kept(of); !sameKept(got, kept) {
			err = fmt.Errorf("%w: restored %v, holds %v", ErrDirectorFailed, kept, got)
		}
	}
	if err != nil {
		t.broken = err.Error()
	}
	return err
}

func sameKept(a, b map[string]int) bool {
	n := 0
	for x, k := range a {
		if k == 0 {
			continue
		}
		if b[x] != k {
			return false
		}
		n++
	}
	for _, k := range b {
		if k != 0 {
			n--
		}
	}
	return n == 0
}
