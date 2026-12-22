package metishome

import (
	"reflect"
	"slices"
	"testing"

	"github.com/metis-lang-dev/metis-runtime/internal/host"
	"github.com/metis-lang-dev/metis-runtime/pkg/dagent"
	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// stubSem is a semantic world of its own (no domain's): one port, the events it was given.
type stubSem struct {
	w      *sw.World
	b      *sw.Board
	events []string
	said   []sw.Occurrence
}

func newStubSem() *stubSem {
	w := sw.New()
	b := sw.NewBoard(w)
	b.Offer(&sw.Port{Name: "warm", Keys: func() [][]string { return [][]string{{"r1"}} },
		P: func([]string) (float64, bool) { return 0.25, true }})
	return &stubSem{w: w, b: b}
}

func (s *stubSem) Take(ev sw.Event) (sw.Out, error) {
	s.events = append(s.events, ev.Kind)
	if ev.Kind == "settle" {
		return sw.Out{Occurred: s.said}, nil
	}
	return sw.Out{}, nil
}
func (s *stubSem) Hash() string     { return "" }
func (s *stubSem) World() *sw.World { return s.w }
func (s *stubSem) Board() *sw.Board { return s.b }

// stubWorld is a world that is no domain's: its beats, whether it is composed, its semantic world.
type stubWorld struct {
	beats    int
	composed bool
	sem      *host.Sem
}

func (w *stubWorld) Backend() string     { return "stub" }
func (w *stubWorld) NextBeat()           { w.beats++ }
func (w *stubWorld) SetComposed(on bool) { w.composed = on }
func (w *stubWorld) Sem() *host.Sem      { return w.sem }

// withKind registers K for the test and the kind before it again after.
func withKind(t *testing.T, k host.WorldKind) {
	prev := host.Kind()
	host.RegisterWorld(k)
	t.Cleanup(func() { host.RegisterWorld(prev) })
}

// The composition host drives whatever world a domain registers, knowing none (nina-split step 8b): a beat is the
// world's next beat, its backend is the world's, its own clock settles the world's semantic world, what that world
// says happened reaches those that listen, and the packages' weights are its ports. CONTROL: with no world
// registered, the beats run and nothing is settled.
func TestTheHostDrivesAWorldItDoesNotKnow(t *testing.T) {
	ss := newStubSem()
	ss.said = []sw.Occurrence{{What: "cold"}}
	world := &stubWorld{sem: host.NewSem(ss)}
	opened := 0
	withKind(t, host.WorldKind{Name: "stub", Open: func(*host.Shared) (host.World, error) { opened++; return world, nil }})

	s := stubService(t)
	var heard []string
	world.sem.OnOccurred(func(o sw.Occurrence) { heard = append(heard, o.What) })
	s.Beat()
	s.Beat()
	if world.beats != 2 {
		t.Errorf("two beats: the world beat %d times", world.beats)
	}
	if b := s.Backend(); b != "stub" {
		t.Errorf("backend %q, want the world's", b)
	}
	if !s.Settle() || len(ss.events) != 1 || ss.events[0] != "settle" {
		t.Errorf("its own clock: settled %v, want one settle", ss.events)
	}
	if len(heard) != 1 || heard[0] != "cold" {
		t.Errorf("heard %v, want the world's cold", heard)
	}
	x := &hosted{name: "p", env: &host.MemEnv{Shared: s.proc.Shared()}}
	ws := x.Weights()
	if _, ok := ws["warm"]; !ok {
		t.Errorf("weights %v, want the world's port warm", keys(ws))
	} else if w := ws["warm"]([]string{"r1"}, nil); w != 0.25 {
		t.Errorf("warm(r1) weighs %v, want the world's 0.25", w)
	}
	if opened != 1 {
		t.Errorf("the world was opened %d times, want once for the process", opened)
	}

	// CONTROL: no world
	host.RegisterWorld(host.WorldKind{})
	n := stubService(t)
	n.Beat()
	if n.Settle() {
		t.Error("CONTROL: with no world, Settle settled something")
	}
	if b := n.Backend(); b != "none" {
		t.Errorf("CONTROL: with no world, backend %q, want none", b)
	}
	if _, ok := (&hosted{name: "p", env: &host.MemEnv{Shared: n.proc.Shared()}}).Weights()["mode"]; !ok {
		t.Error("CONTROL: with no world, the weights are not the flat ones")
	}
}

// stubService is a service over no package (an empty process): the world's part of it alone.
func stubService(t *testing.T) *Service {
	p := &dagent.Process{Root: t.TempDir()}
	srv, err := p.Build(0, "live")
	if err != nil {
		t.Fatalf("an empty process: %v", err)
	}
	return &Service{proc: p, srv: srv}
}

func keys[V any](m map[string]V) []string {
	var out []string
	for k := range m {
		out = append(out, k)
	}
	return out
}

// A domain's world names its packages, and the host serves them when the embedding names none (nina-split step 8b: a
// product that leaves the package set to its domain). CONTROL: a world that names none serves none, and named
// packages win over the world's.
func TestTheHostServesTheDomainsPackagesByDefault(t *testing.T) {
	root, metisc := fixtureRoot(t, nil)
	withWidgetHost(t)
	tools := func(o Options) []string {
		t.Helper()
		o.Root, o.Metisc, o.Records = root, metisc, "off"
		s, err := Open(o)
		if err != nil {
			return []string{"error: " + err.Error()}
		}
		var out []string
		for _, tl := range s.Tools() {
			out = append(out, tl.Function.Name)
		}
		return out
	}
	withKind(t, host.WorldKind{Name: "stub", Packages: []string{fixturePackage}})
	if got := DomainPackages(); !reflect.DeepEqual(got, []string{fixturePackage}) {
		t.Errorf("the domain's packages %v, want the world's", got)
	}
	if got := tools(Options{}); !reflect.DeepEqual(got, []string{"home_" + fixturePackage}) {
		t.Errorf("no packages named: the tools %v, want the world's widget", got)
	}

	// CONTROL: the embedding's packages win; a world with none serves none
	if got := tools(Options{Packages: []string{fixtureDirector}}); slices.Contains(got, "home_"+fixturePackage) {
		t.Errorf("CONTROL: the director named: the tools %v hold the world's widget", got)
	}
	withKind(t, host.WorldKind{})
	if got := DomainPackages(); len(got) != 0 {
		t.Errorf("CONTROL: no world, the domain's packages %v", got)
	}
	if got := tools(Options{}); slices.Contains(got, "home_"+fixturePackage) {
		t.Errorf("CONTROL: no world, the tools %v hold the widget", got)
	}
}
