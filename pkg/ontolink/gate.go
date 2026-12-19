package ontolink

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/metis-lang-dev/metis-runtime/pkg/dagent"
	"github.com/metis-lang-dev/metis-runtime/pkg/metishome"
)

// Gate is the link as metishome's gate: each call is asked of the composition's own director before its package's
// rules see it, and the link hears how it ended. Its methods are called with the service's lock held, so the link's
// own methods that question the director (Ask, Done, Tell, Flush…) must not be called beside it: a link has one host.
type Gate struct {
	L *Link
	// As is the role a request is asked as; nil: the role the caller gave. For now everybody is the owner (Everybody:
	// the user, 2026-12-01, until there is a security ontology). Where a request came from is journaled either way.
	As func(metishome.Request) string
	// Owed is told what a request admitted for a while owes when its time is up: the plugin's verb that takes it
	// back. The host keeps it (a time and a stored call); nil: nobody would, so nothing is done for a while.
	Owed func(q metishome.Request, verb string)

	sent []sentTicket // asked of a device, and no reading has shown it yet
}

type sentTicket struct {
	t    Ticket
	rule string // the rule that did it, with the device it chose
	at   time.Time
}

// Everybody asks as the owner.
func Everybody(metishome.Request) string { return "owner" }

var _ metishome.DirectorGate = (*Gate)(nil)
var _ metishome.Confirmer = (*Gate)(nil)

// routing are the director's own predicates (director_domain). An ontology with one of them would let a question
// touch the routing.
var routing = []string{"active", "inactive", "attention", "sent", "pending", "fresh", "rerouted", "seen", "idle",
	"wake", "sleep", "forward", "ask", "ended"}

// NewGate: the link's director is the service's (Attach sets it).
func NewGate(l *Link) (*Gate, error) {
	if len(l.T.Preds) == 0 {
		return nil, fmt.Errorf("ontolink: no predicate of the ontology is known")
	}
	for _, p := range routing {
		if l.T.Preds[p] {
			return nil, fmt.Errorf("ontolink: %s is the director's routing, and the ontology's too", p)
		}
	}
	return &Gate{L: l}, nil
}

type attached struct {
	ask   metishome.Asker
	fired metishome.FiredAsker // in place of ask, when the service gives it
	owns  func(string) bool
}

func (a attached) Question(atoms ...string) ([]string, error) {
	if a.fired != nil {
		return a.fired(a.owns, keeps, nil, atoms...)
	}
	return a.ask(a.owns, keeps, atoms...)
}

// QuestionFired: Question, with the rules its beat fired (a FiredDirector).
func (a attached) QuestionFired(atoms ...string) ([]string, []Fired, error) {
	if a.fired == nil {
		out, err := a.ask(a.owns, keeps, atoms...)
		return out, nil, err
	}
	var fired []Fired
	out, err := a.fired(a.owns, keeps, func(rows []dagent.TraceRow) { fired = rows }, atoms...)
	return out, fired, err
}

func (g *Gate) Attach(ask metishome.Asker) {
	g.L.D = attached{ask: ask, owns: g.owns}
}

// AttachFired: Attach, the director's questions saying the rules they fired too (metishome FiredAttacher).
func (g *Gate) AttachFired(ask metishome.FiredAsker) {
	g.L.D = attached{fired: ask, owns: g.owns}
}

// Sentences: the director's sentence of a rule, by name, to the link (metishome Sentencer).
func (g *Gate) Sentences(s func(rule string) string) { g.L.Sentence = s }

// Owns: the atom is the ontology's, the gate's to put in, read and take away (metishome Owner).
func (g *Gate) Owns(atom string) bool { return g.owns(atom) }

func (g *Gate) owns(atom string) bool {
	n, _, _ := strings.Cut(atom, "(")
	return g.L.T.Preds[n]
}

// Beat tells the director what it is owed, and closes a sent act no reading has shown in metishome.GateWait: not as
// done, and not as proof that it was not.
func (g *Gate) Beat() error {
	now, still := g.L.now(), g.sent[:0]
	var first error
	for _, s := range g.sent {
		if now.Sub(s.at) < metishome.GateWait {
			still = append(still, s)
		} else if err := g.L.Done(s.t, Outcome{Status: "expired"}); err != nil && first == nil {
			first = err
		}
	}
	g.sent = still
	if err := g.L.Flush(); err != nil && first == nil {
		first = err
	}
	return first
}

