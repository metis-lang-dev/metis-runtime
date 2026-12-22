package metishome

import (
	"encoding/json"
	"fmt"
	"sort"

	"github.com/metis-lang-dev/metis-runtime/internal/host"
	"github.com/metis-lang-dev/metis-runtime/internal/rt"
	"github.com/metis-lang-dev/metis-runtime/pkg/dagent"
)

// Host is a package's Go host supplied by the agent that serves it (nina-live's own domains: the
// timers, ...), beside the home's: the world a package's rules read and act on. The rules' program
// is the package's (Root/domains/<name>/), its card the package's intent.yaml.
type Host interface {
	// Tick is one beat: the world's lines for the rules ("+atom", "-atom"), the counts the
	// program's atoms now.
	Tick(counts map[string]int) []string
	// OnEvent is a fired event (its name and ground args); payload is the call's arguments the
	// command's atom did not carry (the mapper's dropped ones), with the event that consumed the
	// command, nil for any other event.
	OnEvent(name string, args []string, payload map[string]any)
}

// Concluder is a Host that reads what the fired rule concluded, in place of OnEvent: effects are the atoms it put
// down, ground, the rule's own constants among them ("engage(jazz,liked)"), so no host has to know a rule by name.
type Concluder interface {
	OnConcluded(name string, effects []string, payload map[string]any)
}

// Namer is a Host whose handles are named as it runs: a line's {T} is Name(T) when ok.
type Namer interface {
	Name(handle string) (string, bool)
}

// HostSpec registers a package's Host.
type HostSpec struct {
	New      func() Host
	Outcomes []string // the outcome atoms (done, refused, ...) the agent narrates, then retracts
}

// hosted adapts a Host to the runtime's: a hosted day of its own, no script, no sensor face.
type hosted struct {
	h    Host
	name string
	env  *host.MemEnv
	beat int
	due  []host.Due
}

func (x *hosted) Tick(counts map[string]int) ([]string, bool) {
	x.bind()
	x.beat++
	lines := x.h.Tick(counts)
	if lines == nil {
		lines = []string{}
	}
	return append(lines, x.levels(counts)...), false
}

// Weights: the semantic world's ports priced for the package's beliefs (its manifest's beliefs: the home's mode
// and mood), as the home's own hosts price theirs; without the semantic world, every port flat.
func (x *hosted) Weights() map[string]rt.WeightFunc {
	if sem := x.sem(); sem != nil {
		return sem.Weights()
	}
	flat := map[string]rt.WeightFunc{}
	for _, p := range []string{"mode", "mood"} {
		flat[p] = func([]string, rt.Counts) float64 { return 1 }
	}
	return flat
}

// levels: the package's world levels (its manifest's levels: the home's mode and mood, nina-live's redesign
// step 3), corrected against the program's counts as the home's own hosts correct theirs, so an agent's own host
// needs to know nothing of the board.
func (x *hosted) levels(counts map[string]int) []string {
	sem := x.sem()
	if sem == nil {
		return nil
	}
	la := sem.LevelAtoms(x.name)
	atoms := make([]string, 0, len(la))
	for a := range la {
		atoms = append(atoms, a)
	}
	sort.Strings(atoms)
	var out []string
	for _, a := range atoms {
		have := counts[a]
		if la[a] && have == 0 {
			out = append(out, "+"+a)
		} else if !la[a] && have > 0 {
			out = append(out, fmt.Sprintf("-%s %d", a, have))
		}
	}
	return out
}

// bind gives a host that reads the semantic world its world (a subject package's).
func (x *hosted) bind() {
	b, ok := x.h.(interface{ bind(*host.Sem) })
	if !ok {
		return
	}
	if sem := x.sem(); sem != nil {
		b.bind(sem)
	}
}

// sem is the process's semantic world (nil: no world, or one not read through the semantic world).
func (x *hosted) sem() *host.Sem {
	if x.env == nil || x.env.Shared == nil {
		return nil
	}
	return semOf(x.env.Shared)
}

