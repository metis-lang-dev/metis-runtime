package host

// Sem is a host's semantic world (metis-worlds libs/semantic-world/go, DESIGN.md §7), whatever its domain: every
// change to the world is an event (semworld.Event) given to Apply, the packages that declare beliefs:/levels: join
// its board and read its quantised ports, and a subject package names its subject and acts through it. A domain's
// own backend (a home's, in nina-home) embeds it and adds its families and devices (nina-split step 8b, 2026-12-22:
// the runtime knows no domain).

import (
	"log"
	"strings"
	"sync"
	"time"

	"github.com/metis-lang-dev/metis-runtime/internal/rt"
	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// Now is the world's clock: Unix seconds.
func Now() float64 { return float64(time.Now().UnixNano()) / 1e9 }

// Device is what carries a command to the devices: a domain's (a home's REST calls) or an embedding's own.
type Device interface {
	Do(kind, role, op string, value any) bool
}

// Sem is the semantic world W as a host reads and writes it.
//
// Every change it makes to the world is an event (semworld.Event) given to Apply: the
// beat's settle, a command's prediction, a package's conclusion. An embedding that keeps an event
// log (Nina) sets Apply to log the event and then apply it, so the log is the world's one writer
// and a replay rebuilds it; unset, the events are applied to W directly.
type Sem struct {
	W     SemWorld
	Now   func() float64
	Apply func(sw.Event) (sw.Out, error)

	// OwnClock: the runtime settles the world on its own clock (Settle), never a reader: Read reads the last
	// settle. The world's tick is then its own, independent of the members' periods and of the LLMs in the loop
	// (nina-live's redesign, step 3: the semantic world on its own tick)
	OwnClock bool

	mu     sync.Mutex
	joined map[string]bool
	beat   sw.Out // the last settle's outputs (its members' lines)
	gen    int    // the settles so far
	heard  []func(sw.Occurrence)
}

// NewSem is the host's view of world w.
func NewSem(w SemWorld) *Sem { return &Sem{W: w, Now: Now, joined: map[string]bool{}} }

// Put gives the world event ev: to Apply when the embedding writes the world, else to W.
func (h *Sem) Put(ev sw.Event) sw.Out {
	f := h.Apply
	if f == nil {
		f = h.W.Take
	}
	out, err := f(ev)
	if err != nil {
		log.Printf("[sem host] the world refused %s: %v", ev.Kind, err)
	}
	return out
}

// Settle is the world's boundary step: the board's ports quantised and counted, every member's lines.
func (h *Sem) Settle() sw.Out {
	out := h.Put(sw.Event{At: h.Now(), Kind: "settle"})
	h.mu.Lock()
	h.beat = out
	h.gen++
	h.mu.Unlock()
	if h.Apply != nil { // the embedding writes the world: it sees every settle's outputs, and says them (Heard)
		return out
	}
	h.Heard(out.Occurred)
	return out
}

// Heard hands what the world said happened to those that listen (OnOccurred). The world's own writer calls it
// for every settle: Settle itself when the host is that writer; the embedding (Apply set) for every settle it
// applies, its own and the providers' (Nina's log: World.OnOut).
func (h *Sem) Heard(occurred []sw.Occurrence) {
	h.mu.Lock()
	heard := append([]func(sw.Occurrence){}, h.heard...)
	h.mu.Unlock()
	for _, o := range occurred {
		for _, f := range heard {
			f(o)
		}
	}
}

// OnOccurred: what the world sees happen at a settle (a room vacated, cold; a device lost; someone else's change),
// each with its subject, handed to f as it is said (a subject package's host brings it to its rules).
func (h *Sem) OnOccurred(f func(sw.Occurrence)) {
	h.mu.Lock()
	h.heard = append(h.heard, f)
	h.mu.Unlock()
}

// Focus names MEMBER's subject to the world (metis-worlds DESIGN.md §11): SEL (nil: no subject, the matter is
// over), and for a set, what and to which value. The frame's ports follow it; the subject as the world resolved it.
func (h *Sem) Focus(member string, sel *sw.Selection, what, value string) *sw.Framed {
	out := h.Put(sw.Event{At: h.Now(), Kind: "focus", Member: member, Sel: sel, Var: what, Value: value})
	return out.Subject
}

// Act carries MEMBER's deed out on its subject: the orders for the devices that take it (each predicted at once,
// read back within the grace), and those left with why.
func (h *Sem) Act(member string, d sw.Deed, rule, ref string) ([]sw.Order, []sw.Left) {
	out := h.Put(sw.Event{At: h.Now(), Kind: "act", Member: member, Do: &d, Rule: rule, Ref: ref})
	return out.Orders, out.Left
}

// Gen is the number of settles so far (a reading is the same between two).
func (h *Sem) Gen() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.gen
}