func (g *Gate) Ask(q metishome.Request) (metishome.Verdict, error) {
	role := q.Role
	if g.As != nil {
		role = g.As(q)
	}
	g.L.Note(fmt.Sprintf("%s %s came from %q, asked as %q", q.Domain, q.Verb, q.Role, role), q.ID)
	f := Frame{}
	for k, v := range q.Args {
		if v != nil {
			f[k] = fmt.Sprint(v)
		}
	}
	if t, ok := g.L.replayed(role, q.Domain, q.Verb, q.ID); ok {
		return metishome.Verdict{OK: true, Token: t}, nil
	}
	if f["manner"] == "while" && g.Owed == nil { // nobody here would take it back
		return metishome.Verdict{Text: declinedText(Outcome{Reason: "no_way_back"}), Instead: leftSo(q)}, nil
	}
	t, o, err := g.L.Ask(role, q.Domain, q.Verb, f)
	if err != nil {
		return metishome.Verdict{}, err
	}
	switch o.Status {
	case "admitted":
		if o.Owed != "" && g.Owed != nil {
			g.Owed(q, o.Owed)
		}
		return metishome.Verdict{OK: true, Token: t}, nil
	case "doubted":
		return metishome.Verdict{Token: t, Until: t.Expires, Text: o.Asking()}, nil
	}
	if o.Reason == "no_way_back" { // the person is asked whether to do it and leave it so
		return metishome.Verdict{Text: declinedText(o), Instead: leftSo(q)}, nil
	}
	return metishome.Verdict{Text: declinedText(o)}, nil
}

// LeftSo: what the person is asked about a request for a while that nothing would take back (Verdict.Instead), from
// its words as a deed ("set the timer: minutes “20”"): done and left so.
func LeftSo(what string) string { return what + ", and leave it so (nothing takes it back)" }

// leftSo: a request asked for a while, as done and left so (its manner and its time dropped): what the person is asked
// about when nothing would take it back.
func leftSo(q metishome.Request) *metishome.Request {
	args := make(map[string]any, len(q.Args))
	for k, v := range q.Args {
		args[k] = v
	}
	delete(args, "manner")
	delete(args, "for_minutes")
	q.Args = args
	return &q
}

// AskAll: a request of a card's verb for everything under CLASS there, asked of her rules once (Link.AskAll), as Ask
// asks one: its role as As says, its frame its slots. → each class's outcome, and the text a declined one is told by.
func (g *Gate) AskAll(q metishome.Request, class string, devices map[string]string, there []string) (map[string]Outcome, error) {
	role := q.Role
	if g.As != nil {
		role = g.As(q)
	}
	f := Frame{}
	for k, v := range q.Args {
		if v != nil {
			f[k] = fmt.Sprint(v)
		}
	}
	return g.L.AskAll(role, q.Domain, q.Verb, class, devices, there, f)
}

// DeclinedText: what a declined outcome is told as.
func DeclinedText(o Outcome) string { return declinedText(o) }

func declinedText(o Outcome) string {
	switch o.Reason {
	case "not_allowed":
		return "Not done: whoever asked may not ask for this."
	case "persons":
		return "Not done: only a person asks for this, never I on my own. Say what you found and what could be done; the person decides."
	case "unmarked":
		return "Not done: I do not know how easily this is taken back, so I do not do it."
	case "doubted":
		return "Not done: something speaks against it (" + strings.Join(o.Because, ", ") + "), and no person asked for it."
	case "left":
		if o.Force == "withdrawal" {
			return "Nothing was changed: the person took back something they had said, and this call undoes nothing that was done for them. " +
				"Whatever was done before still stands: never say it was withdrawn, cancelled or undone. If something of yours is to be undone, ask for that deed as a request."
		}
		return "Not done: nobody asked for it. " + saidAs(o.Force) + " Answer them in words; change nothing."
	case "not_twice":
		return "Not done again: it may have happened the first time, and twice would be more. Read how it is now, then ask for what is still missing."
	case "for_good":
		return "Not done: it was asked for a while, and this cannot be taken back."
	case "no_way_back":
		return "Not done: it was asked for a while, and I know no way to put it back afterwards. Ask the person whether to do it and leave it so."
	case "not_asked":
		return "Not asked: nothing of it to " + o.Deed + " there (it is so already, or it makes no sense on it)."
	case "deferred":
		return "Not done yet: it depends on something that is not known yet. Find that out first and then ask for it as a request, or keep it as a routine that starts when it is so."
	}
	if o.Reason == "cannot" && len(o.Instead) > 0 {
		return "Not done: that device does not do this. What it does: " + strings.Join(o.Instead, ", ") +
			". If one of them is what was asked, ask again with it."
	}
	return "Not done: this is nothing I can do (" + o.Reason + ")."
}

