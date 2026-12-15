package metishome

// A subject package (metis-worlds libs/semantic-world/go DESIGN.md §11; nina-narratives methodology/HOME-MODEL.md
// §5): its rules name no device, no room, no floor. The home is the semantic world's, as its providers told it
// (the `discovered` event); a matter is about one subject the world resolves (a device, a room, a floor, the home),
// and the rules read the world's frame of it over closed vocabularies. Its host is this file's, for every package
// with a subject.yaml beside its program:
//
//   - a call's target is a selection, its value the payload: Take names the subject to the world before the tick,
//     so the frame's lines and the command reach the rules in one beat; one matter at a time, a second waits;
//   - a fired rule of the spec's deeds is a deed on the subject: the world says which devices take it (its orders,
//     each predicted and read back) and which it left, with why; each order goes to its provider (the Carrier); an
//     order not carried is the arrival failed(ACT) at the next tick;
//   - what the world sees happen (a room vacated or cold, a device lost, someone else's change) is a matter too: its
//     subject named, occurred(WHAT) asserted, when the package takes it (the spec's occurrences);
//   - the matter is over when none of its arrivals is left: the subject is taken off (no frame).
//
// What the deed left, and the orders no provider took, are said with the call's outcome ("Left: …", "Not reached:
// …"); a deed none of whose orders was carried is the call's failure (the rules tell it again: failed(A)).

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"

	"github.com/metis-lang-dev/metis-runtime/internal/host"
	semhome "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/home"
)

// Carrier carries one of the world's orders to its provider (a plugin's nina_home_do, Home Assistant's action):
// the order as the world gave it (its entity, its source, the act, and for a set what and the value). An error:
// the provider was not reached, or refused it.
type Carrier interface {
	Carry(o semhome.Order) error
}

// CarrierFunc is a Carrier of one function.
type CarrierFunc func(semhome.Order) error

func (f CarrierFunc) Carry(o semhome.Order) error { return f(o) }

// SubjectSpec is a subject package's subject.yaml.
type SubjectSpec struct {
	// Deeds: the rule that fires → its deed on the subject. A deed with no act takes the rule's first argument
	// (go(A)); a rule with no argument and no act only marks or unmarks.
	Deeds map[string]semhome.Deed `yaml:"deeds"`
	// Arrivals: the predicates a matter brings (cmd, occurred, failed): while one is in the program, the subject
	// stays.
	Arrivals []string `yaml:"arrivals"`
	// Occurrences: what the world sees happen that the package takes (its home_event type).
	Occurrences []string `yaml:"occurrences"`
	// Outcomes: the outcome predicates, narrated and then retracted.
	Outcomes []string `yaml:"outcomes"`
}

// ReadSubject reads DIR/subject.yaml; ok false when the package has none (it is no subject package).
func ReadSubject(dir string) (SubjectSpec, bool, error) {
	var s SubjectSpec
	b, err := os.ReadFile(filepath.Join(dir, "subject.yaml"))
	if os.IsNotExist(err) {
		return s, false, nil
	}
	if err != nil {
		return s, false, err
	}
	if err := yaml.Unmarshal(b, &s); err != nil {
		return s, false, fmt.Errorf("%s: %w", filepath.Join(dir, "subject.yaml"), err)
	}
	if len(s.Deeds) == 0 || len(s.Arrivals) == 0 {
		return s, false, fmt.Errorf("%s: deeds and arrivals are needed", filepath.Join(dir, "subject.yaml"))
	}
	return s, true, nil
}

// subject is a subject package's state, kept across its hosts (a reload makes a new host on the same state).
type subject struct {
	name  string
	spec  SubjectSpec
	carry Carrier

	mu    sync.Mutex
	sem   *host.HomeSem
	open  *matter
	heard []semhome.Occurrence // said by the world, waiting for their matter
	lines []string             // the next tick's own arrivals (failed(A))
	said  map[string]deedSaid  // a call's id → what its deed did not do, until its outcome is told
}

// deedSaid: what a call's deed left, and the orders its providers did not take.
type deedSaid struct {
	text    string
	carried int
	failed  int
}

type matter struct {
	id       string // the call's ("" an occurrence)
	asserted bool   // its arrival is in the program
	left     []semhome.Left
}

