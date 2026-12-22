// Package metishome is the home's rule engine as a library: the home world's packages (metis-worlds
// `home`: lights, air, media, scenes, comfort) served in-process by the Go domain agent on the C++
// runtime (cgo, libmetis_rt), with the home host. metis-home is one program on it; Nina
// (nina-live) embeds it, so the rules run in her own process beside her event log.
//
//	s, err := metishome.Open(metishome.Options{Root: world, Sem: homeworld.Of(w), Apply: log.ApplyWorld, Device: hass})
//	s.Tools()                  // one tool per package: home_<pkg>, its intents and slots
//	s.Call(ctx, "home_air", map[string]any{"intent": "BOOST", "device": "lab ventilation"})
//	s.Beat()                   // one beat of the rules (the caller's clock)
//
// The outcomes, the things the rules noticed unasked and the surprises come out through
// OnReasoning as they happen, on a beat or on a call. With Sem set the home is read through the
// semantic world, and every change to it is an event handed to Apply: the embedding's log is then
// the world's one writer.
package metishome

import (
	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"

	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"maps"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/metis-lang-dev/metis-runtime/internal/host"
	"github.com/metis-lang-dev/metis-runtime/pkg/dagent"
)

// Packages are the home world's packages, served by default.
var Packages = host.HomePackages

// Device carries a command to the devices: Home Assistant's REST calls (the default, from
// METIS_HOME_HA and the token file), or the embedding's own.
type Device interface {
	Do(kind, role, op string, value any) bool
}

// Outcome is a call's answer: done | refused | failed (no rule took it) | expired | cancelled | error | pending, with
// the rule's words.
type Outcome struct {
	Status string `json:"status"`
	Text   string `json:"text"`
	// Unplaced: the card could not place an argument of the call (an error, its Text the mapper's own words):
	// which, and why, for the host to ask the person or to say what is not there.
	Unplaced *dagent.Unplaced `json:"unplaced,omitempty"`
}

// Pending: the rules had not decided when the caller stopped waiting (its context ended). The request stands: its
// outcome comes later, as a Reasoning whose Request is the request's id (its proposal, BeginProposal) and Final.
func (o Outcome) Pending() bool { return o.Status == pending }

// Failed: the call did not happen (refused, failed, an error, expired, cancelled). The one place that decides it from
// the status: a caller says a failed result as not done, never as done, by whatever path it came (her voice's calls,
// her tasks', a held call's).
func (o Outcome) Failed() bool { return notDone[o.Status] }

// Done: the call happened (not refused, failed, doubted or still pending): what a caller says as done, and only it.
func (o Outcome) Done() bool { return o.Status == "done" }

var notDone = map[string]bool{"refused": true, "failed": true, "error": true, "expired": true, "cancelled": true}

// pending is the outcome's status while the rules have not decided.
const pending = "pending"

// Final: an outcome a request ends on (a result: done, refused, failed, expired, cancelled), not its progress nor a
// thing noticed unasked.
func (r Reasoning) Final() bool { return r.Kind == "result" && final[r.Status] }

// Request: the id of the request this answers ("" for none: a thing noticed, a surprise).
func (r Reasoning) Request() string { id, _ := r.Reply["id"].(string); return id }

// Reasoning is one reply of the rules worth telling: an outcome (Kind result), a thing noticed
// unasked (event), a surprise, an error. Line is its REASONING text, as FSTTM's stream reads it.
type Reasoning struct {
	Domain, Kind, Status, Text, Line string
	Reply                            map[string]any
}

