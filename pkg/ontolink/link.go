package ontolink

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/metis-lang-dev/metis-runtime/pkg/dagent"
	"github.com/metis-lang-dev/metis-runtime/pkg/metishome"
	"github.com/metis-lang-dev/metis-runtime/pkg/portlink"
)

// Frame is what rides beside an atom: which room, which recipe, which timer, how long. The rules never see it.
type Frame map[string]string

func (f Frame) with(kv ...string) Frame {
	out := Frame{}
	for k, v := range f {
		out[k] = v
	}
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] != "" {
			out[kv[i]] = kv[i+1]
		}
	}
	return out
}

// Director is the composition's own director, as the link needs it: one question, as one beat. The atoms go in, the
// rules run to quiescence, and what the beat left that was not there before comes back and is taken away again,
// except the ontology's own memory (going(..)). An error is a FAILURE of the director, never an answer.
type Director interface {
	Question(atoms ...string) ([]string, error)
}

// MemberDirector is the director as a member on its own runtime (a test, or a host with no tick).
type MemberDirector struct{ M *portlink.Member }

// Fired is one rule a director's question fired (dagent.TraceRow): Rule ground (name[K=v,…]), Doc its %% sentence,
// Line that sentence bound, P its probability in its tier, Consume and Produce what it took and left.
type Fired = dagent.TraceRow

// FiredDirector is a Director that also says the rules a question fired, in order.
type FiredDirector interface {
	Director
	QuestionFired(atoms ...string) ([]string, []Fired, error)
}

func keeps(atom string) bool { return predOf(atom) == "going" }

// predOf: an atom's predicate, read by the runtime's one parser (dagent.ParseTerm); "" for a text that is no atom.
func predOf(atom string) string {
	t, ok := dagent.ParseTerm(atom)
	if !ok {
		return ""
	}
	return t.Pred
}

// Keeps: what a question keeps of the ontology's own, where its director declares nothing (metishome keeps.yaml).
func Keeps(atom string) bool { return keeps(atom) }

func (d MemberDirector) Question(atoms ...string) ([]string, error) {
	out, _, err := d.QuestionFired(atoms...)
	return out, err
}

// QuestionFired is Question, with the rules its beat fired.
func (d MemberDirector) QuestionFired(atoms ...string) ([]string, []Fired, error) {
	before, err := d.M.Counts()
	if err != nil {
		return nil, nil, err
	}
	evs, after, err := d.M.BeatEvents(atoms...)
	if err != nil {
		return nil, nil, err
	}
	var fired []Fired
	for _, ev := range evs {
		f := Fired{Kind: ev.Kind, Rule: ev.Name, P: ev.P, Doc: d.M.P.Doc(ev.Index).Line}
		f.Line = dagent.BindLine(f.Doc, ev.Name, nil)
		for _, c := range ev.Consume {
			f.Consume = append(f.Consume, c.Atom)
		}
		for _, c := range ev.Produce {
			f.Produce = append(f.Produce, c.Atom)
		}
		fired = append(fired, f)
	}
	var left, take []string
	for a, n := range after {
		if n > before[a] && !keeps(a) {
			left, take = append(left, a), append(take, a)
		}
	}
	if len(take) > 0 { // all of a kind: a question leaves nothing behind
		lines := make([]string, len(take))
		for i, a := range take {
			lines[i] = fmt.Sprintf("-%s %d", a, after[a]-before[a])
		}
		if _, err := d.M.P.Do(lines...); err != nil {
			return nil, nil, err
		}
	}
	sortStrings(left)
	return left, fired, nil
}

// Outcome is a request's answer.
type Outcome struct {
	// admitted (Ask: go ahead) | confirmed (done) | sent (asked of a device, not yet confirmed by a reading) |
	// unknown (Done: it may have happened, and nothing will ever say) |
	// declined | doubted (held, and something speaks against it: a person may say yes) | failed | expired
	Status  string
	Reason  string   // declined: not_allowed, unmarked, cannot, no_plugin, held, doubted, refused, left, deferred, not_twice, for_good, no_way_back; failed: director_failed
	Because []string // doubted: the director's reasons
	Force   string   // declined left or deferred: what the turn was said as (not a request)
	// Said: doubted, the director's own sentence of the rule that concluded the doubt (its %% line, bound; "" when the
	// director says no rules, or the rule has none): what the person is asked, in the rules' words
	Said  string
	Owed  string // admitted, for a while: the plugin's verb that takes it back when the time is up
	Deed  string
	Class string
	// Instead: declined cannot, a verb over kinds asked of a device whose kind has no deed for it: the plugin's verbs
	// that kind has (a siren is silenced, never turned off: SILENCE where OFF was asked), so the asker can ask again
	// by the one that fits (R1, 2026-12-18: told only "cannot", the model gave up and the siren sounded on)
	Instead []string
}

// ErrDirectorFailed: the director could not be asked. Every act of that request fails (the user, 2026-12-01).
var ErrDirectorFailed = errors.New("ontolink: the director failed")

// ErrDirectorBusy: the director is routing: nothing was asked. It is well; the host asks again at a later beat.
var ErrDirectorBusy = metishome.ErrDirectorBusy

// owed is something the director has not been told yet, because it was busy: an act that happened, an edge, a report.
// It is told before anything else is asked, in the order it came, and is never dropped for being late.
type owed struct {
	f     Frame
	cause string
	atoms []string
	held  bool // told by Consider: her proposals are her host's to say, not carried out
}

// Her: the role she asks by, her own proposal's and her acting task's (a host's As says which of its callers are
// hers). A verb its port marks as a person's (persons: Offer.Hers false) is never hers to ask: not as her proposal
// (verbFor never picks it) and not as a call of her own through a card (the Fire, 2026-12-16: her acting task for
// "make it warmer", the comfort card having refused it, set the thermostat through the devices card's SET). Her
// idea of such a deed goes to the card whose verb is hers, or to the person.
const Her = "nina"

func declined(reason string) Outcome { return Outcome{Status: "declined", Reason: reason} }

// Ticket is an admitted request between Ask and Done: the choice made once.
type Ticket struct {
	ID                              int
	Role, Plugin, Verb, Deed, Class string
	Proc                            string // the procedure it begins or is about ("": none)
	Held                            bool   // it was lasting: weighed, and nothing spoke against it
	Read                            bool   // no deed of hers: a question, or one of the plugin's own verbs
	Doubted                         bool   // it waits for a person's yes, until Expires
	Expires                         time.Time
}

type ticket struct {
	Ticket
	f     Frame
	began string
	prev  string
	sent  bool
	takes string // a withdrawal's: the deed done before that it takes back
}

// personDeed: a deed a person asked for and she carried out, and whether a withdrawal has taken it back since.
type personDeed struct {
	deed string
	back bool
}

// DoneDeed: a deed a person asked for and she carried out on a plugin's class, as the link keeps it for a withdrawal to
// take back (personDeed), for its host to keep across a restart.
type DoneDeed struct {
	Plugin string `json:"plugin"`
	Class  string `json:"class"`
	Deed   string `json:"deed"`
	Back   bool   `json:"back,omitempty"`
}