func newSubject(name string, spec SubjectSpec, carry Carrier) *subject {
	return &subject{name: name, spec: spec, carry: carry, said: map[string]deedSaid{}}
}

// bind: the world, once it is known (the first tick or take); it says what happens from then on.
func (s *subject) bind(sem *host.HomeSem) {
	if s.sem != nil || sem == nil {
		return
	}
	s.sem = sem
	sem.OnOccurred(func(o semhome.Occurrence) {
		s.mu.Lock()
		defer s.mu.Unlock()
		if slices.Contains(s.spec.Occurrences, o.What) {
			s.heard = append(s.heard, o)
		}
	})
}

// SelectionOf: a call's slots as the world's selection (device, room, floor, home, kind, except), and what a set sets
// to which value: as the card reads them. Her host resolves it to its devices (semhome Home.Resolve) to ask her rules
// once for each kind among them.
func SelectionOf(p map[string]any) (*semhome.Selection, string, string) { return selection(p) }

// selection: a call's slots as the world's selection, and what a set sets to which value.
func selection(p map[string]any) (*semhome.Selection, string, string) {
	str := func(k string) string {
		v, ok := p[k]
		if !ok || v == nil {
			return ""
		}
		return strings.TrimSpace(fmt.Sprint(v))
	}
	sel := &semhome.Selection{Device: str("device"), Room: str("room"), Floor: str("floor"), Kind: str("kind")}
	switch v := p["home"].(type) {
	case bool:
		sel.Home = v
	case string:
		sel.Home = v == "yes" || v == "true"
	}
	switch v := p["except"].(type) {
	case []any:
		for _, x := range v {
			sel.Except = append(sel.Except, fmt.Sprint(x))
		}
	case string:
		for _, x := range strings.Split(v, ",") {
			if x = strings.TrimSpace(x); x != "" {
				sel.Except = append(sel.Except, x)
			}
		}
	}
	if sel.Device == "" && sel.Room == "" && sel.Floor == "" && !sel.Home {
		sel.Home = sel.Kind != "" // "all the lights": the home's of that kind; nothing named: no subject
	}
	return sel, str("what"), str("value")
}

// Take: a call's command, before the tick that asserts it. Another matter open: it waits.
func (s *subject) Take(id, atom string, payload map[string]any) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sem == nil { // no semantic world: the command goes in alone (its rules see no frame)
		return true
	}
	if s.open != nil {
		return false
	}
	sel, what, value := selection(payload)
	s.sem.Focus(s.name, sel, what, value)
	s.open = &matter{id: id}
	return true
}

// arriving: an arrival of the matter is still in the program.
func (s *subject) arriving(counts map[string]int) bool {
	for a, n := range counts {
		if n > 0 && slices.Contains(s.spec.Arrivals, predOf(a)) {
			return true
		}
	}
	return false
}

func predOf(atom string) string { p, _, _ := strings.Cut(atom, "("); return p }