// saidAs glosses a force for the interpreter that named it.
func saidAs(force string) string {
	switch force {
	case "question":
		return "The person asked about it."
	case "supposition":
		return "The person asked what would happen, not for it to happen."
	case "withdrawal":
		return "The person took it back."
	case "statement":
		return "The person told you how something is, and asked for nothing. Nothing was noted: never say it was."
	case "report":
		return "The person told what somebody else said or wrote."
	case "farewell":
		return "The person only ended the conversation."
	}
	return "It was said as " + force + "."
}

// Confirm: a person's yes to what the verdict doubted. → the verdict it now has.
func (g *Gate) Confirm(q metishome.Request, v metishome.Verdict, role string) (metishome.Verdict, error) {
	t, ok := v.Token.(Ticket)
	if !ok {
		return metishome.Verdict{}, fmt.Errorf("ontolink: no ticket for %s", q.ID)
	}
	t, o, err := g.L.Confirm(t, role)
	switch {
	case err != nil:
		return metishome.Verdict{}, err
	case o.Status == "admitted":
		return metishome.Verdict{OK: true, Token: t}, nil
	case o.Status == "expired":
		return metishome.Verdict{Text: "Not done: the yes came too late. Ask for it again."}, nil
	}
	return metishome.Verdict{Text: declinedText(o)}, nil
}

// Done: the rules' "done" is a fact only for a verb whose bridge says what is noted of it. For any other it is only
// asked of a device: nothing is noted until a reading shows it (Shown).
func (g *Gate) Done(q metishome.Request, v metishome.Verdict, o metishome.Outcome) error {
	t, ok := v.Token.(Ticket)
	if !ok {
		return fmt.Errorf("ontolink: no ticket for %s", q.ID)
	}
	if o.Status != "done" {
		return g.L.Done(t, Outcome{Status: o.Status})
	}
	if t.Read || g.L.noted(t) {
		return g.L.Done(t, Outcome{Status: "confirmed"})
	}
	g.sent = append(g.sent, sentTicket{t, q.Rule, g.L.now()})
	return g.L.Done(t, Outcome{Status: "sent"})
}

// Shown: a reading showed that the sent acts which match happened. match is given the rule that did the act, with the
// device it chose ("light_on[L=l1]"), and when it was sent: a reading from before that shows nothing. → how many.
func (g *Gate) Shown(match func(t Ticket, rule string, sent time.Time) bool) (n int, err error) {
	still := g.sent[:0]
	for _, s := range g.sent {
		if !match(s.t, s.rule, s.at) {
			still = append(still, s)
			continue
		}
		n++
		if e := g.L.Confirmed(s.t); e != nil && err == nil {
			err = e
		}
	}
	g.sent = still
	return n, err
}

// replayed: a verb that only asks for an earlier request again ("again", "the usual") is no deed of its own, so the
// domain's rules may find that request. It does nothing by itself: what it finds comes back through the home's gate as
// a request, and is asked about as itself. Only a known verb of a domain whose bridge says so, and never for nobody.
func (l *Link) replayed(role, plugin, verb, cause string) (Ticket, bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	p := l.Plugins[plugin]
	if p == nil || role == "" || p.Bridge.Kind != "replays" || !p.Bridge.Verbs[verb] {
		return Ticket{}, false
	}
	l.log(role, "link", plugin+" "+verb+": finds an earlier request, which is asked about as itself", cause)
	return Ticket{Role: role, Plugin: plugin, Verb: verb, Read: true}, true
}

// Note journals a line of the host's.
func (l *Link) Note(what, cause string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.log("host", "link", what, cause)
}

func (l *Link) noted(t Ticket) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	p := l.Plugins[t.Plugin]
	if p == nil {
		return false
	}
	_, byVerb := p.Bridge.Noted[t.Verb]
	_, byCmd := p.Bridge.Noted[p.Bridge.Offers[t.Verb].Cmd]
	return byVerb || byCmd && p.Bridge.Offers[t.Verb].Cmd != ""
}

