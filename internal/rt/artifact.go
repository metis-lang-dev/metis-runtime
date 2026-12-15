package rt

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// SidecarFormat is the sidecar this package reads (metispy
// metis/kernel/artifact.py).
const SidecarFormat = "metis-sidecar/1"

// SidecarEvent is one wire event's entry in sidecar.json, keyed by its
// wire index.
type SidecarEvent struct {
	I      int    `json:"i"`
	Canon  int    `json:"canon"` // its index in the normative sampler's order
	Name   string `json:"name"`
	Rule   string `json:"rule"`
	Kind   string `json:"kind"`
	Stage  string `json:"stage"`
	Line   string `json:"line"` // the rule's %% doc in words
	Target string `json:"target,omitempty"`
}

// Meta is a sidecar without its per-event table.
type Meta struct {
	Format     string          `json:"format"`
	Catalog    string          `json:"catalog"`
	Key        string          `json:"key"`
	Extensions []string        `json:"extensions"`
	Init       map[string]int  `json:"init"`
	Steps      int             `json:"steps"`
	Stages     []string        `json:"stages"`
	Cards      json.RawMessage `json:"cards"`
	Queries    []string        `json:"queries"`
	Script     json.RawMessage `json:"script"`
	IR         *string         `json:"ir"`
	// RuleDocs are a rule program's, in the wire's order (metis-lang spec/21): they stand in the events' place.
	RuleDocs []EventDoc `json:"rules"`
	// InitText is init as the sidecar writes it: its order is the counts' order at the start, which Init has lost.
	InitText json.RawMessage `json:"-"`
}

// Sidecar is what the harness needs beyond the wire (docs/RUNTIME-BINDING.md §2), read whole (ReadSidecar).
type Sidecar struct {
	Meta
	Events []SidecarEvent `json:"events"`
}

// EventDoc is what the sidecar says of an event and the wire does not: its rule, kind, stage name, the rule's
// %% doc and its target. Events of one rule in one stage share one.
type EventDoc struct {
	Rule   string `json:"name"`
	Kind   string `json:"kind"`
	Stage  string `json:"stage"`
	Line   string `json:"line"`
	Target string `json:"target"`
}

// Program is a loaded artifact: the live handle on its ground.wire and the sidecar beside it. The runtime holds the
// program's only event table (EventAt, Defs, Init, Ports, ProgramKey); the Program keeps the sidecar's header and,
// per event, an index into its distinct docs.
type Program struct {
	*Runtime
	Meta
	Dir   string // the version directory the artifact was read from
	Tools []Tool // its tools.json: the REPL API's declarations
	doc   []uint32
	docs  []EventDoc
	of    map[string]int // a rule program's: rule → its place in docs
}

// interner keeps one copy of each name a sidecar repeats (a rule's doc, kind and stage for each of its events).
type interner map[string]string

func (in interner) of(s string) string {
	if c, ok := in[s]; ok {
		return c
	}
	c := strings.Clone(s)
	in[c] = c
	return c
}

// ReadSidecar parses an artifact directory's sidecar.json whole.
func ReadSidecar(dir string) (Sidecar, error) {
	var s Sidecar
	in := interner{}
	m, err := streamSidecar(dir, func(e SidecarEvent) error {
		if e.I != len(s.Events) {
			return fmt.Errorf("events[%d] is i=%d", len(s.Events), e.I)
		}
		e.Rule, e.Kind, e.Stage, e.Line, e.Target = in.of(e.Rule), in.of(e.Kind), in.of(e.Stage), in.of(e.Line),
			in.of(e.Target)
		s.Events = append(s.Events, e)
		return nil
	})
	s.Meta = m
	s.Events = append(make([]SidecarEvent, 0, len(s.Events)), s.Events...)
	return s, err
}