// Refused takes back the command waiting on ID's VAR: its provider did not take it, so the variable is as it was
// before the command (the world's refused event).
func (h *Sem) Refused(id, variable string) {
	if id != "" && variable != "" {
		h.Put(sw.Event{At: h.Now(), Kind: "refused", ID: id, Var: variable})
	}
}

// Join enters a package's manifest (its beliefs:/levels:) on the world's board; a port the world does
// not offer fails it. A package that declares neither is not entered.
func (h *Sem) Join(pkg, manifest string) error {
	m, err := sw.ReadManifest(manifest, pkg)
	if err != nil {
		return err
	}
	if len(m.Beliefs) == 0 && len(m.Levels) == 0 {
		return nil
	}
	h.W.World().Lock()
	defer h.W.World().Unlock()
	already := false
	for _, n := range h.W.Board().Members() {
		already = already || n == pkg
	}
	// a member the embedding joined already (its world rebuilt from its log, the members joined at
	// genesis) is not joined again: a second Join would reset what it has seen, and the replay
	// would not reach the live board
	if !already {
		if err := h.W.Board().Join(m); err != nil {
			return err
		}
	}
	h.mu.Lock()
	h.joined[pkg] = true
	h.mu.Unlock()
	return nil
}

// LevelLines are the do-lines the last beat's settle brought for pkg's level atoms (none for a
// package that declares no levels). Reading the board changes it, so the lines come from the
// settle's outputs, never from Board.Lines here.
func (h *Sem) LevelLines(pkg string) []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.joined[pkg] {
		return nil
	}
	return h.beat.Lines[pkg]
}

// LevelAtoms are pkg's level atoms now (semworld Board.LevelAtoms): the host corrects them against the
// program's counts with its other readings (none for a package that declares no levels).
func (h *Sem) LevelAtoms(pkg string) map[string]bool {
	h.mu.Lock()
	j := h.joined[pkg]
	h.mu.Unlock()
	if !j {
		return nil
	}
	h.W.World().Lock()
	defer h.W.World().Unlock()
	return h.W.Board().LevelAtoms(pkg)
}

// Weights are the world's ports as the runtime's weight functions (bound to the wire's weight ports).
func (h *Sem) Weights() map[string]rt.WeightFunc {
	out := map[string]rt.WeightFunc{}
	for _, p := range h.W.Board().Ports() {
		f := h.W.Board().Weight(p)
		out[p] = func(args []string, c rt.Counts) float64 { return f(args, c) }
	}
	return out
}

// Conclude writes a package's conclusion (an advise_* outcome) into the world: the member's own entry,
// never fused into a sensed belief.
func (h *Sem) Conclude(pkg, atom string, on bool, rule string) {
	h.Put(sw.Event{At: h.Now(), Kind: "conclude", Member: pkg, Fact: atom, On: on, Rule: rule})
}

// concluded are the conclusion preds: advice the rules give unasked.
func concluded(pred string) bool { return strings.HasPrefix(pred, "advise_") }

// Readers are the board's members that read PORT (their manifests' beliefs and levels).
func (h *Sem) Readers(port string) []string {
	h.W.World().Lock()
	defer h.W.World().Unlock()
	var out []string
	for _, m := range h.W.Board().Members() {
		for _, p := range h.W.Board().In(m) {
			if p == port {
				out = append(out, m)
			}
		}
	}
	return out
}
