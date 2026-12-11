package rt

// The tests' reference: the ground wire parsed in Go and metispy's
// canonical body built from it, as this package did before the runtime's
// own table (ABI 4) served both. It checks the runtime's program_key and
// event table against an independent reading of the same file. Formerly:
// the same file the runtime loads, read for what the harness needs beyond the
// live state — every event's consume/produce/persist and weight (the T
// reads' rules and cone, a waiting rule's maker) and the canonical body
// program_key hashes (grounding does not read the init, so a record's key
// at any checkpoint is this body plus the checkpoint's init).

import (
	"bufio"
	"crypto/sha256"
	"encoding"
	"encoding/hex"
	"fmt"
	"hash"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
)

// WireEvent is one E record.
type WireEvent struct {
	Stage, Post int // stage index; post: the link's target, -1 for a clause
	Weight      float64
	Name        string
	Consume     []Count // sorted by atom, as the wire writes them
	Produce     []Count
	Persist     []Count
}

// Kind is "link" or "clause".
func (e WireEvent) Kind() string {
	if e.Post >= 0 {
		return "link"
	}
	return "clause"
}

// Wire is a parsed ground.wire.
type Wire struct {
	Ports              map[string][]string // the B manifest: kind (in|out|guard|weight) -> names
	NStages, InitStage int
	Events             []WireEvent
	Init               []Count
	Steps              int
}

// interner keeps one copy of each name and atom a program reads. Without it
// every event's name and atoms are substrings of its scanned line, so each
// whole line stays alive (claudia's Pocket heap: 15.5 MB of wire lines); and
// a sidecar repeats a rule's doc, kind and stage for each of its events.

// ReadWire parses a ground.wire file.
func ReadWire(path string) (*Wire, error) { return readWire(path, interner{}) }

