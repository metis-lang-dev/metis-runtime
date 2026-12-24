// Package ontolink joins Nina's ontology, which runs in her composition's own director, to whatever carries a deed
// out: a plugin on a runtime of its own, or a skill of the composition that its host runs. It speaks the ontology's
// terms only: a deed on a class, asked by a role. The director decides; the link never reads a permission or a mark
// from a table of its own, and never from a plugin.
//
// It replaces pkg/portlink's prototype vocabulary (acts, classes, a bridge's own "effects"). Design: nina-narratives
// ontology/RUNTIME.md (subject s-968cccb5).
package ontolink

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"sort"

	"gopkg.in/yaml.v3"

	"github.com/metis-lang-dev/metis-runtime/pkg/dagent"
	"github.com/metis-lang-dev/metis-runtime/pkg/portlink"
)

// Tables are the ontology's relations as the director's image grounded them at its build: read from the image's own
// events, never from a source that may have changed since.
type Tables struct {
	Applying map[[2]string]bool // (deed, class): the deed makes sense on the class
	Mild     map[[2]string]bool // ... and is easily taken back
	Lasting  map[[2]string]bool // ... or is not: held and weighed
	Allowed  map[[3]string]bool // (role, deed, class): the role may ask it
	Binds    map[string]bool    // a match that may be reasoned about as the class
	Hints    map[string]bool    // a match that only helps to hear a word
	Classes  map[string]bool
	Preds    map[string]bool   // every atom name of hers the director's image declares (its sidecar's preds, not its routing)
	Above    map[string]string // class → the class one step above it (her port's sub_class rows: for finding who offers, never for permission)
	// Kept: her occurrences a device keeps (her port's kept rows: nina-narratives activity's kept block, generated from
	// the plugins' ports). In every place the world knows, each is going_on or still (influence: family going): still
	// unless something there reports it going on. None in an ontology before it.
	Kept map[string]bool
	// Pruned: her classes the image dropped because no plugin's port reaches them (metis-lang spec 21 §11, the
	// director's sidecar "pruned"). Not one of Classes; a walk over Above never starts from one or passes through one:
	// nothing here does it, and it is never judged as the class above it
	Pruned map[string]bool
	// Judged: her classes a deed of which is judged before her director, by a package of the composition's own (the
	// ground instances of her rule unjudged: nina-narratives ontology/policy/judging, with every class under one that
	// is named). Said by the composition, never by the judge, so that it stands when no judge is there: a host
	// carries no deed of one of these while nothing judges it. None in a composition without the unit.
	Judged map[string]bool
}

// ofOntology: the only rules the tables are read from.
func ofOntology(rule string) bool {
	switch rule {
	case "admit", "admit_lasting", "bar", "bind", "only_hint", "unjudged":
		return true
	}
	return false
}

// ReadTables reads the director's image. ontology: her ontology's folder, for her own port's rows (port/her.rows).
func ReadTables(director *portlink.Member, ontology string) (*Tables, error) {
	var names []string
	for e := range director.P.Every(ofOntology) {
		names = append(names, e.Name)
	}
	t, err := TablesOf(names, director.Dir, ontology)
	if err != nil {
		return nil, err
	}
	pruned, err := PrunedOf(director.Dir)
	if err != nil {
		return nil, err
	}
	t.Prune(pruned)
	return t, nil
}

// PrunedOf: the classes a member's image dropped, from its sidecar's "pruned" (none when it has no such list).
func PrunedOf(dir string) ([]string, error) {
	if dir == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(filepath.Join(dir, "sidecar.json"))
	if os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var sc struct {
		Pruned []string `json:"pruned"`
	}
	if err := json.Unmarshal(raw, &sc); err != nil {
		return nil, fmt.Errorf("%s: sidecar: %w", dir, err)
	}
	return sc.Pruned, nil
}

// Prune: these classes are not hers in this image. They leave Classes, and Above neither starts from them nor passes
// through them.
func (t *Tables) Prune(classes []string) {
	if t.Pruned == nil {
		t.Pruned = map[string]bool{}
	}
	for _, c := range classes {
		t.Pruned[c] = true
		delete(t.Classes, c)
	}
}