type Options struct {
	Root     string   // the home world: the catalog root and the workspace
	Packages []string // default Packages
	Metisc   string   // metis-lang's metisc, the linker (default $METISC, else the sibling checkout)
	Records  string   // the agents' surprise records (default "catalog": each package's records/)
	Seed     uint64   // default 1
	Session  string   // the records' session name (default the start time)

	// Sem: the semantic world the home is read through (nil: the backend from the environment,
	// Home Assistant's REST polling or the simulation). Apply: with Sem, where every change to the
	// world goes, as an event (nil: applied to Sem directly). Device: with Sem, the way to the
	// devices (nil: Home Assistant's REST calls from the environment). A home's world is pkg/homeworld's Of; the
	// host itself names no domain (SemWorld).
	Sem    SemWorld
	Apply  func(sw.Event) (sw.Out, error)
	Device Device
	// Now: with Sem, the embedding's clock in seconds, which the world's own events (a settle, a scene's set) are
	// stamped by (nil: the machine's). An embedding whose clock is not the machine's (a harness's simulated one) gives
	// it, or what it sets on its clock (a timer's deadline) is never reached by the world's
	Now func() float64

	OnReasoning func(Reasoning) // every reply worth telling (nil: dropped)
	// Composed: the packages run as the home's composition (Root/domains/composition.yaml, its image built
	// under Root/domains/build/) under its director, on the tick; OnTick sees the tick's journal rows
	Composed bool
	// OwnClock: the semantic world settles on the runtime's own clock (Service.Settle), not when a member reads
	// it: the world's tick independent of the members' periods and of the LLMs in the loop
	OwnClock bool
	// RouteIntents: a card's intent enters through the composition's director (ask_<pkg>, when its
	// instance declares handles(pkg, ask_pkg)) instead of straight into the card (nina-live's redesign)
	RouteIntents bool
	// Gate: the ontology's director, asked before the rules see a call and told how it ended (gate.go); nil: off, a
	// call is as it was. With RouteIntents only a DirectorGate (the composition's own director): with another, two
	// directors would each take the request.
	Gate Gate
	// GateOf makes the gate from the composition's own director once it runs, before any call: Rules is the name of
	// each of its ground rules ("admit[D=begin,K=music,R=owner]"), read from the running program and not from a copy;
	// Dir its image's folder (its sidecar: the predicates it declares).
	// Its error is Open's: a home asked to have its gate never runs without it. Not with Gate.
	GateOf  func(d DirectorImage) (DirectorGate, error)
	Choices *ChoiceHooks // optional asynchronous choice binding for the composition
	// QuestionSeed (nil: none) gives the seed of each question to the composition's director, called as it is asked
	// (under the service's lock: it must not call the Service): 0 asks it unseeded, as without it. Its host writes the
	// question with its seed, so that a replay of its log answers the same (dagent Asked.Seed).
	QuestionSeed func() uint64
	// Keeps: the director's keeps.yaml is read and used (keeps.go). Off, the file is ignored and a question keeps what
	// its asker says: a host binding file present on disk is not by itself a switch, its host turns it on (nina-live
	// rules.keep).
	Keeps      bool
	OnTick     func(kind string, f map[string]any)
	OnSurprise func(domain string, reply map[string]any) // a surprise, for the records (nil: dropped)
	// Hosts: the Go hosts of the agent's own packages (by name; each also in Packages), beside the
	// home's
	Hosts map[string]HostSpec
	// Carrier: where a subject package's orders go, each to its provider (subject.go); nil: none is carried, each
	// is the rules' failed(ACT)
	Carrier Carrier
}

type Service struct {
	o       Options
	tick    *dagent.Tick
	keeps   []string // the director's keeps.yaml, sorted (nil: none, a question keeps what its asker says)
	mu      sync.Mutex
	proc    *dagent.Process
	srv     dagent.Server
	pending map[string]chan Outcome
	passed  map[string]passed  // the calls the gate let through, until it is told how they ended
	expired map[string]Request // those it was told expired: a late outcome is named, not told
	doubted map[string]passed  // the calls that wait for a person's yes
	waiting []waits            // the calls the gate could not ask about yet (its director is busy), in order
	nid     int
	tools   []Tool
	hashes  map[string]string
	choice  *choiceBinding
	subject map[string]*subject // the subject packages' (subject.go)
}

// final are the statuses that end a call, as the replier's and the agents' own (dagent, agent): failed too, a command
// no rule took (it was missing here: the call waited out its context, and its failure was never told).
var final = map[string]bool{"done": true, "refused": true, "failed": true, "expired": true, "cancelled": true}