// DoneDeeds: what a withdrawal may still take back, by plugin and class, the latest last in each.
func (l *Link) DoneDeeds() []DoneDeed {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.doneDeeds()
}

func (l *Link) doneDeeds() []DoneDeed {
	var out []DoneDeed
	keys := make([]string, 0, len(l.did))
	for k := range l.did {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	for _, k := range keys {
		i := strings.LastIndex(k, " ")
		for _, d := range l.did[k] {
			out = append(out, DoneDeed{Plugin: k[:i], Class: k[i+1:], Deed: d.deed, Back: d.back})
		}
	}
	return out
}

// RememberDone: the deeds a person had done before her host started again (DoneDeeds, as Kept gave them), so that a
// withdrawal after a restart takes back what it would have taken back before it (Pocket 193, 2026-12-19: "Cancel all
// the timers." as a withdrawal, the timers set before a restart and still running, was declined "left"). Each
// class's latest keptDeeds; what the link has done since it started stays after them.
func (l *Link) RememberDone(ds []DoneDeed) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.did == nil {
		l.did = map[string][]personDeed{}
	}
	before := map[string][]personDeed{}
	for _, d := range ds {
		if d.Plugin == "" || d.Class == "" || d.Deed == "" || strings.Contains(d.Class, " ") {
			continue
		}
		k := d.Plugin + " " + d.Class
		before[k] = append(before[k], personDeed{deed: d.Deed, back: d.Back})
	}
	for k, b := range before {
		all := append(b, l.did[k]...)
		if len(all) > keptDeeds {
			all = all[len(all)-keptDeeds:]
		}
		l.did[k] = all
	}
}

// keptDeeds: how many of a class's deeds a person may still take back, the latest (a class holds many things: her
// statements are one class, and "I'm not Victor" is no reason "I'm not away" cannot follow).
const keptDeeds = 16

// Plugin is whatever carries deeds out. M nil: a skill of the composition, which its host runs (Ask and Done only).
type Plugin struct {
	Bridge   *Bridge
	M        *portlink.Member
	Readings func(verb string, f Frame) []string // its host's readings for a call (its own semantic world's part)
	Report   func(report string) Frame           // its host's payload for a report (how long a wait is)
	// Told: what its rules did with each act, told to its host after it (the person's, and her own alike): the host
	// keeps its own state (a recipe's step) only by what was decided, never by what it was asked. Inside the lock.
	Told func(verb string, a Act)
}

// Act is what a plugin's rules did with one of its commands: done or refused, whether its host is to go on
// (advanced: the next step), and the reports it made.
type Act struct {
	Cmd                     string
	Done, Refused, Advanced bool
	Reports                 []string
}

// Proposal is one of her own ideas that somebody else must carry out: the host runs it and answers with Done.
type Proposal struct {
	Ticket Ticket
	Frame  Frame
}

// Said is something for her voice: a suggestion (a person decides), an alert, or a proposal of her own that nothing
// here can carry out (cannot: not silence; Why is no_plugin or ambiguous).
type Said struct {
	Kind        string // suggest | alert | cannot
	Deed, Class string
	Why         string
	Because     []string
}

// Note is a question her ontology could not answer, waiting for the model's turn.
type Note struct {
	Atom  string // why(humidity,high), short(food)
	Frame Frame
}

type Crossing struct {
	From, To, What, Cause string
	Proc                  *Procedure // a procedure's crossing, typed (What says the same for the log); nil for any other
}

// Procedure is what a procedure crossing says, for a host that follows procedures: never read out of What.
type Procedure struct {
	ID, Plugin string
	How        string // ProcBegins, ProcOver, ProcNotBegun or ProcWaitOver
	Class      string // ProcBegins: its class, as the link began it
	Wait       string // ProcWaitOver: the wait that is over
}

const (
	ProcBegins   = "begins"
	ProcOver     = "over"
	ProcNotBegun = "not_begun"
	ProcWaitOver = "wait_over"
)

// text is the journal line of the crossing, as the link has always written it.
func (p Procedure) text() string {
	switch p.How {
	case ProcBegins:
		return "procedure " + p.ID + " of " + p.Plugin + " begins (" + p.Class + ")"
	case ProcNotBegun:
		return "procedure " + p.ID + " did not begin"
	case ProcWaitOver:
		return "procedure " + p.ID + ": wait " + p.Wait + " is over"
	}
	return "procedure " + p.ID + " is over"
}

type proc struct {
	plugin, class string
	waits         int
	waiting       bool
}

func (p proc) wait() string {
	if !p.waiting {
		return ""
	}
	return fmt.Sprintf("w%d", p.waits)
}

// Link joins the director to what carries deeds out. Its methods may be called from any goroutine.
type Link struct {
	D       Director
	T       *Tables
	Plugins map[string]*Plugin
	// Reserved: names no plugin may take (Add): the home's own, when the link does not hold them itself.
	Reserved map[string]bool
	// World: the semantic world's readings for a question about the frame's place (at(..), level_is(..), part(..))
	World func(f Frame) []string
	// Carry: one of her own proposals for a skill its host runs. nil: such a proposal is journaled and dropped.
	Carry func(Proposal)
	// Say: a suggestion or an alert, for her voice
	Say func(Said)
	// Considered: what an edge told by Consider concluded when it was told late (owed: the director was busy, or
	// something was owed before it): its host's to say, as Consider's answer is. nil: journaled only.
	Considered func(f Frame, cause string, out []string)
	// Fired takes the rules each question to the director fired, in order (each ground, its %% sentence bound and
	// unbound, its probability, what it took and left), when the director can say them (a FiredDirector): her host's
	// narration of what her rules concluded, said in the step that asked (no narrator's call). nil: not asked for.
	Fired func(f Frame, cause string, fired []Fired)
	// Sentence: the director's %% sentence of a rule, by its name or a ground name, its slots not bound ("" none):
	// a host that keeps what a rule concluded keeps the rule and says it with this (Gate.Sentences sets it).
	Sentence func(rule string) string
	// Propose: the model's turn on a question the ontology left open: a deed on a class, or nothing
	Propose func(Note) (deed, class string, ok bool)
	Now     func() time.Time
	YesFor  time.Duration // how long a person's yes to a doubted deed may come (default two minutes)

	// Log takes each crossing as it happens (the host's own log). nil: they are kept in Journal (a test). With it
	// nothing grows: the link runs as long as the home does, and Context and Notes keep their last 64.
	Log func(Crossing)
	// Kept, when set, hears what a withdrawal may take back each time that changes (DoneDeeds), for her host to keep
	// across a restart and give back (RememberDone). Called inside the link's lock: keep it, nothing more.
	Kept func([]DoneDeed)

	Notes   []Note
	Context []string // what she concluded besides acts: causes, warnings, what stands (for her voice and the log)
	Journal []Crossing
	Beats   map[string]int

	mu      sync.Mutex
	procs   map[string]proc
	current map[string]string
	nproc   int
	tickets map[int]*ticket
	nticket int
	owes    []owed
	did     map[string][]personDeed // a plugin's class → the deeds a person asked for and she did on it, the latest last
	passes  map[string]pass         // a device's call her answer to everything there admitted (sweep.go AskAll)
}