// TablesOf: the same, from the names of the director's ground rules (metishome's GateOf gives the running one's), the
// director's image folder (its sidecar: her predicates) and her ontology's folder (her own port: her class tree). Her
// sources are never read: what runs is the image, and what her host reads of her words is her port's rows.
func TablesOf(rules []string, director, ontology string) (*Tables, error) {
	t := &Tables{Applying: map[[2]string]bool{}, Mild: map[[2]string]bool{}, Lasting: map[[2]string]bool{}, Allowed: map[[3]string]bool{},
		Binds: map[string]bool{}, Hints: map[string]bool{}, Classes: map[string]bool{}, Preds: map[string]bool{}, Above: map[string]string{},
		Judged: map[string]bool{}}
	for _, name := range rules {
		rule, b, ok := dagent.ParseFired(name)
		if !ok || !ofOntology(rule) {
			continue
		}
		dk := [2]string{b["D"], b["K"]}
		switch rule {
		case "admit":
			t.Applying[dk], t.Mild[dk] = true, true
			t.Allowed[[3]string{b["R"], b["D"], b["K"]}] = true
		case "admit_lasting":
			t.Applying[dk], t.Lasting[dk] = true, true
			t.Allowed[[3]string{b["R"], b["D"], b["K"]}] = true
		case "bar":
			t.Applying[dk] = true
		case "bind":
			t.Binds[b["M"]], t.Classes[b["K"]] = true, true
		case "only_hint":
			t.Hints[b["M"]], t.Classes[b["K"]] = true, true
		case "unjudged":
			if b["K"] == "" {
				return nil, fmt.Errorf("the director's image has a rule unjudged that names no class (%s)", name)
			}
			t.Judged[b["K"]] = true
		}
	}
	if len(t.Classes) == 0 || len(t.Applying) == 0 {
		return nil, fmt.Errorf("the director's image has no ontology in it (no admit and no bind events)")
	}
	raw, err := os.ReadFile(filepath.Join(ontology, "port", "her.rows"))
	if err != nil {
		return nil, fmt.Errorf("her own port (nina-narratives ontology/port/her.rows, ontology/ports.py --write): %w", err)
	}
	her, err := ReadRows(string(raw))
	if err != nil {
		return nil, fmt.Errorf("her own port: %w", err)
	}
	for _, r := range her.Row("sub_class") {
		if len(r) == 2 {
			t.Above[r[0]] = r[1]
		}
	}
	if len(t.Above) == 0 {
		return nil, fmt.Errorf("her own port states no sub_class: her class tree (ontology/port/her.llp)")
	}
	t.Kept = map[string]bool{}
	for _, r := range her.Row("device_kept") {
		if len(r) == 1 {
			t.Kept[r[0]] = true
		}
	}
	preds, err := predsOf(director)
	if err != nil {
		return nil, err
	}
	for n, p := range preds {
		if !slices.Contains(routing, n) && !directorsOwn(p) {
			t.Preds[n] = true
		}
	}
	return t, nil
}

// directorsOwn: a predicate over the composition's own types (director_domain: types (domain kind), completed by the
// instance) is its director's, never hers: its routing, and what a composition adds beside it (the office director's
// clock: changed, tick_s, age_of). A question never puts one in or takes one away.
func directorsOwn(p dagent.Pred) bool {
	return slices.Contains(p.Args, "domain") || slices.Contains(p.Args, "kind")
}

// PredsOf: the names of the predicates a member's image declares (its sidecar's script), in no order. Its own routing
// (the director's: routing) is among them, and is the caller's to set apart.
func PredsOf(dir string) ([]string, error) {
	ps, err := predsOf(dir)
	if err != nil {
		return nil, err
	}
	var out []string
	for n := range ps {
		out = append(out, n)
	}
	return out, nil
}

// predsOf: the predicates a member's image declares (its sidecar's script), by name.
func predsOf(dir string) (map[string]dagent.Pred, error) {
	if dir == "" {
		return nil, fmt.Errorf("no director image: her predicates are the ones it declares")
	}
	raw, err := os.ReadFile(filepath.Join(dir, "sidecar.json"))
	if err != nil {
		return nil, err
	}
	var sc struct {
		Script json.RawMessage `json:"script"`
	}
	if err := json.Unmarshal(raw, &sc); err != nil {
		return nil, fmt.Errorf("%s: sidecar: %w", dir, err)
	}
	if len(sc.Script) == 0 {
		return nil, fmt.Errorf("%s: its sidecar has no script (its predicates)", dir)
	}
	ps, err := dagent.Preds(sc.Script)
	if err != nil {
		return nil, fmt.Errorf("%s: sidecar's script: %w", dir, err)
	}
	return ps, nil
}