// Tick: the matter's end, the next occurrence's matter, and the arrivals a carrier's failure brought.
func (s *subject) Tick(counts map[string]int) []string {
	s.mu.Lock()
	sem := s.sem
	s.mu.Unlock()
	if sem == nil {
		return nil
	}
	if !sem.OwnClock { // a reader settles the world, as the home's own hosts do (its occurrences come then)
		sem.Settle()
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	out := s.lines
	s.lines = nil
	if m := s.open; m != nil {
		switch {
		case !m.asserted || len(out) > 0:
			m.asserted = true // its arrival goes in this tick (the command after the host's lines, or a failure)
		case !s.arriving(counts):
			s.sem.Focus(s.name, nil, "", "") // over: no subject
			s.open = nil
		}
	}
	if s.open == nil && len(s.heard) > 0 {
		o := s.heard[0]
		s.heard = s.heard[1:]
		sel := o.Subject
		s.sem.Focus(s.name, &sel, "", "")
		s.open = &matter{asserted: true}
		out = append(out, "+occurred("+o.What+")")
	}
	return out
}

// OnEvent: a deed's rule fired: the deed on the subject, each order to its provider.
func (s *subject) OnEvent(name string, args []string, payload map[string]any) {
	base, _, _ := strings.Cut(name, "[")
	s.mu.Lock()
	d, ok := s.spec.Deeds[base]
	sem, m := s.sem, s.open
	s.mu.Unlock()
	if !ok || sem == nil {
		return
	}
	if d.Act == "" && d.Only == "" && d.Unmark == "" && len(args) > 0 { // go(A): the wish's own act
		d.Act = args[0]
	}
	ref := ""
	if m != nil {
		ref = m.id
	}
	orders, left := sem.Act(s.name, d, base, ref)
	var failed, unreached []string
	for _, o := range orders {
		if s.carry == nil || s.carry.Carry(o) != nil {
			sem.Refused(o.ID, o.Var) // not carried: the world's prediction taken back
			failed = append(failed, o.Act)
			unreached = append(unreached, strings.ReplaceAll(o.Handle, "_", " "))
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, a := range failed {
		if line := "+failed(" + a + ")"; !slices.Contains(s.lines, line) {
			s.lines = append(s.lines, line)
		}
	}
	if m != nil && m.id != "" {
		m.left = append(m.left, left...)
		d := s.said[m.id]
		d.carried += len(orders) - len(unreached)
		d.failed += len(unreached)
		var parts []string
		if len(unreached) > 0 {
			parts = append(parts, "Not reached: "+strings.Join(unreached, ", ")+". The provider did not take it.")
		}
		if len(m.left) > 0 {
			parts = append(parts, leftText(m.left))
		}
		d.text = strings.Join(parts, " ")
		s.said[m.id] = d
	}
}

// leftText: what a deed left, as the outcome says it ("left: the hall lamp (already so)").
func leftText(left []semhome.Left) string {
	why := map[string]string{"already": "already so", "cannot": "cannot", "unreachable": "not answering", "unfit": "out of its range"}
	by := map[string][]string{}
	for _, l := range left {
		w := why[l.Why]
		if w == "" {
			w = l.Why
		}
		by[w] = append(by[w], strings.ReplaceAll(l.Handle, "_", " "))
	}
	keys := make([]string, 0, len(by))
	for k := range by {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var parts []string
	for _, k := range keys {
		parts = append(parts, strings.Join(by[k], ", ")+" ("+k+")")
	}
	return "Left: " + strings.Join(parts, "; ") + "."
}

// told: what the call's deed did not do, once (the outcome says it); none: no order of it was carried.
func (s *subject) told(id string) (text string, none bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.said[id]
	delete(s.said, id)
	return d.text, d.failed > 0 && d.carried == 0
}

// Occurred: what the world said happened at a settle the embedding applied (with Options.Apply the embedding is
// the world's writer: it hands each settle's Out.Occurred here, its own settles and its providers'). A subject
// package that takes an occurrence brings it to its rules.
func (s *Service) Occurred(occurred []semhome.Occurrence) {
	if len(occurred) == 0 {
		return
	}
	if w, err := s.proc.Shared().Home(); err == nil {
		if sem, ok := w.Back.(*host.HomeSem); ok {
			sem.Heard(occurred)
		}
	}
}

// subjectHost is a subject's Host for its package (hosts.go hosted wraps it).
type subjectHost struct{ *subject }

func (h subjectHost) OnEvent(name string, args []string, payload map[string]any) {
	h.subject.OnEvent(name, args, payload)
}

// subjects reads the subject packages among PACKAGES (a subject.yaml beside the program) and registers their host.
func (s *Service) subjects(packages []string) error {
	hs := map[string]HostSpec{}
	for _, n := range packages {
		spec, ok, err := ReadSubject(filepath.Join(s.o.Root, "domains", n))
		if err != nil {
			return err
		}
		if !ok {
			continue
		}
		if _, own := s.o.Hosts[n]; own {
			return fmt.Errorf("%s: a subject package and a host of the embedding's both", n)
		}
		sub := newSubject(n, spec, s.o.Carrier)
		if s.subject == nil {
			s.subject = map[string]*subject{}
		}
		s.subject[n] = sub
		hs[n] = HostSpec{New: func() Host { return subjectHost{sub} }, Outcomes: spec.Outcomes}
	}
	register(hs)
	return nil
}