func (l *Link) log(from, to, what, cause string) {
	l.cross(Crossing{From: from, To: to, What: what, Cause: cause})
}

// logProc writes a procedure's crossing: its line, and the procedure typed.
func (l *Link) logProc(p Procedure, cause string) {
	l.cross(Crossing{From: "link", To: "link", What: p.text(), Cause: cause, Proc: &p})
}

func (l *Link) cross(c Crossing) {
	if l.Log != nil {
		l.Log(c)
		if n := len(l.Context); n > 64 {
			l.Context = append([]string(nil), l.Context[n-64:]...)
		}
		if n := len(l.Notes); n > 64 {
			l.Notes = append([]Note(nil), l.Notes[n-64:]...)
		}
		return
	}
	l.Journal = append(l.Journal, c)
}

func (l *Link) now() time.Time {
	if l.Now != nil {
		return l.Now()
	}
	return time.Now()
}

func has(xs []string, x string) bool {
	for _, y := range xs {
		if y == x {
			return true
		}
	}
	return false
}

// atomic: a lower-case name, safe to put in an atom.
func atomic(s string) bool {
	for i, r := range s {
		if !(r >= 'a' && r <= 'z' || r == '_' || i > 0 && r >= '0' && r <= '9') {
			return false
		}
	}
	return s != ""
}

func person(role string) bool { return role == "owner" || role == "member" || role == "guest" }

// question puts one question to the director with the world's readings for its place.
func (l *Link) question(f Frame, cause string, atoms ...string) ([]string, error) {
	out, _, err := l.questionFired(f, cause, atoms...)
	return out, err
}

// questionFired: question, with the rules it fired when the director says them (a FiredDirector; none otherwise).
func (l *Link) questionFired(f Frame, cause string, atoms ...string) ([]string, []Fired, error) {
	l.beat("director")
	in := append([]string{}, atoms...)
	if l.World != nil {
		in = append(in, l.World(f)...)
	}
	l.log("link", "director", strings.Join(atoms, " "), cause)
	var out []string
	var fired []Fired
	var err error
	if fd, ok := l.D.(FiredDirector); ok {
		out, fired, err = fd.QuestionFired(in...)
	} else {
		out, err = l.D.Question(in...)
	}
	if errors.Is(err, ErrDirectorBusy) {
		l.log("director", "link", "busy: not asked", cause)
		return nil, nil, ErrDirectorBusy
	}
	if err != nil {
		l.log("director", "link", "FAILED: "+err.Error(), cause)
		return nil, nil, fmt.Errorf("%w: %v", ErrDirectorFailed, err)
	}
	var said []string // what the beat left, less the readings and the question itself
	for _, a := range out {
		if !has(in, a) {
			said = append(said, a)
		}
	}
	l.log("director", "link", strings.Join(said, " "), cause)
	if l.Fired != nil && len(fired) > 0 {
		l.Fired(f, cause, fired)
	}
	return out, fired, nil
}

// saidBy: the bound sentence of the rule among fired that produced atom ("" none).
func saidBy(fired []Fired, atom string) string {
	for _, x := range fired {
		for _, p := range x.Produce {
			if strings.ReplaceAll(p, " ", "") == atom {
				return x.Line
			}
		}
	}
	return ""
}

// ── a request ──

// Ask: one of a plugin's or a skill's verbs, with its slots, asked by a role. The verb is its deed on its class;
// the director answers. It runs nothing and waits for nothing.
//
//	go                      admitted
//	held, weigh left        admitted (Held): it was weighed and nothing spoke against it
//	held, doubt             a person: doubted, with the reasons, and a ticket a yes may release (Confirm);
//	                        anybody else: declined
//	turned_away             declined: not_allowed
//	no answer               declined: unmarked (the deed is not marked on that class), or cannot
//	the director failed     ErrDirectorFailed, and the outcome "failed"
//
// Device: its host says what one of a plugin's devices is, by its port's types (`ha_lamp`), as it learns of it. A
// verb over several kinds of device reads its deed and class from the called device's (the frame's "device"). typ ""
// forgets the device. A type its port does not have is refused.
func (l *Link) Device(plugin, name, typ string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	p := l.Plugins[plugin]
	if p == nil || p.Bridge == nil {
		return fmt.Errorf("device %s: no plugin %s", name, plugin)
	}
	b := p.Bridge
	if typ == "" {
		delete(b.Devices, name)
		return nil
	}
	if _, ok := b.Types[typ]; !ok {
		return fmt.Errorf("device %s: %s has no type %s in its port", name, plugin, typ)
	}
	if b.Devices == nil {
		b.Devices = map[string]string{}
	}
	b.Devices[name] = typ
	return nil
}

func (l *Link) Ask(role, plugin, verb string, slots Frame) (Ticket, Outcome, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.ask(role, plugin, verb, slots)
}

// offerOn: a verb over several kinds of thing, as it stands for the thing the frame names (its "device"): that
// kind's deed and class. known false: no thing is named, its kind was not declared, or that kind has no such deed.
func (b *Bridge) offerOn(o Offer, slots Frame) (x Offer, dev, typ string, known bool) {
	dev = slots["device"]
	typ = b.Devices[dev]
	x, known = o.For(typ, b.Types)
	return x, dev, typ, known
}

// Offered: the deed and the class that Ask would make of this verb with this frame, by the code Ask itself uses, and
// nothing asked: for a host that must know a deed's class before it asks (a step of its own before her director).
// ok false: Ask would make no deed of it as it stands: no such plugin, a verb the plugin does not offer (one of its
// own is no deed of hers), or a verb over several kinds of thing whose thing is not named or not declared. Who asks
// plays no part: whether that role may is Ask's answer.
func (l *Link) Offered(plugin, verb string, slots Frame) (deed, class string, ok bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	p := l.Plugins[plugin]
	if p == nil {
		return "", "", false
	}
	o, offered := p.Bridge.Offers[verb]
	if !offered {
		return "", "", false
	}
	if len(o.Kinds) > 0 {
		x, _, _, known := p.Bridge.offerOn(o, slots)
		if !known {
			return "", "", false
		}
		o = x
	}
	return o.Deed, o.Class, true
}