// within: the class, or one above it.
func (t *Tables) within(class, other string) bool {
	for c, n := class, 0; c != "" && n < 64; c, n = t.Above[c], n+1 {
		if t.Pruned[c] { // a class the image dropped: nothing here is it, nor anything through it
			return false
		}
		if c == other {
			return true
		}
	}
	return false
}

// Offer: one of a plugin's verbs, as a deed on one of her classes.
type Offer struct {
	Deed  string `yaml:"deed"`
	Class string `yaml:"class"`
	// Device: the plugin's own type of thing the verb acts on (`does(on, begin, X) :- X : ha_fan.`), whose is_a gave
	// Class; empty where its port names a class of hers outright
	Device string `yaml:"device,omitempty"`
	// By: the slot of its command (runs) whose value this verb is (by(verb, slot, setting)): one command of the
	// plugin's, its argument telling the deeds apart (a tool's action: on, off, brightness)
	By map[string]string `yaml:"-"`
	// Kinds: a verb over several of the plugin's types of thing whose deeds or classes differ (`does(on, begin, X) :-
	// X : ha_device.`, a lamp's lighting and a dehumidifier's drying): each type's deed and class. Deed and Class are
	// then empty: the called device's type says which (Bridge.Devices; Link.Device), never a guess.
	Kinds map[string]DeedOn `yaml:"-"`
	// Reaches: the parts of a contact its deed reaches someone at (reaches(verb, address): mail, whatsapp); none
	// said, any
	Reaches []string          `yaml:"-"`
	Where   map[string]string `yaml:"where"` // what of the frame tells it from the domain's other verbs for this deed
	// Default: the verb her own proposal means when several verbs are one deed and it says nothing more (so it has no
	// where; at most one for a deed on a class). Hers false: a verb her own proposals never use (nothing can show what
	// an infrared key did).
	Default bool   `yaml:"default"`
	Hers    *bool  `yaml:"hers"`
	Cmd     string `yaml:"cmd"` // a plugin the link runs: its command (cmd(X) in, done(X) or refused(X) out)
	// Takes: for her own proposals only, the verb's slot → the shared name in the frame that fills it. A proposal
	// whose name is missing is not carried out, never with an empty value or a default. A lasting deed on one thing
	// (not a procedure: the class says which) needs it: without it her proposal could not say which thing.
	Takes map[string]string `yaml:"takes"`
}

// shared are the names a frame may give her proposals' slots from (nina-narratives ontology/PORTING.md).
var shared = map[string]bool{"what": true}

// which: a lasting deed on one particular thing, which the class alone does not name.
func (t *Tables) which(deed, class string) bool {
	return t.Lasting[[2]string{deed, class}] && !t.within(class, "procedure")
}

// Own: one of a plugin's verbs that is no deed of hers.
type Own struct {
	Cmd     string `yaml:"cmd"`
	Effects string `yaml:"effects"` // state: easily taken back; anything else is declined (the director cannot agree to it)
	// Toward: a draft, the first half of the offered verb it names (PROPOSE toward KEEP: read back, kept at the yes).
	// Asked for, a draft is no deed and passes. Said as anything else it is that deed mentioned, and what becomes of
	// it is the director's word: a remark must not draft what nobody asked for (the live gate, 2026-12-10: "I've
	// just started cooking pasta" drafted a daily routine).
	Toward string `yaml:"toward"`
	// Reads: the class of hers its answer is about (a port's reads(verb, class)): her tasks may read it. Hosted: her
	// host calls it, never a task (hosted(verb)).
	Reads  string `yaml:"-"`
	Hosted bool   `yaml:"-"`
	// By: the slot of its command whose value this verb is (by(verb, slot, setting)): one command, several verbs
	By map[string]string `yaml:"-"`
}

// Reading is what a sensor's value is a level of, where (a port's reads_as(sensor, quality, sphere)): beside
// measures, whose sensor reads true of one level.
type Reading struct{ Quality, Sphere string }

// Report: what one of a plugin's reports is to her.
type Report struct {
	Edges    []string `yaml:"edges"`
	Readings []string `yaml:"readings"`
	Idea     []string `yaml:"idea"`  // at most one: a deed and a class
	Noted    []string `yaml:"noted"` // a deed and a class that happened by itself
	Waits    bool     `yaml:"waits"` // it opens a wait of the procedure under way
	Frame    []string `yaml:"frame"` // the values it takes (Readings.Values, or its host's)
}