// Open builds the packages' images (metisc --link) and starts the agents.
func Open(o Options) (*Service, error) {
	if len(o.Packages) == 0 {
		o.Packages = Packages
	}
	if o.Records == "" {
		o.Records = "catalog"
	}
	if o.Seed == 0 {
		o.Seed = 1
	}
	if o.Session == "" {
		o.Session = time.Now().Format("20060102-150405")
	}
	dg, own := o.Gate.(DirectorGate)
	if o.Gate != nil && o.RouteIntents && !own {
		return nil, fmt.Errorf("the gate and RouteIntents are both on: two directors would each take a request")
	}
	register(o.Hosts)
	s := &Service{o: o, pending: map[string]chan Outcome{}, passed: map[string]passed{}, doubted: map[string]passed{}, expired: map[string]Request{}}
	if err := s.subjects(o.Packages); err != nil {
		return nil, err
	}
	s.proc = &dagent.Process{Root: o.Root, Metisc: o.Metisc, Names: o.Packages, Records: o.Records, Session: o.Session}
	if o.Sem != nil {
		sh := s.proc.Shared()
		sh.Sem, sh.Apply, sh.Now = o.Sem, o.Apply, o.Now
		if o.Device != nil {
			sh.Device = o.Device
		}
	}
	// the members' manifests join the world's board before the first beat (the build's): the join
	// is part of the world's genesis, so a replay that joins first and then applies the log sees
	// the same beats
	if w, err := s.proc.Shared().Home(); err == nil {
		if sem, ok := w.Back.(*host.HomeSem); ok {
			sem.OwnClock = o.OwnClock
			for _, n := range o.Packages {
				if err := sem.Join(n, filepath.Join(o.Root, "domains", n, "domain.yaml")); err != nil {
					return nil, fmt.Errorf("the packages' beliefs: %w", err)
				}
			}
		}
	}
	if !o.Composed {
		if _, err := s.choiceSpecs(o.Packages, false); err != nil {
			return nil, err
		}
	}
	var err error
	if o.Composed {
		if err := s.openComposition(); err != nil {
			return nil, err
		}
	} else if s.srv, err = s.proc.Build(o.Seed, "live"); err != nil {
		return nil, fmt.Errorf("the home's packages: %w", err)
	}
	s.hashes = s.watched()
	s.loadTools()
	if o.GateOf != nil {
		if o.Gate != nil {
			return nil, fmt.Errorf("Gate and GateOf are both given")
		}
		rules, err := s.directorRules()
		if err != nil {
			return nil, fmt.Errorf("the gate: %w", err)
		}
		g, err := o.GateOf(DirectorImage{Rules: rules, Dir: s.directorDir()})
		if err != nil {
			return nil, fmt.Errorf("the gate: %w", err)
		}
		if g == nil {
			return nil, fmt.Errorf("the gate: none was made")
		}
		s.o.Gate, dg, own = g, g, true
	}
	if own {
		// the classes her image dropped (metis-lang spec 21 §11): the gate's tables leave them, so no walk climbs from one
		if p, ok := dg.(Pruner); ok {
			pruned, err := s.directorPruned()
			if err != nil {
				return nil, fmt.Errorf("the gate: %w", err)
			}
			p.Prune(pruned)
		}
		if err := s.checkKeeps(dg); err != nil {
			return nil, err
		}
		if fa, ok := dg.(FiredAttacher); ok { // the rules a question fires, for its host's narration
			fa.AttachFired(s.questionFired)
		} else {
			dg.Attach(s.question)
		}
		if sg, ok := dg.(Sentencer); ok {
			sg.Sentences(s.sentence)
		}
	}
	return s, nil
}

// openComposition builds the home's composition and its tick.
func (s *Service) openComposition() error {
	c, err := dagent.ReadComposition(filepath.Join(s.o.Root, "domains"))
	if err != nil {
		return fmt.Errorf("the home's composition: %w (build it: metisc build . in %s/domains)", err, s.o.Root)
	}
	if w, err := s.proc.Shared().Home(); err == nil {
		w.Composed = true // the director routes a scene's wishes: the host fans nothing out
	}
	ds, err := s.proc.BuildComposition(c, s.o.Seed, "live")
	if err != nil {
		return fmt.Errorf("the home's composition: %w", err)
	}
	s.srv = ds
	s.tick = dagent.NewTick(c, ds, dagent.TickHooks{
		Journal: func(kind string, f dagent.F) {
			if s.o.OnTick != nil {
				s.o.OnTick(kind, map[string]any(f))
			}
		},
		Reply: func(r map[string]any) {
			if d, _ := r["domain"].(string); d == c.Direct() {
				// the director's own lines (who is woken for what) are its bookkeeping: the tick's journal, not
				// the voice; what it says for the person comes as Say
				if s.o.OnTick != nil {
					s.o.OnTick("tick-said", map[string]any{"domain": d, "text": r["text"], "kind": r["kind"]})
				}
				return
			}
			s.worldRelay(r)
			s.reply(r)
		},
		Say: func(text, kind string) {
			s.tell(Reasoning{Domain: c.Direct(), Kind: "event", Text: text, Line: c.Direct() + " noticed: " + text})
		},
	})
	s.tick.AllCards = true // Nina serves every package's card: the director's wake/sleep is its bookkeeping
	s.tick.RouteIntents = s.o.RouteIntents
	if err := s.bindChoices(c, ds); err != nil {
		ds.Close()
		return err
	}
	if s.tick.Dir != nil && s.o.Keeps {
		if err := s.readKeeps(s.tick.Dir.Name); err != nil {
			ds.Close()
			return err
		}
	}
	return nil
}