func readWire(path string, in interner) (*Wire, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	w := &Wire{}
	arena := &countArena{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 1<<20), 1<<26)
	n := 0
	for sc.Scan() {
		n++
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		bad := func(err error) error { return fmt.Errorf("%s:%d: %v", path, n, err) }
		tag, rest, _ := strings.Cut(line, " ")
		switch tag {
		case "N":
			if _, err := fmt.Sscan(rest, &w.NStages, &w.InitStage); err != nil {
				return nil, bad(err)
			}
		case "E":
			ev, err := parseE(rest, in, arena)
			if err != nil {
				return nil, bad(err)
			}
			w.Events = append(w.Events, ev)
		case "I":
			cs, err := pairs(strings.Fields(rest), in, nil)
			if err != nil {
				return nil, bad(err)
			}
			w.Init = cs
		case "S":
			if w.Steps, err = strconv.Atoi(strings.TrimSpace(rest)); err != nil {
				return nil, bad(err)
			}
		case "B":
			kind, name, _ := strings.Cut(rest, " ")
			if w.Ports == nil {
				w.Ports = map[string][]string{}
			}
			w.Ports[kind] = append(w.Ports[kind], in.of(strings.TrimSpace(name)))
		default:
			return nil, bad(fmt.Errorf("unknown record %q", tag))
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	// exactly as many events as read: append's growth leaves up to a quarter more (8 MB in the home's director)
	w.Events = append(make([]WireEvent, 0, len(w.Events)), w.Events...)
	return w, nil
}

// countChunk is how many counts one shared backing array holds: an event's
// consume, produce and persist lists are carved from it (three-index slices:
// an append to one copies it out, never into its neighbour), so 170 000
// events are a few hundred allocations, not half a million rounded up to
// their size classes.
const countChunk = 4096

type countArena struct{ buf []Count } // one wire's: never shared between readers

func (a *countArena) carve(n int) []Count {
	if a == nil || n > countChunk/4 {
		return make([]Count, 0, n)
	}
	if cap(a.buf)-len(a.buf) < n {
		a.buf = make([]Count, 0, countChunk)
	}
	l := len(a.buf)
	a.buf = a.buf[:l+n]
	return a.buf[l : l : l+n]
}

func pairs(f []string, in interner, a *countArena) ([]Count, error) {
	if len(f)%2 != 0 {
		return nil, fmt.Errorf("odd atom/count list %q", f)
	}
	out := a.carve(len(f) / 2)
	for i := 0; i < len(f); i += 2 {
		n, err := strconv.Atoi(f[i+1])
		if err != nil {
			return nil, err
		}
		out = append(out, Count{in.of(f[i]), n})
	}
	return out, nil
}

func parseE(rest string, in interner, a *countArena) (WireEvent, error) {
	secs := strings.Split(rest, " ; ")
	head := strings.Fields(secs[0])
	if len(head) != 4 {
		return WireEvent{}, fmt.Errorf("event head %q", secs[0])
	}
	var ev WireEvent
	var err error
	if ev.Stage, err = strconv.Atoi(head[0]); err != nil {
		return ev, err
	}
	if ev.Post, err = strconv.Atoi(head[1]); err != nil {
		return ev, err
	}
	if ev.Weight, err = strconv.ParseFloat(head[2], 64); err != nil {
		return ev, err
	}
	ev.Name = in.of(head[3])
	for _, s := range secs[1:] {
		f := strings.Fields(s)
		if len(f) == 0 {
			continue
		}
		var dst *[]Count
		switch f[0] {
		case "c":
			dst = &ev.Consume
		case "o":
			dst = &ev.Produce
		case "p":
			dst = &ev.Persist
		case "w":
			continue // the weight port: the runtime's
		default:
			return ev, fmt.Errorf("event section %q", f[0])
		}
		if *dst, err = pairs(f[1:], in, a); err != nil {
			return ev, err
		}
	}
	return ev, nil
}

func msetLine(cs []Count) string {
	var items []string
	for _, c := range cs {
		if c.N > 0 {
			items = append(items, fmt.Sprintf("%s:%d", c.Atom, c.N))
		}
	}
	if items == nil {
		return "-"
	}
	sort.Strings(items)
	return strings.Join(items, ",")
}

// CanonicalBody is metispy's canonical_bytes before its init-stage line:
// "metis-canonical 1", per stage (in order) its clause lines sorted
// bytewise, then the link lines sorted; weights %.17g.
func (w *Wire) CanonicalBody(stages []string) (string, error) {
	if len(stages) != w.NStages {
		return "", fmt.Errorf("canonical: %d stage names for %d stages", len(stages), w.NStages)
	}
	per := make([][]string, w.NStages)
	var links []string
	for _, e := range w.Events {
		body := fmt.Sprintf("%s ; %s ; %s ; w %s", msetLine(e.Consume), msetLine(e.Produce),
			msetLine(e.Persist), strconv.FormatFloat(e.Weight, 'g', 17, 64))
		if e.Post >= 0 {
			links = append(links, fmt.Sprintf("l %s %s ; %s", stages[e.Stage], stages[e.Post], body))
		} else {
			per[e.Stage] = append(per[e.Stage], "c "+body)
		}
	}
	lines := []string{"metis-canonical 1"}
	for i, s := range stages {
		lines = append(lines, "stage "+s)
		sort.Strings(per[i])
		lines = append(lines, per[i]...)
	}
	sort.Strings(links)
	lines = append(lines, links...)
	return strings.Join(lines, "\n") + "\n", nil
}

// ProgramKey is metispy's program_key of the program grounded at (counts,
// stage): the canonical body, then the init-stage and the init lines
// (count > 0), content-sorted bytewise.
func ProgramKey(body, stage string, counts map[string]int) string {
	return NewBodyHash(body).Key(stage, counts)
}

// BodyHash is a canonical body as program_key's prefix: the SHA-256 state
// after the body, about a hundred bytes where the body is tens of MB in a
// large composition (the home's director: 28 MB, kept for every surprise
// record's key, then copied twice by each).
type BodyHash struct{ state []byte }

// NewBodyHash hashes body once.
func NewBodyHash(body string) BodyHash {
	h := sha256.New()
	io.WriteString(h, body)
	st, err := h.(encoding.BinaryMarshaler).MarshalBinary()
	if err != nil {
		panic(err) // crypto/sha256's digest always marshals
	}
	return BodyHash{st}
}

// Key is ProgramKey(body, stage, counts) for the body b was made from.
func (b BodyHash) Key(stage string, counts map[string]int) string {
	h := sha256.New()
	if b.state != nil {
		if err := h.(encoding.BinaryUnmarshaler).UnmarshalBinary(b.state); err != nil {
			panic(err)
		}
	}
	keyTail(h, stage, counts)
	return hex.EncodeToString(h.Sum(nil))
}

// keyTail writes program_key's lines after the body: the init stage, then
// the init lines (count > 0) sorted bytewise.
func keyTail(h hash.Hash, stage string, counts map[string]int) {
	fmt.Fprintf(h, "init-stage %s\n", stage)
	var lines []string
	for a, n := range counts {
		if n > 0 {
			lines = append(lines, fmt.Sprintf("i %s:%d", a, n))
		}
	}
	sort.Strings(lines)
	for _, l := range lines {
		io.WriteString(h, l)
		io.WriteString(h, "\n")
	}
}

// BodyHash is the wire's canonical body as program_key's prefix
// (CanonicalBody, hashed and dropped).
func (w *Wire) BodyHash(stages []string) (BodyHash, error) {
	body, err := w.CanonicalBody(stages)
	if err != nil {
		return BodyHash{}, err
	}
	return NewBodyHash(body), nil
}

// Key is the program's key at its #init: the bundle key, when the wire
// and the sidecar are one build's.
func (w *Wire) Key(stages []string) (string, error) {
	body, err := w.CanonicalBody(stages)
	if err != nil {
		return "", err
	}
	init := map[string]int{}
	for _, c := range w.Init {
		init[c.Atom] = c.N
	}
	return ProgramKey(body, stages[w.InitStage], init), nil
}