// streamSidecar reads sidecar.json's header into a Meta and hands each event to fn as it is decoded: a sidecar of
// tens of MB is never held whole, as text or as a table.
func streamSidecar(dir string, fn func(SidecarEvent) error) (Meta, error) {
	var m Meta
	path := filepath.Join(dir, "sidecar.json")
	f, err := os.Open(path)
	if err != nil {
		return m, err
	}
	defer f.Close()
	fail := func(err error) (Meta, error) { return m, fmt.Errorf("%s: %w", path, err) }
	d := json.NewDecoder(f)
	if err := delim(d, '{'); err != nil {
		return fail(err)
	}
	head := map[string]json.RawMessage{}
	for d.More() {
		t, err := d.Token()
		if err != nil {
			return fail(err)
		}
		key, _ := t.(string)
		if key != "events" {
			var raw json.RawMessage
			if err := d.Decode(&raw); err != nil {
				return fail(err)
			}
			head[key] = raw
			continue
		}
		if err := delim(d, '['); err != nil {
			return fail(err)
		}
		for d.More() {
			var e SidecarEvent
			if err := d.Decode(&e); err != nil {
				return fail(err)
			}
			if err := fn(e); err != nil {
				return fail(err)
			}
		}
		if err := delim(d, ']'); err != nil {
			return fail(err)
		}
	}
	b, err := json.Marshal(head)
	if err != nil {
		return fail(err)
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return fail(err)
	}
	m.InitText = head["init"]
	if m.Format != SidecarFormat {
		return fail(fmt.Errorf("format %q, want %q", m.Format, SidecarFormat))
	}
	return m, nil
}

func delim(d *json.Decoder, want json.Delim) error {
	t, err := d.Token()
	if err == io.EOF {
		return io.ErrUnexpectedEOF
	}
	if err != nil {
		return err
	}
	if t != want {
		return fmt.Errorf("%v where %v was expected", t, want)
	}
	return nil
}

// sidecarIndex is a sidecar read for a Program: the canon order the runtime loads with, and each event's doc as an
// index into the distinct ones.
type sidecarIndex struct {
	Meta
	canon []int
	doc   []uint32
	docs  []EventDoc
}

func readIndex(dir string) (sidecarIndex, error) {
	var x sidecarIndex
	seen := map[EventDoc]uint32{}
	m, err := streamSidecar(dir, func(e SidecarEvent) error {
		if e.I != len(x.canon) {
			return fmt.Errorf("events[%d] is i=%d", len(x.canon), e.I)
		}
		x.canon = append(x.canon, e.Canon)
		k := EventDoc{e.Rule, e.Kind, e.Stage, e.Line, e.Target}
		id, ok := seen[k]
		if !ok {
			id = uint32(len(x.docs))
			k.Rule, k.Kind, k.Stage, k.Line, k.Target = strings.Clone(k.Rule), strings.Clone(k.Kind),
				strings.Clone(k.Stage), strings.Clone(k.Line), strings.Clone(k.Target)
			seen[k] = id
			x.docs = append(x.docs, k)
		}
		x.doc = append(x.doc, id)
		return nil
	})
	x.Meta = m
	x.docs = append(x.docs, m.RuleDocs...)
	x.doc = append(make([]uint32, 0, len(x.doc)), x.doc...)
	x.docs = append(make([]EventDoc, 0, len(x.docs)), x.docs...)
	return x, err
}

// resolve reads an artifact directory as the emitter publishes it: `dir`
// may be the symlink to a versioned directory, swapped atomically on a
// rebuild — resolved ONCE, so the wire and the sidecar come from one
// version.
func resolve(dir string) (string, sidecarIndex, error) {
	real, err := filepath.EvalSymlinks(dir)
	if err != nil {
		return "", sidecarIndex{}, err
	}
	x, err := readIndex(real)
	return real, x, err
}

