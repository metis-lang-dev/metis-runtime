package ontolink

import (
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
)

// ── everything there: one question for every kind going on in a place ──
//
// "Everything off in the kitchen" is one request over a class (nina-narratives agency: asked_all(D, K, S) and sweep).
// Her rules decide which kinds of what goes on there it asks, each for itself, and each is then admitted, held or
// turned away by her rules as any request. The place's readings come with the question (World): the family
// going_on | still for each class a port acts on there, and the host's copies there(J, here), one for each of those
// classes, which the sweep takes. Each device of an admitted class gets a pass: its own call (Ask) is admitted by it,
// once, without asking her again, so what a device's call carries, sends and shows is as ever.

// ErrNoSweep: her rules have no asked_all, so the host asks once for each class, as before.
var ErrNoSweep = errors.New("ontolink: her rules ask nothing for everything there (no asked_all)")

type pass struct {
	deed, class string
	held        bool
}

func passKey(role, plugin, verb, device string) string {
	return role + "\x00" + plugin + "\x00" + verb + "\x00" + device
}

// AskAll: a role's request of a plugin's verb for everything under CLASS that goes on in the frame's place, asked of
// her director once. DEVICES: the plugin's devices there, each with its declared kind (as Device has it); THERE: the
// classes of the place's rows (the world's, each going on or still). → for each class of the devices: her answer,
// as Ask's (admitted, doubted, declined), declined "not_asked" for a class her rules did not ask (nothing of it goes
// on there, or the deed makes no sense on it). Each device of an admitted class has its pass until the next AskAll or
// DropPasses.
func (l *Link) AskAll(role, plugin, verb, class string, devices map[string]string, there []string, slots Frame) (map[string]Outcome, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.passes = nil
	cause := fmt.Sprintf("%s: %s of %s, everything %s there", role, verb, plugin, class)
	if !l.T.Preds["asked_all"] {
		return nil, ErrNoSweep
	}
	p := l.Plugins[plugin]
	if p == nil || role == "" || !atomic(class) {
		l.log("nobody", "link", "declined at the port: no plugin, no role, or no class", cause)
		return nil, nil
	}
	o, offered := p.Bridge.Offers[verb]
	if !offered {
		return nil, nil
	}
	if role == Her && o.Hers != nil && !*o.Hers { // a person's verb, never hers (link.go Her): nothing there is hers to ask
		l.log(role, "link", "declined: "+verb+" is a person's verb (the port's persons), never hers to ask", cause)
		return nil, nil
	}
	meant := map[string]Offer{} // a device → the deed its kind's call is
	var deeds, classes []string
	for dev, typ := range devices {
		m := o
		if len(o.Kinds) > 0 {
			x, known := o.For(typ, p.Bridge.Types)
			if !known || typ == "" {
				continue
			}
			m = x
		}
		meant[dev] = m
		if !slices.Contains(deeds, m.Deed) {
			deeds = append(deeds, m.Deed)
		}
		if !slices.Contains(classes, m.Class) {
			classes = append(classes, m.Class)
		}
	}
	slices.Sort(deeds)
	atoms := []string{fmt.Sprintf("asker(%s)", role)}
	for _, d := range deeds {
		atoms = append(atoms, fmt.Sprintf("asked_all(%s,%s,here)", d, class))
	}
	for _, j := range slices.Sorted(slices.Values(there)) {
		if atomic(j) {
			atoms = append(atoms, fmt.Sprintf("there(%s,here)", j))
		}
	}
	f := slots.with("plugin", plugin)
	err := l.flush()
	var out []string
	if err == nil {
		out, err = l.question(f, cause, atoms...)
	}
	if err != nil {
		return nil, err
	}
	l.keep(out)
	res := map[string]Outcome{}
	for _, m := range meant {
		dk := fmt.Sprintf("(%s,%s)", m.Deed, m.Class)
		r := Outcome{Status: "admitted", Deed: m.Deed, Class: m.Class}
		switch {
		case has(out, "turned_away"+dk):
			r.Status, r.Reason = "declined", "not_allowed"
		case has(out, "doubt"+dk):
			r.Status, r.Reason = "declined", "doubted"
			for _, a := range out {
				if strings.HasPrefix(a, "because(") {
					r.Because = append(r.Because, a)
				}
			}
		case has(out, "go"+dk):
		case has(out, "held"+dk) && has(out, "weigh"+dk):
			r.Reason = "held"
		default:
			r.Status, r.Reason = "declined", "not_asked"
		}
		res[m.Class] = r
	}
	for dev, m := range meant {
		if r := res[m.Class]; r.Status == "admitted" {
			if l.passes == nil {
				l.passes = map[string]pass{}
			}
			l.passes[passKey(role, plugin, verb, dev)] = pass{m.Deed, m.Class, r.Reason == "held"}
		}
	}
	var said []string
	for _, c := range slices.Sorted(maps.Keys(res)) {
		said = append(said, c+" "+res[c].Status)
	}
	l.log("link", role, "everything "+class+" there: "+strings.Join(said, ", "), cause)
	return res, nil
}

// DropPasses: the devices of the last AskAll that were not called keep no pass.
func (l *Link) DropPasses() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.passes = nil
}

// passed: a device's call admitted by the pass AskAll gave it (taken: once), as Ask's ticket.
func (l *Link) passed(role, plugin, verb string, o Offer, f Frame, cause string) (Ticket, bool) {
	k := passKey(role, plugin, verb, f["device"])
	ps, ok := l.passes[k]
	if !ok || ps.deed != o.Deed || ps.class != o.Class {
		return Ticket{}, false
	}
	delete(l.passes, k)
	l.log("link", role, fmt.Sprintf("admitted: asked once for everything there (%s %s)", o.Deed, o.Class), cause)
	t := &ticket{Ticket: Ticket{Role: role, Plugin: plugin, Verb: verb, Deed: o.Deed, Class: o.Class, Held: ps.held}, f: f}
	l.file(t)
	l.open(t)
	return t.Ticket, true
}