// Backend is how the home is read: semworld, ha (REST polling) or sim.
func (s *Service) Backend() string {
	if w, err := s.proc.Shared().Home(); err == nil && w.Back != nil {
		return w.Back.Name()
	}
	return "?"
}

// Tools are the packages' tools (one each).
func (s *Service) Tools() []Tool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]Tool(nil), s.tools...)
}

func (s *Service) loadTools() {
	var ts []Tool
	for _, d := range s.o.Packages {
		if t, err := ToolFor(s.o.Root, d); err == nil {
			ts = append(ts, t)
		}
	}
	s.tools = ts
}

// Call hands a tool call (home_<pkg>, its args with "intent") to the rules and waits for its
// outcome until ctx ends; then the answer is pending, and the outcome comes later in OnReasoning.
func (s *Service) Call(ctx context.Context, tool string, args map[string]any) Outcome {
	d := strings.TrimPrefix(tool, "home_")
	known := false
	for _, n := range s.o.Packages {
		known = known || n == d
	}
	if !known {
		return Outcome{Status: "error", Text: fmt.Sprintf("no package %s (one of %s)", d, strings.Join(s.o.Packages, ", "))}
	}
	a := map[string]any{}
	for k, v := range args {
		a[k] = v
	}
	verb, _ := a["intent"].(string)
	delete(a, "intent")
	if verb == "" {
		return Outcome{Status: "error", Text: "the call needs an intent"}
	}
	out := make(chan Outcome, 1)
	s.mu.Lock()
	s.nid++
	id := fmt.Sprintf("t%d", s.nid)
	if proposal := ProposalID(ctx); proposal != "" {
		id = proposal
	}
	role, _ := ctx.Value(roleKey{}).(string)
	q := Request{ID: id, Role: role, Domain: d, Verb: verb, Args: a}
	o, wait := s.ask(q, out)
	if o != nil {
		s.mu.Unlock()
		return *o
	}
	if !wait {
		s.send(q, out)
	}
	s.mu.Unlock()
	select {
	case o := <-out:
		return o
	case <-ctx.Done():
		return Outcome{Status: pending, Text: "the rules have not decided yet; the outcome will come in REASONING"}
	}
}

// send puts a request to the rules. Under s.mu.
func (s *Service) send(q Request, out chan Outcome) {
	s.pending[q.ID] = out
	if s.tick != nil {
		for _, r := range s.tick.Intent(q.Domain, q.ID, q.Verb, q.Args) {
			s.reply(r)
		}
		return
	}
	s.serve(map[string]any{"id": q.ID, "domain": q.Domain, "verb": q.Verb, "args": q.Args})
}

// worldRelay: the scenes concluded the home's mode or mood into the world (no wish routed any more: nina-live's
// redesign, step 3), so the packages that read it are reached as a routed wish reached them: a tick-relay goal
// for each member of the board that reads the port, as the director's forward journaled it.
func (s *Service) worldRelay(r map[string]any) {
	if s.o.OnTick == nil {
		return
	}
	if d, _ := r["domain"].(string); d != "scenes" {
		return
	}
	ref, _ := r["ref"].(map[string]any)
	ev, _ := ref["event"].(string)
	base, binds, _ := strings.Cut(ev, "[")
	port := map[string]string{"scene_set": "mode", "arrive": "mode", "mood_set": "mood", "mood_change": "mood"}[base]
	if port == "" {
		return
	}
	value := "home"
	if _, v, ok := strings.Cut(strings.TrimSuffix(binds, "]"), "="); ok {
		value, _, _ = strings.Cut(v, ",")
	}
	w, err := s.proc.Shared().Home()
	if err != nil {
		return
	}
	sem, ok := w.Back.(*host.HomeSem)
	if !ok {
		return
	}
	for _, m := range sem.Readers(port) {
		s.o.OnTick("tick-relay", map[string]any{"what": "goal", "domain": m, "goal": fmt.Sprintf("home_%s(%s)", port, value), "via": "world"})
	}
}