// Load opens an artifact directory (domains/<n>/build/<n>.metis): a new
// handle serving its ground.wire in the sidecar's normative order, with
// its stage names. Close the Program's Runtime when done.
func Load(dir string) (*Program, error) {
	real, x, err := resolve(dir)
	if err != nil {
		return nil, err
	}
	tools, err := ReadTools(real)
	if err != nil {
		return nil, err
	}
	r := New()
	if err := r.LoadWire(wireFile(real), x.canon, x.Stages); err != nil {
		r.Close()
		return nil, err
	}
	if err := matches(r, real, x); err != nil {
		r.Close()
		return nil, err
	}
	return &Program{Runtime: r, Meta: x.Meta, Dir: real, Tools: tools, doc: x.doc, docs: x.docs, of: x.byRule()}, nil
}

// wireFile is the artifact's program: its rules when it is carried so, else its ground events.
func wireFile(dir string) string {
	rules := filepath.Join(dir, "rules.wire")
	if _, err := os.Stat(rules); err == nil {
		return rules
	}
	return filepath.Join(dir, "ground.wire")
}

func (x *sidecarIndex) byRule() map[string]int {
	of := make(map[string]int, len(x.RuleDocs))
	for i, d := range x.RuleDocs {
		of[d.Rule] = i
	}
	return of
}

func matches(r *Runtime, real string, x sidecarIndex) error {
	if r.Matched() {
		rules, err := r.Rules()
		if err == nil && len(rules) != len(x.RuleDocs) {
			err = fmt.Errorf("%s: the wire has %d rules, the sidecar %d", real, len(rules), len(x.RuleDocs))
		}
		return err
	}
	n, err := r.NEvents()
	if err == nil && n != len(x.doc) {
		err = fmt.Errorf("%s: the wire has %d events, the sidecar %d", real, n, len(x.doc))
	}
	return err
}

// Reload swaps in the artifact `dir` now holds (a rebuild through the
// emitter): the new program, or an error and the old one serving on.
func (p *Program) Reload(dir string) error {
	real, x, err := resolve(dir)
	if err != nil {
		return err
	}
	tools, err := ReadTools(real)
	if err != nil {
		return err
	}
	if err := p.ReloadWire(wireFile(real), x.canon, x.Stages); err != nil {
		return err
	}
	if err := matches(p.Runtime, real, x); err != nil {
		return err // the runtime took it: a wire and sidecar of two builds is the emitter's bug, reported
	}
	p.Meta, p.Dir, p.Tools, p.doc, p.docs, p.of = x.Meta, real, tools, x.doc, x.docs, x.byRule()
	return nil
}

// Doc is event i's doc (the zero EventDoc past the end).
func (p *Program) Doc(i int) EventDoc {
	if len(p.of) > 0 {
		if k, ok := p.of[RuleOf(p.Name(i))]; ok && i >= 0 {
			return p.docs[k]
		}
		return EventDoc{}
	}
	if i < 0 || i >= len(p.doc) {
		return EventDoc{}
	}
	return p.docs[p.doc[i]]
}

// Docs are the distinct docs: one a rule of a stage.
func (p *Program) Docs() []EventDoc { return p.docs }

// Info is event i's sidecar entry: its doc, and its name and canon index from the runtime.
func (p *Program) Info(i int) (SidecarEvent, error) {
	d, err := p.EventAt(i)
	if err != nil {
		return SidecarEvent{}, err
	}
	doc := p.Doc(i)
	return SidecarEvent{I: i, Canon: d.Canon, Name: d.Name, Rule: doc.Rule, Kind: doc.Kind, Stage: doc.Stage,
		Line: doc.Line, Target: doc.Target}, nil
}

// Name is event i's name ("" past the end).
func (p *Program) Name(i int) string {
	n, _ := p.EventName(i)
	return n
}

// Names are the events' names by wire index (a rule program's: of the events met so far).
func (p *Program) Names() []string {
	n, _ := p.NEvents()
	out := make([]string, n)
	for i := range out {
		out[i] = p.Name(i)
	}
	return out
}

// Lines are the events' %% lines by wire index.
func (p *Program) Lines() []string {
	n, _ := p.NEvents()
	out := make([]string, n)
	for i := range out {
		out[i] = p.Doc(i).Line
	}
	return out
}