func (l *Link) ask(role, plugin, verb string, slots Frame) (Ticket, Outcome, error) {
	cause := fmt.Sprintf("%s: %s of %s", role, verb, plugin)
	p := l.Plugins[plugin]
	if p == nil {
		return Ticket{}, declined("no_plugin"), nil
	}
	if role == "" {
		l.log("nobody", "link", "declined at the port: no role", cause)
		return Ticket{}, declined("not_allowed"), nil
	}
	o, offered := p.Bridge.Offers[verb]
	if offered && role == Her && o.Hers != nil && !*o.Hers {
		l.log(role, "link", "declined: "+verb+" is a person's verb (the port's persons), never hers to ask", cause)
		return Ticket{}, Outcome{Status: "declined", Reason: "persons", Deed: o.Deed, Class: o.Class}, nil
	}
	if !offered {
		own, mine := p.Bridge.Own[verb]
		switch {
		case p.Bridge.Kind == "replays":
			l.log(role, "link", verb+" replays an earlier request: ask for that request itself", cause)
			return Ticket{}, declined("cannot"), nil
		case mine && own.Toward != "" && slots["force"] != "" && slots["force"] != "request":
			if _, led := p.Bridge.Offers[own.Toward]; !led {
				return Ticket{}, declined("cannot"), nil
			}
			t, o, err := l.ask(role, plugin, own.Toward, slots) // the deed it leads to, as it was said
			if err != nil || o.Status != "admitted" {
				l.log("link", role, verb+": a draft toward "+own.Toward+", said as "+slots["force"]+": "+o.Reason, cause)
				return Ticket{}, o, err
			}
			l.done(t, Outcome{Status: "dropped"}) // the director takes it as asked: the draft passes, the deed waits for its yes
			l.log(role, "link", verb+": a draft the director takes as asked, passed", cause)
			return Ticket{Role: role, Plugin: plugin, Verb: verb, Read: true}, Outcome{Status: "admitted"}, nil
		case p.Bridge.Kind == "reads" && p.Bridge.Verbs[verb], mine && own.Effects == "state":
			l.log(role, "link", verb+": no deed of hers, passed", cause)
			return Ticket{Role: role, Plugin: plugin, Verb: verb, Read: true}, Outcome{Status: "admitted"}, nil
		case mine:
			return Ticket{}, declined("held"), nil
		}
		return Ticket{}, declined("cannot"), nil
	}
	if len(o.Kinds) > 0 { // a deed for each kind of device: the called device's kind says which, never a guess
		x, dev, typ, known := p.Bridge.offerOn(o, slots)
		if !known {
			which := "no device is named"
			switch {
			case dev != "" && typ == "":
				which = dev + "'s kind was not declared"
			case dev != "":
				which = "a " + typ + " has none"
			}
			l.log(role, "link", fmt.Sprintf("declined: %s is a deed for each kind of device, and %s", verb, which), cause)
			out := declined("cannot")
			if typ != "" {
				out.Instead = p.Bridge.verbsOf(typ)
			}
			return Ticket{}, out, nil
		}
		o = x
	}
	f := Frame(slots).with("plugin", plugin)
	// The force of what was said (the frame's "force": what the interpreter took the person's turn to be). A request
	// is asked; anything else only mentions the deed, and the director says what becomes of that. An ontology that
	// does not know a mention answers nothing for it: declined, never carried out as if it had been asked.
	edge, force := fmt.Sprintf("asked(%s,%s)", o.Deed, o.Class), ""
	if x := f["force"]; x != "" && x != "request" {
		if !l.T.Preds["mentioned"] || !atomic(x) {
			l.log("link", role, "declined: said as "+x+", and the ontology knows no mention", cause)
			return Ticket{}, Outcome{Status: "declined", Reason: "left", Force: x, Deed: o.Deed, Class: o.Class}, nil
		}
		edge, force = fmt.Sprintf("mentioned(%s,%s)", o.Deed, o.Class), x
	}
	// A withdrawal after the deed. Said before anything was done, a withdrawal leaves the deed it names. Said when
	// what the person asked for is done already, it takes that back: the edge is then taken_back of the deed done,
	// and the director says what takes it back (activity: undoes, restores, final). Only when that is the very deed
	// this call names is the call a request for it; anything else stays a mention, and nothing is done.
	back := ""
	if d := l.toTakeBack(plugin+" "+o.Class, o.Deed); force == "withdrawal" && d != "" && l.T.Preds["taken_back"] {
		edge, back = fmt.Sprintf("taken_back(%s,%s)", d, o.Class), d
	}
	// The manner of a request (the frame's "manner"): asked again with no outcome of the first seen, or asked for a
	// while. The director says what that makes of the deed (activity: settles, piles, undoes, restores, final).
	manner := ""
	if force == "" && l.T.Preds["lent"] {
		switch f["manner"] {
		case "again":
			edge, manner = fmt.Sprintf("resent(%s,%s)", o.Deed, o.Class), "again"
		case "while":
			edge, manner = fmt.Sprintf("lent(%s,%s)", o.Deed, o.Class), "while"
		}
	}
	// Where the reading of a request comes from (the frame's "quote", her host's: were the interpreter's words for the
	// call found in the person's heard turn: "heard", or "none"). The ontology says what a reading is (nina-narratives
	// dialogue: requested | unquoted, one family over the deed and its class, PROV-O: derived from the heard turn by
	// a quotation, or only attributed to its interpreter). A request heard is told with requested(D, K) beside its
	// edge; one with none, as a mention of its deed said as a request, with unquoted(D, K): the rules say what becomes
	// of it. A frame with no quote (a button, a routine, a task's step) has neither; nor has an ontology without them.
	reading := ""
	if q := f["quote"]; force == "" && back == "" && (q == "heard" || q == "none") && l.T.Preds["requested"] && l.T.Preds["unquoted"] && l.T.Preds["mentioned"] {
		reading = fmt.Sprintf("requested(%s,%s)", o.Deed, o.Class)
		if q == "none" {
			edge, force, manner = fmt.Sprintf("mentioned(%s,%s)", o.Deed, o.Class), "request", ""
			reading = fmt.Sprintf("unquoted(%s,%s)", o.Deed, o.Class)
		}
	}
	if force == "" && back == "" && manner == "" { // admitted already: asked once for everything there (sweep.go)
		if t, ok := l.passed(role, plugin, verb, o, f, cause); ok {
			return t, Outcome{Status: "admitted", Deed: o.Deed, Class: o.Class}, nil
		}
	}
	err := l.flush() // what she is owed comes first: the answer may depend on it
	var out []string
	var fired []Fired
	if err == nil {
		atoms := []string{edge}
		if force != "" && back == "" {
			atoms = append(atoms, fmt.Sprintf("saying(%s)", force))
		}
		if reading != "" {
			atoms = append(atoms, reading)
		}
		out, fired, err = l.questionFired(f, cause, append(atoms, fmt.Sprintf("asker(%s)", role))...)
	}
	if errors.Is(err, ErrDirectorBusy) {
		return Ticket{}, Outcome{Status: "busy", Reason: "director_busy", Deed: o.Deed, Class: o.Class}, ErrDirectorBusy
	}
	if err != nil {
		return Ticket{}, Outcome{Status: "failed", Reason: "director_failed", Deed: o.Deed, Class: o.Class}, err
	}
	l.keep(out)
	dk := fmt.Sprintf("(%s,%s)", o.Deed, o.Class)
	// What was not said as a request is one all the same when the director makes it one: a withdrawal after the deed
	// whose taking back is this deed, or a statement that gives itself to take note of (agency: heed). Then it goes
	// the usual way below. The director's own word that it is left or waits stands before that.
	if force != "" && !has(out, "left"+dk) && !has(out, "deferred"+dk) &&
		(has(out, "go"+dk) || has(out, "held"+dk) || has(out, "turned_away"+dk)) {
		l.log("link", role, "said as "+force+", and the director takes it as asked", cause)
		force = ""
	}
	t := &ticket{Ticket: Ticket{Role: role, Plugin: plugin, Verb: verb, Deed: o.Deed, Class: o.Class}, f: f, takes: back}
	switch {
	case force != "" && has(out, "deferred"+dk):
		l.log("link", role, "not asked: it waits for what it depends on", cause)
		return Ticket{}, Outcome{Status: "declined", Reason: "deferred", Force: force, Deed: o.Deed, Class: o.Class}, nil
	case force != "":
		l.log("link", role, "not asked: said as "+force, cause)
		return Ticket{}, Outcome{Status: "declined", Reason: "left", Force: force, Deed: o.Deed, Class: o.Class}, nil
	case has(out, "turned_away"+dk):
		return Ticket{}, Outcome{Status: "declined", Reason: "not_allowed", Deed: o.Deed, Class: o.Class}, nil
	case manner == "again" && has(out, "not_twice"+dk):
		l.log("link", role, "declined: it may have happened already, and twice would be more", cause)
		return Ticket{}, Outcome{Status: "declined", Reason: "not_twice", Deed: o.Deed, Class: o.Class}, nil
	case manner == "while" && has(out, "for_good"+dk):
		l.log("link", role, "declined: for a while, and nothing takes it back", cause)
		return Ticket{}, Outcome{Status: "declined", Reason: "for_good", Deed: o.Deed, Class: o.Class}, nil
	case has(out, "doubt"+dk):
		var because []string
		for _, a := range out {
			if predOf(a) == "because" {
				because = append(because, a)
			}
		}
		if !person(role) {
			l.log("link", role, "declined: doubted, and no person asked", cause)
			return Ticket{}, Outcome{Status: "declined", Reason: "doubted", Because: because, Deed: o.Deed, Class: o.Class}, nil
		}
		wait := l.YesFor
		if wait == 0 {
			wait = 2 * time.Minute
		}
		t.Held, t.Doubted, t.Expires = true, true, l.now().Add(wait)
		l.file(t)
		return t.Ticket, Outcome{Status: "doubted", Reason: "doubted", Because: because, Deed: o.Deed, Class: o.Class, Said: saidBy(fired, "doubt"+dk)}, nil
	case has(out, "go"+dk):
	case has(out, "held"+dk) && has(out, "weigh"+dk):
		t.Held = true
	default:
		reason := "cannot"
		if k := [2]string{o.Deed, o.Class}; l.T.Applying[k] && !l.T.Mild[k] && !l.T.Lasting[k] {
			reason = "unmarked"
		}
		l.log("link", role, "declined: no answer ("+reason+")", cause)
		return Ticket{}, Outcome{Status: "declined", Reason: reason, Deed: o.Deed, Class: o.Class}, nil
	}
	owed := ""
	if manner == "while" {
		// what is owed when the time is up: the deed that takes it back, as a verb of the same plugin. With none
		// (or when it is to be put back to what it was, which nothing here can do yet) it is not done for a while
		// at all: done and never taken back would be another deed than the one asked for.
		for _, a := range out {
			if e, ok := strings.CutPrefix(a, "owed("); ok && strings.HasSuffix(e, ","+o.Class+")") {
				owed, _ = verbFor(p.Bridge, l.T, strings.TrimSuffix(e, ","+o.Class+")"), o.Class, f)
			}
		}
		if owed == "" {
			l.log("link", role, "declined: for a while, and no way back is known", cause)
			return Ticket{}, Outcome{Status: "declined", Reason: "no_way_back", Deed: o.Deed, Class: o.Class}, nil
		}
	}
	l.file(t)
	l.open(t)
	return t.Ticket, Outcome{Status: "admitted", Owed: owed, Deed: o.Deed, Class: o.Class}, nil
}