type Concept struct {
	Match string `yaml:"match"`
	Class string `yaml:"class"`
}

// DeedOn is a deed on a class of hers.
type DeedOn struct{ Deed, Class string }

// For is the offer as it is for a device of type typ (its own kind, else its nearest type above with one), and
// whether its deed is known: always for a verb with one meaning; for one with Kinds, only from the device's type.
// verbsOf: the verbs that have a deed for a device of type typ (its own or a parent's), sorted: a verb over kinds
// that has one for it, or a verb the port gave one kind alone (Offer.Device: SOUND and SILENCE, a siren's alone).
func (b *Bridge) verbsOf(typ string) []string {
	var out []string
	for _, v := range sorted(b.Offers) {
		o := b.Offers[v]
		if len(o.Kinds) > 0 {
			if _, ok := o.For(typ, b.Types); ok {
				out = append(out, v)
			}
			continue
		}
		for t, seen := typ, 0; o.Device != "" && t != "" && seen < 64; t, seen = b.Types[t], seen+1 {
			if t == o.Device {
				out = append(out, v)
				break
			}
		}
	}
	return out
}

func (o Offer) For(typ string, parent map[string]string) (Offer, bool) {
	if len(o.Kinds) == 0 {
		return o, true
	}
	for seen := 0; typ != "" && seen < 64; seen++ {
		if k, ok := o.Kinds[typ]; ok {
			o.Deed, o.Class, o.Device = k.Deed, k.Class, typ
			return o, true
		}
		typ = parent[typ]
	}
	return o, false
}

// meanings: each deed on a class the verb may be (one, or one per kind of device), in a stable order.
func (o Offer) meanings() []Offer {
	if len(o.Kinds) == 0 {
		return []Offer{o}
	}
	var out []Offer
	for _, t := range sorted(o.Kinds) {
		x, _ := o.For(t, nil)
		out = append(out, x)
	}
	return out
}

// Bridge is everything she needs to know about a plugin or a skill, in her terms.
type Bridge struct {
	Plugin   string              `yaml:"plugin"`
	Domain   string              `yaml:"domain"`
	Ontology string              `yaml:"ontology"`
	Concepts map[string]Concept  `yaml:"concepts"`
	Offers   map[string]Offer    `yaml:"offers"`
	Own      map[string]Own      `yaml:"own"`
	Reports  map[string]Report   `yaml:"reports"`
	Noted    map[string][]string `yaml:"noted"`
	Kind     string              `yaml:"kind"` // reads | replays, for one that offers nothing
	Readings *Readings           `yaml:"readings"`
	Told     *Told               `yaml:"told"` // its host's tool told what the rules did with each act

	Verbs map[string]bool `yaml:"-"` // the domain's own verbs (its intent.yaml)
	// Measures: what each of its sensors observes when it reads true (a port's rows)
	Measures map[string]Measure `yaml:"-"`
	// Types: each of the port's types of thing, under the type above it (its T lines); Devices: each device its host
	// declared, by name, with its type (Link.Device). A verb with Kinds reads its deed from the called device's type.
	Types   map[string]string `yaml:"-"`
	Devices map[string]string `yaml:"-"`
	// ReadsAs: each sensor whose value is a level, of what and where; Signs: each sensor that is a sign of an
	// occurrence of a class (speed: airing); Provides: each skill of hers, and the classes it is provided for here
	ReadsAs  map[string]Reading  `yaml:"-"`
	Signs    map[string]string   `yaml:"-"`
	Provides map[string][]string `yaml:"-"`
	// KnownAs: each of the plugin's own labels for a kind of its devices (a tuya category, a Home Assistant domain) →
	// the type it names (known_as): her host declares a device its discovery labels so by it (Device), never a guess
	KnownAs map[string]string `yaml:"-"`
	// Rows: every predicate's rows as the port states them, computed at the build (metisc --rows): the ones the fields
	// above give a meaning, and any other the port asks for. Neither is_a's nor known_as's (Types, KnownAs), nor a row
	// over a member yet to come (`*t`).
	Rows Rows `yaml:"-"`
}