// verbFor: the one verb of a bridge for her own proposal of a deed on a class. Several verbs may be one deed: each says
// in where what of the frame tells it apart ("*": it is there), and the one that says most and fits is meant. With
// nothing said, it is the one marked default, or the only verb there is. None, or two that fit as well: "ambiguous",
// never a guess. A verb that is not hers is none. A bridge with no port behind it (a plugin's tool) says nothing: the first by name.
func verbFor(b *Bridge, t *Tables, deed, class string, f Frame) (verb, why string) {
	var verbs []string
	said := b.Ontology != ""
	for _, v := range sorted(b.Offers) {
		o := b.Offers[v]
		meant := []Offer{o}
		if len(o.Kinds) > 0 { // a verb over kinds of device: the named device's kind's deed, and none when no device is
			// named (nothing says which kind); a kind's class is what that kind does, and one only said to have some
			// function (an unclassed switch) does not carry every function under it (her timer)
			meant = nil
			if m, ok := o.For(b.Devices[f["device"]], b.Types); ok && f["device"] != "" && m.Class == class {
				meant = []Offer{m}
			}
		}
		for _, m := range meant {
			if m.Deed == deed && t.within(class, m.Class) && (o.Hers == nil || *o.Hers) {
				verbs = append(verbs, v)
				said = said || len(o.Where) > 0 || o.Default
				break
			}
		}
	}
	if len(verbs) == 0 {
		return "", "no_plugin"
	}
	if !said {
		return verbs[0], ""
	}
	best, n := "", -1
	for _, v := range verbs {
		o := b.Offers[v]
		fits := len(o.Where) > 0 || o.Default || len(verbs) == 1
		for k, x := range o.Where {
			fits = fits && f[k] != "" && (x == "*" || f[k] == x)
		}
		switch {
		case fits && len(o.Where) > n:
			best, n = v, len(o.Where)
		case fits && len(o.Where) == n:
			best = ""
		}
	}
	if best == "" {
		return "", "ambiguous"
	}
	return best, ""
}

func whereKey(w map[string]string) string {
	var out []string
	for k, v := range w {
		out = append(out, k+"="+v)
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

// Bound is what a rule's name says it bound to one of its variables: Bound("vacant_off[R=r2,L=l1]", "L") is "l1", true.
// The variables come in the image's order, so a name is never read by place or by its end.
func Bound(rule, variable string) (string, bool) {
	_, in, ok := strings.Cut(strings.TrimSuffix(rule, "]"), "[")
	if !ok || !strings.HasSuffix(rule, "]") {
		return "", false
	}
	for _, kv := range strings.Split(in, ",") {
		if k, v, ok := strings.Cut(kv, "="); ok && strings.TrimSpace(k) == variable && v != "" {
			return strings.TrimSpace(v), true
		}
	}
	return "", false
}

// HomeGate is the gate of a home whose composition's director has the ontology (metishome's GateOf): its tables from
// the running director's rules, each domain's port from devices. Every
// domain in domains must have one: one without would have all its requests declined. A bridge that is refused is an
// error, with its reasons.
// Prune: the classes the director's image dropped are not hers here (metis-lang spec 21 §11): metishome.Open gives
// them from the director's sidecar before any call (metishome.Pruner).
var _ metishome.Pruner = (*Gate)(nil)

func (g *Gate) Prune(classes []string) {
	g.L.mu.Lock()
	defer g.L.mu.Unlock()
	g.L.T.Prune(classes)
}

func HomeGate(rules []string, director, ontology, devices string, domains []string) (*Gate, error) {
	t, err := TablesOf(rules, director, ontology)
	if err != nil {
		return nil, err
	}
	bridges, why, err := ReadDomains(t, devices)
	if err != nil {
		return nil, err
	}
	l := &Link{T: t, Plugins: map[string]*Plugin{}}
	for name, b := range bridges {
		l.Plugins[name] = &Plugin{Bridge: b}
	}
	for _, d := range domains {
		if l.Plugins[d] == nil {
			why = append(why, d+": it has no bridge")
		}
	}
	if len(why) > 0 {
		sort.Strings(why)
		return nil, fmt.Errorf("ontolink: %s", strings.Join(why, "; "))
	}
	return NewGate(l)
}

// Asking: what the interpreter is told of a doubted request: the question to put to the person. The rule that held
// it says it in its own words (Said); with none, why it was held (Because).
func (o Outcome) Asking() string {
	if o.Said != "" {
		return "Not done yet. Her rules: \"" + o.Said + "\" Ask the person exactly this, in a short question; it goes on their yes, " +
			"and nothing else carries it out."
	}
	return "Not done yet: this is not easily taken back, and something speaks against it (" + strings.Join(o.Because, ", ") +
		"). Say why, and ask the person whether to do exactly this."
}