// Settle is one step of the semantic world's own clock (with OwnClock): its ports settled, read by every member at
// its next beat. → false when the world is not the semantic world.
func (s *Service) Settle() bool {
	w, err := s.proc.Shared().Home()
	if err != nil {
		return false
	}
	sem, ok := w.Back.(*host.HomeSem)
	if !ok {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sem.Settle()
	return true
}

// Beat is one beat of the rules: the world read (and, without its own clock, settled) once for all of them.
func (s *Service) Beat() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if w, err := s.proc.Shared().Home(); err == nil && w != nil {
		w.NextBeat()
	}
	if s.o.Gate != nil {
		s.sweep(time.Now())
	}
	if s.tick != nil {
		s.applyChoices()
		s.tick.Step()
		s.refreshChoices()
	} else {
		s.serve(map[string]any{"clock": "beat"})
	}
	if s.o.Gate != nil {
		s.askWaiting()
	}
}

// Reload rebuilds the named packages from the files on disk (a failure keeps the old rules
// serving; the failure comes out as a Reasoning error).
func (s *Service) Reload(pkgs []string, why string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	sort.Strings(pkgs)
	for _, d := range pkgs {
		if s.choice != nil && s.choice.members[d] != nil {
			s.tell(Reasoning{Domain: d, Kind: "error", Line: d + ": restart the composition to reload a bound choice member"})
			continue
		}
		var outs []any
		s.srv, outs = s.proc.Reload(s.srv, d)
		for _, o := range outs {
			var r map[string]any
			if b, err := json.Marshal(o); err == nil && json.Unmarshal(b, &r) == nil && r["kind"] == "error" {
				s.tell(Reasoning{Domain: d, Kind: "error", Reply: r,
					Line: fmt.Sprintf("%s error: the changed rules did not load (%v); the old rules keep serving", d, r["error"])})
			}
		}
	}
	s.loadTools()
}

// Changed compares the packages' files with the last look: the packages to reload, and the
// world's own files that changed (the map, the shared units: a restart takes them).
func (s *Service) Changed() (pkgs, world []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.watched()
	seen := map[string]bool{}
	for p, h := range now {
		if s.hashes[p] == h {
			continue
		}
		if d := s.packageOf(p); d != "" {
			if !seen[d] {
				pkgs = append(pkgs, d)
				seen[d] = true
			}
		} else {
			world = append(world, p)
		}
	}
	for p := range s.hashes {
		if _, ok := now[p]; !ok {
			world = append(world, p)
		}
	}
	s.hashes = now
	return
}

// PackageOf is the package a path under the root belongs to ("" none).
func (s *Service) PackageOf(p string) string { return s.packageOf(p) }

func (s *Service) packageOf(p string) string {
	rel, err := filepath.Rel(filepath.Join(s.o.Root, "domains"), p)
	if err != nil || strings.HasPrefix(rel, "..") {
		rel = p
	}
	rel = strings.TrimPrefix(rel, "domains/")
	first := strings.Split(rel, string(filepath.Separator))[0]
	for _, n := range s.o.Packages {
		if n == first {
			return n
		}
	}
	return ""
}

func (s *Service) watched() map[string]string {
	out := map[string]string{}
	add := func(p string) {
		f, err := os.Open(p)
		if err != nil {
			return
		}
		defer f.Close()
		h := sha256.New()
		io.Copy(h, f)
		out[p] = hex.EncodeToString(h.Sum(nil))
	}
	for _, d := range append(append([]string(nil), s.o.Packages...), "shared") {
		dir := filepath.Join(s.o.Root, "domains", d)
		for _, pat := range []string{"*.llp", "intent.yaml", "domain.yaml", "extensions/*.llp"} {
			ms, _ := filepath.Glob(filepath.Join(dir, pat))
			for _, m := range ms {
				add(m)
			}
		}
	}
	add(host.HomeMapPath(s.o.Root))
	return out
}

// serve is one line into the agents, every reply handled (s.mu held).
func (s *Service) serve(msg map[string]any) {
	var outs []any
	s.srv, outs = dagent.Serve(s.srv, msg, s.proc)
	for _, o := range outs {
		b, err := json.Marshal(o)
		if err != nil {
			continue
		}
		var r map[string]any
		if json.Unmarshal(b, &r) != nil {
			continue
		}
		s.reply(r)
	}
}