// semOf is SH's world's semantic world (nil: none).
func semOf(sh *host.Shared) *host.Sem {
	w, err := sh.World()
	if err != nil || w == nil {
		return nil
	}
	return w.Sem()
}

// Take: a host that takes a call's command before its tick (a subject package's: dagent.Taker); any other takes
// every command as it comes.
func (x *hosted) Take(id, atom string, payload map[string]any) bool {
	t, ok := x.h.(interface {
		Take(id, atom string, payload map[string]any) bool
	})
	if !ok {
		return true
	}
	x.bind()
	return t.Take(id, atom, payload)
}

func (x *hosted) OnEvent(name string, args []string) { x.h.OnEvent(name, args, nil) }
func (x *hosted) OnPayload(name string, args []string, payload map[string]any) {
	x.h.OnEvent(name, args, payload)
}

// OnConcluded: every fired event comes here (dagent.Concluder); a Host that reads no conclusion gets its OnEvent.
func (x *hosted) OnConcluded(name string, args, effects []string, payload map[string]any) {
	if c, ok := x.h.(Concluder); ok {
		c.OnConcluded(name, effects, payload)
		return
	}
	x.h.OnEvent(name, args, payload)
}
func (x *hosted) Observe(map[string]int) map[string]int { return nil }

// Pending: the agent's host has input for its next tick (a world's events: nina-live's cognition host, the
// redesign's W4), so a member that wakes on change beats then (spec/15 §8.5 rule 1, the dagent's Pender).
func (x *hosted) Pending() bool {
	if p, ok := x.h.(interface{ Pending() bool }); ok {
		return p.Pending()
	}
	return false
}
func (x *hosted) Snapshot() (json.RawMessage, error) { return json.RawMessage(`{}`), nil }
func (x *hosted) Restore(json.RawMessage) error      { return nil }
func (x *hosted) Beat() int                          { return x.beat }
func (x *hosted) Due() []host.Due                    { return append([]host.Due(nil), x.due...) }
func (x *hosted) SetDue(d []host.Due)                { x.due = append([]host.Due(nil), d...) }
func (x *hosted) Replay()                            {}
func (x *hosted) Name(handle string) (string, bool) {
	if n, ok := x.h.(Namer); ok {
		return n.Name(handle)
	}
	return "", false
}

// Members: a Host that tells the members of its program's open types (dagent.Peopled).
func (x *hosted) Members(coming int) [][2]string {
	if p, ok := x.h.(dagent.Peopled); ok {
		return p.Members(coming)
	}
	return nil
}

// Find: a Host that knows its members by what a person calls them (dagent.Finder).
func (x *hosted) Find(kind, said string) (string, bool) {
	if f, ok := x.h.(dagent.Finder); ok {
		return f.Find(kind, said)
	}
	return "", false
}

var (
	_ dagent.Peopled   = (*hosted)(nil)
	_ dagent.Finder    = (*hosted)(nil)
	_ dagent.Inner     = (*hosted)(nil)
	_ dagent.Payloaded = (*hosted)(nil)
	_ dagent.Namer     = (*hosted)(nil)
	_ dagent.Pender    = (*hosted)(nil)
	_ dagent.Taker     = (*hosted)(nil)
	_ rt.Weighted      = (*hosted)(nil)
)

// register puts the agent's hosts in the process's registry (by package name; a later Open's
// spec for the same name replaces it).
func register(hs map[string]HostSpec) {
	for name, spec := range hs {
		spec := spec
		dagent.Hosts[name] = dagent.HostEntry{
			New:    func(env *host.MemEnv) rt.Host { return &hosted{h: spec.New(), name: name, env: env} },
			Tables: &host.Tables{Outcomes: spec.Outcomes}, OwnDay: true,
		}
	}
}