func (l *Link) file(t *ticket) {
	if l.tickets == nil {
		l.tickets = map[int]*ticket{}
	}
	l.nticket++
	t.ID = l.nticket
	l.tickets[t.ID] = t
}

// open: an admitted request. A begin of a procedure begins it here, before anything runs, so that what the plugin
// reports during the act is already tied to it.
func (l *Link) open(t *ticket) {
	if l.procs == nil {
		l.procs, l.current = map[string]proc{}, map[string]string{}
	}
	switch {
	case t.Deed == "begin" && l.T.within(t.Class, "procedure"):
		t.prev = l.current[t.Plugin]
		l.nproc++
		t.began = fmt.Sprintf("p%d", l.nproc)
		l.procs[t.began], l.current[t.Plugin] = proc{plugin: t.Plugin, class: t.Class}, t.began
		t.Proc = t.began
		l.logProc(Procedure{ID: t.began, Plugin: t.Plugin, How: ProcBegins, Class: t.Class}, "")
	case t.f["for"] != "":
		t.Proc = t.f["for"]
	default:
		t.Proc = l.current[t.Plugin]
	}
	l.tickets[t.ID].Ticket = t.Ticket
}

// Confirm: a person's yes to a doubted deed. It releases only that request, only while it has not expired, and only
// for a role that may ask it. What spoke against it may have changed since: the yes is to what she said then.
func (l *Link) Confirm(t Ticket, role string) (Ticket, Outcome, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	tk := l.tickets[t.ID]
	cause := fmt.Sprintf("%s: yes to %s on a %s (ticket %d)", role, t.Deed, t.Class, t.ID)
	switch {
	case tk == nil || !tk.Doubted:
		l.log(role, "link", "declined: no such doubted request", cause)
		return Ticket{}, declined("cannot"), nil
	case l.now().After(tk.Expires):
		delete(l.tickets, tk.ID)
		l.log(role, "link", "declined: the yes came too late", cause)
		return Ticket{}, Outcome{Status: "expired", Reason: "expired", Deed: tk.Deed, Class: tk.Class}, nil
	case !person(role) || !l.T.Allowed[[3]string{role, tk.Deed, tk.Class}]:
		l.log(role, "link", "declined: not allowed", cause)
		return Ticket{}, declined("not_allowed"), nil
	}
	tk.Doubted, tk.Role = false, role
	l.open(tk)
	l.log(role, "link", "released by a yes", cause)
	return tk.Ticket, Outcome{Status: "admitted", Deed: tk.Deed, Class: tk.Class}, nil
}