// reply handles one reply of the rules (s.mu held): reasoning out, an outcome to its caller, a
// surprise to the records.
func (s *Service) reply(r map[string]any) {
	{
		d, _ := r["domain"].(string)
		kind, _ := r["kind"].(string)
		status, _ := r["status"].(string)
		text, _ := r["text"].(string)
		id, _ := r["id"].(string)
		if sub := s.subject[d]; sub != nil && kind == "result" && final[status] && id != "" {
			// a subject package's call: what its deed left and what no provider took are the outcome's, and so is
			// the line told of it (her voice and her log hear the failure, not the rule's "I do it")
			left, none := sub.told(id)
			if none && status == "done" {
				status, text = "failed", left // the rules said done; no provider took any of its orders
			} else if left != "" {
				text = strings.TrimSpace(text + " " + left)
			}
			r = maps.Clone(r)
			r["status"], r["text"] = status, text
		}
		if line := ReasoningLine(r); line != "" {
			s.tell(Reasoning{Domain: d, Kind: kind, Status: status, Text: text, Line: line, Reply: r})
		}
		if kind == "surprise" && s.o.OnSurprise != nil {
			go s.o.OnSurprise(d, r)
		}
		ch, ok := s.pending[id]
		if !ok {
			return
		}
		switch {
		case kind == "error":
			o := Outcome{Status: "error", Text: fmt.Sprint(r["error"])}
			if strings.HasPrefix(o.Text, "mapper: ") {
				o.Unplaced = dagent.ParseUnplaced(o.Text)
			}
			ch <- o
			delete(s.pending, id)
			s.ended(id, "", o)
		case kind == "result" && final[status]:
			o := Outcome{Status: status, Text: text}
			ref, _ := r["ref"].(map[string]any)
			rule, _ := ref["event"].(string)
			ch <- o
			delete(s.pending, id)
			s.ended(id, rule, o)
		}
	}
}

func (s *Service) tell(r Reasoning) {
	if s.o.OnReasoning != nil {
		s.o.OnReasoning(r)
	}
}

// ReasoningLine is a domain agent's reply as one REASONING entry ("" when it is none):
// fsttm/feeds/metis.py reasoning_line, ported.
func ReasoningLine(r map[string]any) string {
	d, _ := r["domain"].(string)
	if d == "" {
		d = "?"
	}
	kind, _ := r["kind"].(string)
	status, _ := r["status"].(string)
	text, _ := r["text"].(string)
	switch kind {
	case "result":
		if final[status] || status == "progress" {
			return fmt.Sprintf("%s %s: %s", d, status, text)
		}
	case "event":
		if text != "" && final[status] {
			return fmt.Sprintf("%s %s: %s", d, status, text) // an outcome no request asked for: still not done
		}
		if text != "" {
			return fmt.Sprintf("%s noticed: %s", d, text)
		}
	case "surprise":
		diff := r["difference"]
		if diff == nil {
			diff = "the world differs from the rules"
		}
		b, _ := json.Marshal(diff)
		return fmt.Sprintf("%s surprise: %s", d, b)
	case "error":
		if id := r["id"]; id != nil && id != "p0" {
			return fmt.Sprintf("%s error: %v", d, r["error"])
		}
	}
	return ""
}

// Script is a package's rules as the runtime reads them from its loaded image's sidecar: each move's %% meaning,
// what it needs and what it leaves, and the things it counts (dagent.ScriptText: the narrator's own text). It is
// the image's record of its sources, as a binary's DWARF: a package shipped precompiled, without its .llp, is
// explained as one built here (Nina's plugins, 2026-11-28). "": no such package loaded.
func (s *Service) Script(pkg string) string {
	s.mu.Lock()
	d, _ := s.srv.(*dagent.Domains)
	s.mu.Unlock()
	if d == nil {
		return ""
	}
	a := d.Agents[pkg]
	if a == nil || a.P == nil || len(a.P.Script) == 0 {
		return ""
	}
	var cards []dagent.ScriptCard
	if json.Unmarshal(a.P.Script, &cards) != nil {
		return ""
	}
	return dagent.ScriptText(pkg, cards, func(p string) string { return p }, false)
}

// SemWorld is the semantic world the host reads its domain through (host.SemWorld): a semworld domain with its
// world and board. Families and its parts are a home's families, for a world that has them (host.FamilyWorld).
type (
	SemWorld      = host.SemWorld
	FamilyWorld   = host.FamilyWorld
	Families      = host.Families
	FamilyLight   = host.FamilyLight
	FamilyUnit    = host.FamilyUnit
	FamilyTV      = host.FamilyTV
	FamilyClimate = host.FamilyClimate
)