func sorted[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// check: the reasons a bridge is refused; none when it is accepted.
func (b *Bridge) check(t *Tables, verbs, slots map[string]bool) []string {
	var why []string
	usable := map[string]bool{}
	for _, n := range sorted(b.Concepts) {
		c := b.Concepts[n]
		switch {
		case !t.Classes[c.Class]:
			why = append(why, fmt.Sprintf("concept %s: '%s' is not one of her classes: a plugin adds none", n, c.Class))
		case t.Binds[c.Match]:
			usable[c.Class] = true
		case !t.Hints[c.Match]:
			why = append(why, fmt.Sprintf("concept %s: '%s' is not a match she knows", n, c.Match))
		}
	}
	if len(b.Offers) == 0 && len(b.Own) == 0 && b.Kind != "reads" && b.Kind != "replays" {
		why = append(why, "it offers nothing, and does not say it only reads or replays")
	}
	seen := map[string]bool{}
	for _, v := range sorted(b.Offers) {
		said := map[string]bool{} // a verb over kinds that share a class says that meaning once (a fan, a fan-only unit)
		for _, o := range b.Offers[v].meanings() {
			if k := o.Deed + " " + o.Class + " " + whereKey(o.Where); said[k] {
				continue
			} else {
				said[k] = true
			}
			dk := [2]string{o.Deed, o.Class}
			switch {
			case !t.Applying[dk]:
				why = append(why, fmt.Sprintf("%s: '%s' does not apply to a %s in her ontology", v, o.Deed, o.Class))
			case !t.Mild[dk] && !t.Lasting[dk]:
				why = append(why, fmt.Sprintf("%s: '%s' a %s is not marked mild or lasting: it would never be carried out", v, o.Deed, o.Class))
			}
			if len(b.Concepts) > 0 && !usable[o.Class] {
				why = append(why, fmt.Sprintf("%s: it offers a deed on %s, and none of its concepts is that class (exactly, or wholly under it)", v, o.Class))
			}
			key := o.Deed + " " + o.Class + " " + whereKey(o.Where)
			if o.Hers == nil || *o.Hers { // a verb that is never her proposal's needs nothing to tell it from another
				if seen[key] {
					why = append(why, fmt.Sprintf("%s: '%s' a %s is offered twice (no where tells them apart)", v, o.Deed, o.Class))
				}
				seen[key] = true
			}
			if o.Default && len(o.Where) > 0 {
				why = append(why, fmt.Sprintf("%s: the default is the verb with no where", v))
			}
			if o.Default && o.Hers != nil && !*o.Hers {
				why = append(why, fmt.Sprintf("%s: it is her default, and not hers", v))
			}
			for _, slot := range sorted(o.Takes) {
				if !shared[o.Takes[slot]] {
					why = append(why, fmt.Sprintf("%s: takes '%s', which is no shared name", v, o.Takes[slot]))
				}
				if slots != nil && !slots[slot] {
					why = append(why, fmt.Sprintf("%s: takes fills '%s', which is not one of the domain's slots", v, slot))
				}
			}
			if verbs != nil && !verbs[v] {
				why = append(why, fmt.Sprintf("%s is not one of the domain's verbs", v))
			}
		}
	}
	for _, v := range sorted(b.Own) {
		if verbs != nil && !verbs[v] {
			why = append(why, fmt.Sprintf("own: %s is not one of the domain's verbs", v))
		}
	}
	if verbs != nil && b.Kind == "" {
		for _, v := range sorted(verbs) {
			if _, ok := b.Offers[v]; !ok {
				if _, ok := b.Own[v]; !ok {
					why = append(why, fmt.Sprintf("its verb %s is neither offered nor its own", v))
				}
			}
		}
	}
	why = append(why, b.checkReadings()...)
	if b.Told != nil && !toolRe.MatchString(b.Told.Tool) {
		why = append(why, fmt.Sprintf("told: '%s' is no tool's name", b.Told.Tool))
	}
	pair := func(what string, dk []string) {
		if len(dk) != 0 && (len(dk) != 2 || !t.Applying[[2]string{dk[0], dk[1]}]) {
			why = append(why, fmt.Sprintf("%s: %v is not a deed that applies to one of her classes", what, dk))
		}
	}
	for _, r := range sorted(b.Reports) {
		m := b.Reports[r]
		for _, a := range append(append([]string{}, m.Edges...), m.Readings...) {
			if x, ok := dagent.ParseTerm(a); !ok || len(x.Args) == 0 || !t.Preds[x.Pred] {
				why = append(why, fmt.Sprintf("report %s: '%s' is not an atom of her ontology", r, a))
			}
		}
		pair("report "+r+", its idea", m.Idea)
		pair("report "+r+", noted", m.Noted)
	}
	for _, c := range sorted(b.Noted) {
		pair("noted "+c, b.Noted[c])
	}
	return why
}

// intentOf: a domain's verbs and slots.
func intentOf(dir string) (verbs, slots map[string]bool, err error) {
	var intent struct {
		Verbs []struct {
			Verb string `yaml:"verb"`
		} `yaml:"verbs"`
		Slots map[string]yaml.Node `yaml:"slots"`
	}
	raw, err := os.ReadFile(filepath.Join(dir, "intent.yaml"))
	if os.IsNotExist(err) { // a member with no card (a cognition member): its bridge names its rules' own commands, unchecked
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	if err := yaml.Unmarshal(raw, &intent); err != nil {
		return nil, nil, err
	}
	verbs, slots = map[string]bool{}, map[string]bool{}
	for _, v := range intent.Verbs {
		verbs[v.Verb] = true
	}
	for s := range intent.Slots {
		slots[s] = true
	}
	return verbs, slots, nil
}

// Host is what is the plugin's host's and no term of hers: the tools of its own module that give what its rules read,
// and that are told what they did (host.yaml, beside its port; most domains have none).
type Host struct {
	Readings *Readings `yaml:"readings"`
	Told     *Told     `yaml:"told"`
	// Judges: a declaration for the plugin's host alone (a step of the host's own before her director: which
	// classes' deeds this package is asked about first). The link takes the key and reads none of it: its form is
	// the host's, which reads it from the same file and refuses what it cannot read. Every other key the link does
	// not know is refused, as before.
	Judges yaml.Node `yaml:"judges"`
}

// ReadDomain reads what a domain says of itself: its port's rows (port.rows, written by `metisc --rows port.llp`), its
// verbs (intent.yaml) and its host.yaml, and checks it against this director's ontology as an install would. The
// reasons it is refused, or none. A bridge.yaml is no longer read: the rows took its place.
func ReadDomain(t *Tables, name, dir string) (*Bridge, []string, error) {
	rows, err := os.ReadFile(filepath.Join(dir, "port.rows"))
	if os.IsNotExist(err) {
		if _, old := os.Stat(filepath.Join(dir, "bridge.yaml")); old == nil {
			return nil, []string{"it has a bridge.yaml, which is no longer read: write its port.llp (nina-narratives ontology/port)"}, nil
		}
	}
	if err != nil {
		return nil, nil, err
	}
	verbs, slots, err := intentOf(dir)
	if err != nil {
		return nil, nil, err
	}
	b, err := ReadPort(name, string(rows), verbs)
	if err != nil {
		return nil, []string{"its port: " + err.Error()}, nil
	}
	raw, err := os.ReadFile(filepath.Join(dir, "host.yaml"))
	switch {
	case os.IsNotExist(err):
	case err != nil:
		return nil, nil, err
	default:
		var h Host
		d := yaml.NewDecoder(bytes.NewReader(raw))
		d.KnownFields(true)
		if err := d.Decode(&h); err != nil {
			return nil, nil, fmt.Errorf("host.yaml: %w", err)
		}
		b.Readings, b.Told = h.Readings, h.Told
	}
	return b, b.check(t, verbs, slots), nil
}

// ReadDomains reads every domain of a composition that has a port (or still a bridge.yaml, which is refused). Each
// one's host carries its deeds out.
func ReadDomains(t *Tables, devices string) (map[string]*Bridge, []string, error) {
	out, why := map[string]*Bridge{}, []string{}
	dirs := map[string]bool{}
	for _, f := range []string{"port.rows", "bridge.yaml"} {
		hits, _ := filepath.Glob(filepath.Join(devices, "*", f))
		for _, h := range hits {
			dirs[filepath.Dir(h)] = true
		}
	}
	for _, dir := range sorted(dirs) {
		dom := filepath.Base(dir)
		b, no, err := ReadDomain(t, dom, dir)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", dom, err)
		}
		for _, w := range no {
			why = append(why, dom+": "+w)
		}
		if b != nil {
			out[dom] = b
		}
	}
	return out, why, nil
}