// Done: what became of the ticket's act. confirmed: it happened, and the director hears noted(deed, class). sent: it
// was asked of a device, and nothing is noted until Confirmed says a reading showed it. unknown: it may have happened
// and nothing will ever say (a newer act took its place, its time ran out, what could have shown it cannot be read):
// the ticket is closed as a sent one that no reading will confirm. Nothing is noted, and nothing is undone either: a
// procedure the request began is left as it is, since to undo it would say that it did not begin, and a person's deed
// stays theirs to take back, sent before or not. Anything else: it did not happen, and a procedure the request began
// is undone. A second Done, and one for a ticket that is not open, do nothing. expired is not proof that nothing
// happened: only that she was never told.
func (l *Link) Done(t Ticket, o Outcome) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.done(t, o)
}

func (l *Link) done(t Ticket, o Outcome) error {
	if t.Read {
		return nil
	}
	cause := fmt.Sprintf("%s: %s on a %s (ticket %d)", t.Role, t.Deed, t.Class, t.ID)
	tk := l.tickets[t.ID]
	if tk == nil || tk.Doubted {
		l.log("link", "link", fmt.Sprintf("ticket %d is not open: nothing is done", t.ID), cause)
		return nil
	}
	switch o.Status {
	case "sent":
		tk.sent = true
		l.didIt(tk)
		l.log("link", "link", fmt.Sprintf("ticket %d: sent, not yet confirmed", t.ID), cause)
		return nil
	case "confirmed":
		delete(l.tickets, tk.ID)
		return l.happened(tk, cause)
	case "unknown":
		delete(l.tickets, tk.ID)
		if !tk.sent { // a sent one is kept already, once
			l.didIt(tk)
		}
		l.log("link", "link", fmt.Sprintf("ticket %d: not known, and closed", t.ID), cause)
		return nil
	}
	delete(l.tickets, tk.ID)
	if tk.began != "" {
		l.unbegin(tk)
		l.logProc(Procedure{ID: tk.began, Plugin: tk.Plugin, How: ProcNotBegun}, cause)
	}
	return nil
}

// unbegin takes back a procedure that did not begin. The plugin's current one changes only if this was it: then it is
// the one before it, if that is still open. A begin after this one now follows the one before it: else its own failure
// would bring back one that never began, or lose one that is open.
func (l *Link) unbegin(tk *ticket) {
	delete(l.procs, tk.began)
	for _, x := range l.tickets {
		if x.prev == tk.began {
			x.prev = tk.prev
		}
	}
	if l.current[tk.Plugin] != tk.began {
		return
	}
	if _, open := l.procs[tk.prev]; open {
		l.current[tk.Plugin] = tk.prev
	} else {
		delete(l.current, tk.Plugin)
	}
}

// beat counts a beat of the director's or a plugin's.
func (l *Link) beat(of string) {
	if l.Beats == nil {
		l.Beats = map[string]int{}
	}
	l.Beats[of]++
}

// Confirmed: a reading showed that a sent act happened.
func (l *Link) Confirmed(t Ticket) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	tk := l.tickets[t.ID]
	if tk == nil || !tk.sent {
		l.log("link", "link", fmt.Sprintf("ticket %d was not sent and open: nothing is noted", t.ID), "")
		return nil
	}
	delete(l.tickets, tk.ID)
	return l.happened(tk, fmt.Sprintf("%s: %s on a %s (ticket %d), confirmed by a reading", t.Role, t.Deed, t.Class, t.ID))
}

// didIt keeps the deeds carried out on a plugin's class when a person asked for them: theirs to take back with a
// word (ask: a withdrawal after the deed), each once. A withdrawal's own deed marks the one it took back, and is kept
// too (a withdrawal of the withdrawal takes that back). Sent counts: what went to a device may well have been done.
// A deed of her own, or of a routine, is nobody's request to withdraw, and what was asked before it is past taking back.
func (l *Link) didIt(tk *ticket) {
	if l.did == nil {
		l.did = map[string][]personDeed{}
	}
	k := tk.Plugin + " " + tk.Class
	if !person(tk.Role) {
		if _, had := l.did[k]; had {
			delete(l.did, k)
			l.kept()
		}
		return
	}
	ds := l.did[k]
	if tk.takes != "" {
		for i := len(ds) - 1; i >= 0; i-- {
			if !ds[i].back && ds[i].deed == tk.takes {
				ds[i].back = true
				break
			}
		}
	}
	ds = append(ds, personDeed{deed: tk.Deed})
	if len(ds) > keptDeeds {
		ds = ds[len(ds)-keptDeeds:]
	}
	l.did[k] = ds
	l.kept()
}

// kept tells her host what a withdrawal may take back now (Link.Kept), inside the lock.
func (l *Link) kept() {
	if l.Kept != nil {
		l.Kept(l.doneDeeds())
	}
}

// toTakeBack: the deed on a plugin's class a withdrawal of deed takes back: the latest a person asked for, not taken
// back yet, and not that deed itself ("" none).
func (l *Link) toTakeBack(k, deed string) string {
	ds := l.did[k]
	for i := len(ds) - 1; i >= 0; i-- {
		if !ds[i].back && ds[i].deed != deed {
			return ds[i].deed
		}
	}
	return ""
}

// happened: the deed was done: the procedure it ends is over, the wait it ends is closed, and the director hears it.
func (l *Link) happened(tk *ticket, cause string) error {
	switch tk.Deed {
	case "end":
		if _, on := l.procs[tk.Proc]; on {
			delete(l.procs, tk.Proc)
			if l.current[tk.Plugin] == tk.Proc {
				delete(l.current, tk.Plugin)
			}
			l.logProc(Procedure{ID: tk.Proc, Plugin: tk.Plugin, How: ProcOver}, cause)
		}
	case "resume":
		if p, on := l.procs[tk.Proc]; on && p.waiting {
			l.logProc(Procedure{ID: tk.Proc, Plugin: tk.Plugin, How: ProcWaitOver, Wait: p.wait()}, cause)
			p.waiting = false
			l.procs[tk.Proc] = p
		}
	}
	if !tk.sent { // a sent one was kept when it was sent: each deed is theirs to take back once
		l.didIt(tk)
	}
	_, err := l.tell(tk.f.with("for", tk.Proc), cause, fmt.Sprintf("noted(%s,%s)", tk.Deed, tk.Class))
	return err
}

// ── what the world and the plugins tell her ──

// Tell gives the director one of the world's edges (became(..), joined(..), ahead(..), short(..), differ(..)) about
// the frame's place, and acts on what she concludes. → the director's conclusions.
func (l *Link) Tell(f Frame, atoms ...string) ([]string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.tell(f, "the world", atoms...)
}

// Consider tells the director an edge as Tell does, and returns what it concludes, but carries none of her own
// proposals out: each propose(D,K) among them is her host's to say (an offer to the person, whose yes is then a
// request like any other), journaled as a crossing "not carried out: its host says it". Suggestions and alerts go
// to Say as with Tell. Owed (the director busy, or something owed before it): nil now, and what it concludes when
// told goes to Considered.
func (l *Link) Consider(f Frame, atoms ...string) ([]string, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if f == nil {
		f = Frame{}
	}
	if len(l.owes) > 0 {
		l.owes = append(l.owes, owed{f, "the world", atoms, true})
		return nil, nil
	}
	out, err := l.toldAs(f, "the world", false, atoms...)
	if errors.Is(err, ErrDirectorBusy) {
		l.owes = append(l.owes, owed{f, "the world", atoms, true})
		return nil, nil
	}
	return out, err
}

func (l *Link) keep(out []string) {
	for _, a := range out {
		for _, p := range []string{"cause(", "carried(", "foreseen(", "threatened(", "next_up(", "stands(", "overruled(", "unsure(", "wanted_for(", "because", "alert("} {
			if strings.HasPrefix(a, p) {
				l.Context = append(l.Context, a)
			}
		}
	}
}

// tell: nothing is told before what she is already owed. When she is busy it is owed too (no error: it will be told).
func (l *Link) tell(f Frame, cause string, atoms ...string) ([]string, error) {
	if f == nil {
		f = Frame{}
	}
	if len(l.owes) > 0 {
		l.owes = append(l.owes, owed{f: f, cause: cause, atoms: atoms})
		return nil, nil
	}
	out, err := l.told(f, cause, atoms...)
	if errors.Is(err, ErrDirectorBusy) {
		l.owes = append(l.owes, owed{f: f, cause: cause, atoms: atoms})
		return nil, nil
	}
	return out, err
}

// Flush tells the director what she is owed (the host calls it at each beat). ErrDirectorBusy: the rest waits.
func (l *Link) Flush() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.flush()
}

// flush: one that fails is told as failed and dropped (trying it again cannot help); the others are still told. What
// comes up meanwhile is owed behind them.
func (l *Link) flush() (err error) {
	for len(l.owes) > 0 {
		o := l.owes[0]
		out, e := l.toldAs(o.f, o.cause+" (told late)", !o.held, o.atoms...)
		if errors.Is(e, ErrDirectorBusy) {
			return e
		}
		if o.held && e == nil && l.Considered != nil {
			l.Considered(o.f, o.cause+" (told late)", out)
		}
		l.owes = l.owes[1:]
		if e != nil && err == nil {
			err = e
		}
	}
	return err
}

// Owed is how many things the director has still to be told.
func (l *Link) Owed() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.owes)
}

func (l *Link) told(f Frame, cause string, atoms ...string) ([]string, error) {
	return l.toldAs(f, cause, true, atoms...)
}

// toldAs: told; carry false: her own proposals are not carried out (Consider), only journaled.
func (l *Link) toldAs(f Frame, cause string, carry bool, atoms ...string) ([]string, error) {
	out, err := l.question(f, cause, atoms...)
	if err != nil {
		return nil, err
	}
	l.keep(out)
	var because []string
	explained := false
	for _, a := range out {
		switch p := predOf(a); p {
		case "because", "because_from": // what the prefix "because" read: both of hers that start so
			because = append(because, a)
		case "cause", "carried", "idea", "propose", "suggest":
			explained = true
		}
	}
	seen := map[string]bool{}
	for _, a := range out {
		x, _ := dagent.ParseTerm(a)
		two := len(x.Args) == 2
		switch {
		case seen[a]: // two equal conclusions in one beat are one
		case two && x.Pred == "propose" && !carry:
			l.log("link", "host", "not carried out: its host says it: "+a, cause)
		case two && x.Pred == "propose":
			if err := l.hers(x.Args[0], x.Args[1], f, cause, because); err != nil {
				return out, err
			}
		case two && x.Pred == "suggest":
			l.say(Said{Kind: "suggest", Deed: x.Args[0], Class: x.Args[1], Because: because})
		case x.Pred == "alert" && len(x.Args) > 0:
			l.say(Said{Kind: "alert", Because: []string{a}})
		case (x.Pred == "why" || x.Pred == "short") && len(x.Args) > 0 && !explained:
			l.Notes = append(l.Notes, Note{Atom: a, Frame: f})
			l.log("link", "model", a, "nothing she knows explains it")
		}
		seen[a] = true
	}
	return out, nil
}

func (l *Link) say(s Said) {
	l.log("link", "voice", strings.TrimSpace(s.Kind+" "+s.Deed+" "+s.Class), strings.Join(s.Because, " "))
	if l.Say != nil {
		l.Say(s)
	}
}

// offering: the one plugin offering the deed on the class (or on a class above it); the frame's procedure names it.
func (l *Link) offering(deed, class string, f Frame) (string, string, string) {
	find := func(only string) (who, verb []string, why string) {
		for _, name := range sorted(l.Plugins) {
			if only != "" && name != only {
				continue
			}
			v, no := verbFor(l.Plugins[name].Bridge, l.T, deed, class, f)
			switch {
			case v != "":
				who, verb = append(who, name), append(verb, v)
			case no == "ambiguous": // it offers the deed, and the frame does not say by which verb
				why = no
			}
		}
		return
	}
	var who, verb []string
	why := ""
	if p, ok := l.procs[f["for"]]; ok { // a deed on the procedure itself goes to the plugin that owns it
		who, verb, why = find(p.plugin)
	}
	if len(who) == 0 && why == "" {
		who, verb, why = find("")
	}
	switch {
	case len(who) > 1 || why != "":
		return "", "", "ambiguous"
	case len(who) == 0:
		return "", "", "no_plugin"
	}
	return who[0], verb[0], ""
}

// hers: one of her own proposals. The director has decided: there is no second question. The member's own rules
// still decide whether it can be done; their refusal is final.
func (l *Link) hers(deed, class string, f Frame, cause string, because []string) error {
	plugin, verb, why := l.offering(deed, class, f)
	if plugin == "" {
		l.log("link", "nobody", fmt.Sprintf("her own: %s on a %s: %s", deed, class, why), cause)
		l.say(Said{Kind: "cannot", Deed: deed, Class: class, Why: why, Because: because})
		return nil
	}
	o := l.Plugins[plugin].Bridge.Offers[verb]
	missing := ""
	if len(o.Takes) == 0 && (l.T.which(deed, class) || l.T.which(o.Deed, o.Class)) {
		missing = "what" // which one? The verb has no place to be told, and its default is not hers to take
	}
	for _, slot := range sorted(o.Takes) {
		v := strings.TrimSpace(f[o.Takes[slot]])
		if v == "" {
			missing = o.Takes[slot]
			break
		}
		f = f.with(slot, v)
	}
	if missing != "" {
		l.log("link", "nobody", fmt.Sprintf("her own: %s on a %s by %s %s: no %s", deed, class, plugin, verb, missing), cause)
		l.say(Said{Kind: "cannot", Deed: deed, Class: class, Why: "no " + missing, Because: because})
		return nil
	}
	t := &ticket{Ticket: Ticket{Role: Her, Plugin: plugin, Verb: verb, Deed: deed, Class: class}, f: f.with("plugin", plugin)}
	l.file(t)
	l.open(t)
	l.log("link", plugin, "her own: "+verb, cause)
	p := l.Plugins[plugin]
	if p.M == nil {
		if l.Carry == nil {
			delete(l.tickets, t.ID)
			l.log("link", "nobody", "no host carries proposals out: dropped", cause)
			return nil
		}
		l.Carry(Proposal{Ticket: t.Ticket, Frame: t.f})
		return nil
	}
	out, err := l.run(p, p.Bridge.Offers[verb].Cmd, verb, t.f, cause)
	if err != nil {
		l.done(t.Ticket, Outcome{Status: "failed"})
		return err
	}
	return l.done(t.Ticket, out)
}

// run: one of a plugin's commands on its own runtime: its rules decide; its reports go to her.
func (l *Link) run(p *Plugin, cmd, verb string, f Frame, cause string) (o Outcome, err error) {
	in := []string{"cmd(" + cmd + ")"}
	name := p.Bridge.Plugin
	defer func() {
		if e := recover(); e != nil {
			o, err = Outcome{}, fmt.Errorf("%s's host panicked: %v", name, e)
		}
	}()
	if p.Readings != nil {
		in = append(in, p.Readings(verb, f)...)
	}
	l.beat(name)
	l.log("link", name, verb, cause)
	before, err := p.M.Counts()
	if err != nil {
		return Outcome{}, err
	}
	_, st, err := p.M.Beat(in...)
	if err != nil {
		return Outcome{}, err
	}
	take := append(append([]string{}, in...), "done("+cmd+")", "refused("+cmd+")", "advanced")
	var reports []string
	for _, r := range sorted(p.Bridge.Reports) {
		take = append(take, r)
		if st[r] > before[r] {
			reports = append(reports, r)
		}
	}
	if _, err := p.M.Take(take...); err != nil {
		return Outcome{}, err
	}
	o = Outcome{Status: "declined", Reason: "refused"}
	if st["done("+cmd+")"] > 0 {
		o = Outcome{Status: "confirmed"}
	}
	l.log(name, "link", o.Status, verb)
	if p.Told != nil {
		p.Told(verb, Act{Cmd: cmd, Done: st["done("+cmd+")"] > 0, Refused: st["refused("+cmd+")"] > 0,
			Advanced: st["advanced"] > 0, Reports: append([]string{}, reports...)})
	}
	id := l.current[name]
	for _, r := range reports {
		m := p.Bridge.Reports[r]
		fr := f.with("for", id)
		if p.Report != nil {
			about, has := fr["for"]
			for k, v := range p.Report(r) {
				fr[k] = v
			}
			if delete(fr, "for"); has { // the link's own, whatever the report says: which procedure it is about
				fr["for"] = about
			}
		}
		if m.Waits && id != "" {
			pr := l.procs[id]
			pr.waits, pr.waiting = pr.waits+1, true
			l.procs[id] = pr
			fr["wait"] = pr.wait()
		}
		l.log(name, "link", "reports "+r, verb)
		atoms := append(append([]string{}, m.Edges...), m.Readings...)
		if len(m.Noted) == 2 {
			atoms = append(atoms, fmt.Sprintf("noted(%s,%s)", m.Noted[0], m.Noted[1]))
			if m.Noted[0] == "end" && id != "" { // it ended by itself
				delete(l.procs, id)
				delete(l.current, name)
				l.logProc(Procedure{ID: id, Plugin: name, How: ProcOver}, r)
			}
		}
		if len(m.Idea) == 2 {
			atoms = append(atoms, fmt.Sprintf("idea(%s,%s)", m.Idea[0], m.Idea[1]))
		}
		if len(atoms) > 0 {
			if _, err := l.tell(fr, name+": "+r, atoms...); err != nil {
				return o, err
			}
		}
	}
	return o, nil
}

// Person: a request for a plugin the link runs itself: Ask, the act, Done.
func (l *Link) Person(role, plugin, verb string, f Frame) (Outcome, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	t, o, err := l.ask(role, plugin, verb, f)
	if errors.Is(err, ErrDirectorFailed) || errors.Is(err, ErrDirectorBusy) {
		return o, nil
	}
	if err != nil || o.Status != "admitted" {
		return o, err
	}
	return l.carry(t)
}

// Go: carry out a ticket of a plugin the link runs (after Ask, or after a yes released it).
func (l *Link) Go(t Ticket) (Outcome, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.carry(t)
}

func (l *Link) carry(t Ticket) (Outcome, error) {
	p := l.Plugins[t.Plugin]
	if p == nil || p.M == nil {
		return declined("no_plugin"), fmt.Errorf("%s is not a plugin the link runs: its host carries the deed out and calls Done", t.Plugin)
	}
	cause := fmt.Sprintf("%s: %s of %s", t.Role, t.Verb, t.Plugin)
	var f Frame
	cmd := p.Bridge.Own[t.Verb].Cmd
	if !t.Read {
		tk := l.tickets[t.ID]
		if tk == nil || tk.Doubted {
			return declined("cannot"), nil
		}
		f, cmd = tk.f, p.Bridge.Offers[t.Verb].Cmd
	}
	o, err := l.run(p, cmd, t.Verb, f.with("for", l.current[t.Plugin]), cause)
	if err != nil {
		l.done(t, Outcome{Status: "failed"})
		return o, err
	}
	o.Deed, o.Class = t.Deed, t.Class
	return o, l.done(t, o)
}

// WaitOver: what a procedure waited on is over (its timer rang). The host names the procedure and the wait the timer
// was started for: only a wait that is still that procedure's open one reaches the director.
func (l *Link) WaitOver(procID, wait string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	p, on := l.procs[procID]
	if !on || p.wait() == "" || p.wait() != wait {
		l.log("timers", "link", fmt.Sprintf("a ring for %s of %s, which is over: nothing is told", wait, procID), "")
		return nil
	}
	_, err := l.tell(Frame{"for": procID}, "the wait "+wait+" of "+procID+" is over", fmt.Sprintf("over_for(%s)", p.class))
	return err
}

// NextSlot is the model's turn on what the ontology left open. Its proposal is hers (an idea): the director decides
// whether she does it or asks. The link is not held while the model thinks.
func (l *Link) NextSlot() error {
	l.mu.Lock()
	notes, propose := l.Notes, l.Propose
	l.Notes = nil
	l.mu.Unlock()
	var first error
	for _, n := range notes {
		if propose == nil {
			continue
		}
		var deed, class string
		var ok bool
		func() {
			defer func() { recover() }()
			deed, class, ok = propose(n)
		}()
		l.mu.Lock()
		if !ok {
			l.log("model", "link", "passed over: "+n.Atom, "")
		} else if !l.T.Applying[[2]string{deed, class}] {
			l.log("model", "link", fmt.Sprintf("proposed %s on a %s, which makes no sense: dropped", deed, class), n.Atom)
		} else if _, err := l.tell(n.Frame, "the model, on "+n.Atom, fmt.Sprintf("idea(%s,%s)", deed, class)); err != nil && first == nil {
			first = err
		}
		l.mu.Unlock()
	}
	return first
}

func sortStrings(xs []string) {
	for i := 1; i < len(xs); i++ {
		for j := i; j > 0 && xs[j] < xs[j-1]; j-- {
			xs[j], xs[j-1] = xs[j-1], xs[j]
		}
	}
}
