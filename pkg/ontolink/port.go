package ontolink

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// A plugin's port is what it says of itself in her terms, as rows its compiler has checked against her ontology
// (nina-narratives ontology/port/port.llp): which deed on which class each verb is, what tells it from the others, what
// its reports and its sensors mean to her. `metisc --rows` writes them (metis-lang spec/21 §4); this reads them. A row
// that is wrong never gets here: a verb with no deed, with two, with one that does not apply is refused where the
// plugin is built. What is left to check is what the compiler cannot see: the card's verbs, and that this Nina's
// ontology is the one it was built against (Bridge.check, by her director's own tables).

// Measure is what one of a plugin's sensors observes when it reads true.
type Measure struct{ Quality, Sphere, Level string }

// spoken is the Ontology of a bridge read from a port: its terms were checked by the compiler, not named by a version.
const spoken = "port"

// portRows are the port's predicates and how wide each is. One that is missing is another version of port.llp.
var portRows = map[string]int{"does": 3, "fits": 1, "passes": 1, "replays": 1, "told_by": 3, "usual": 1, "persons": 1,
	"filled": 3, "runs": 2, "fired_by": 2, "approved_for": 3, "drafts": 2, "stands_for": 3, "reports": 1, "gives": 2, "raises": 3, "shows": 3, "proposes": 3,
	"happened": 3, "opens_wait": 1, "notes": 3, "measures": 4}

// adapterRows: what an adapter (ontology.yaml) said, as rows of a port (steps/upcast-complete.md O3), and how wide
// each is. A port built before her port.llp had them says nothing under them, and reads as before.
var adapterRows = map[string]int{"reads": 2, "hosted": 1, "by": 3, "reads_as": 3, "signs": 2, "provides": 2,
	"reaches": 2, "known_as": 2}

// Rows are a port's rows: each predicate's, each row its cells as written.
type Rows map[string][][]string

// Row is the predicate's rows whose first cells are the given ones (all of them for none), each the rest of its cells.
func (r Rows) Row(pred string, first ...string) [][]string {
	var out [][]string
	for _, x := range r[pred] {
		if len(x) >= len(first) && slices.Equal(x[:len(first)], first) {
			out = append(out, x[len(first):])
		}
	}
	return out
}

// ReadRows reads any program's rows (metisc --rows: what it says under its interfaces), whole: a port of hers that is
// no plugin's (nina-narratives ontology/port/her.llp) is read so, where ReadPort reads a plugin's and asks for its
// port.llp's rows. Every row as written, one over a member yet to come (`*t`) too. Her host reads her words here,
// never in her sources.
func ReadRows(text string) (Rows, error) {
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
	for len(lines) > 0 && strings.HasPrefix(lines[0], "#") {
		lines = lines[1:]
	}
	if len(lines) == 0 || (lines[0] != "W 1" && lines[0] != "W 2") {
		return nil, fmt.Errorf("no rows: the first line is not `W 1` (metisc --rows)")
	}
	out, pred := Rows{}, ""
	for i, l := range lines[1:] {
		f := strings.Fields(l)
		switch {
		case len(f) == 0:
		case f[0] == "E" || f[0] == "T":
			pred = ""
		case f[0] == "H" && len(f) == 2:
			pred = f[1]
			out[pred] = nil
		case f[0] == "h" && pred != "" && len(f) > 1:
			out[pred] = append(out[pred], f[1:])
		default:
			return nil, fmt.Errorf("line %d: %q is no line of rows", i+2, l)
		}
	}
	return out, nil
}

// readRows: each predicate's rows. A row over a type's members yet to come (`*t`, metis-lang spec 21 §3) stands for
// every member of t: is_a's (`*ha_fan airing`: every ha_fan is an airing) say what class of hers each of the plugin's
// device types is, and a cell `*t` elsewhere is read as that class (classOf). A row whose first cell is such a member
// says nothing of a verb, a notion or a sensor of the plugin's own, and is left out, as it was. `W 2` (a cell `=i`:
// the same member as cell i) is read too; no row of a port needs one.
func readRows(rows string) (map[string][][]string, error) {
	table, _, err := readTyped(rows)
	return table, err
}

// portTypes: what the port's type lines say, for the members it has rows over: each type's parent, and the class of
// hers each device type is (its is_a; spec 21 §4: one, where her ontology asks `one is_a`).
type portTypes struct {
	parent  map[string]string
	isA     map[string]string
	knownAs map[string]string // a label of the plugin's own → the kind it names (known_as)
}

// classOf: the class of hers a member of t is: its own is_a, else its parent's.
func (p portTypes) classOf(t string) (string, bool) {
	for seen := 0; t != "" && seen < 64; seen++ {
		if k, ok := p.isA[t]; ok {
			return k, true
		}
		t = p.parent[t]
	}
	return "", false
}

// under: t is k or one of k's kinds below it, by the port's own types
func (p portTypes) under(t, k string) bool {
	for i := 0; t != "" && i < 64; i++ {
		if t == k {
			return true
		}
		t = p.parent[t]
	}
	return false
}

func readTyped(rows string) (map[string][][]string, portTypes, error) {
	types := portTypes{parent: map[string]string{}, isA: map[string]string{}}
	lines := strings.Split(strings.TrimRight(rows, "\n"), "\n")
	for len(lines) > 0 && strings.HasPrefix(lines[0], "#") {
		lines = lines[1:]
	}
	if len(lines) == 0 || (lines[0] != "W 1" && lines[0] != "W 2") {
		return nil, types, fmt.Errorf("no port: its first line is not `W 1` (metisc --rows)")
	}
	table, pred := map[string][][]string{}, ""
	var members, labels [][]string // is_a's and known_as's rows, read when every line is
	for i, l := range lines[1:] {
		f := strings.Fields(l)
		switch {
		case len(f) == 0:
		case f[0] == "E":
			pred = ""
		case f[0] == "T":
			pred = ""
			if len(f) >= 3 && f[2] != "-" {
				types.parent[f[1]] = f[2]
			}
		case f[0] == "H" && len(f) == 2:
			pred = f[1]
			table[pred] = nil
		case f[0] == "h" && pred != "" && len(f) > 1:
			n, known := portRows[pred]
			if !known {
				n, known = adapterRows[pred]
			}
			if known && len(f)-1 != n {
				return nil, types, fmt.Errorf("%s %s: %d values, not %d", pred, strings.Join(f[1:], " "), len(f)-1, n)
			}
			if pred == "is_a" {
				members = append(members, f[1:])
			} else if pred == "known_as" {
				labels = append(labels, f[1:])
			} else if !strings.HasPrefix(f[1], "*") {
				table[pred] = append(table[pred], f[1:])
			}
		default:
			return nil, types, fmt.Errorf("line %d: %q is no line of a port", i+2, l)
		}
	}
	for _, p := range sorted(portRows) {
		if _, there := table[p]; !there {
			return nil, types, fmt.Errorf("it says nothing under %s: it was built against another port.llp", p)
		}
	}
	for _, r := range members {
		if len(r) != 2 || !strings.HasPrefix(r[0], "*") {
			continue // a constant of hers that is_a names: no device type of the plugin's
		}
		t := r[0][1:]
		if was, twice := types.isA[t]; twice && was != r[1] {
			return nil, types, fmt.Errorf("is_a: a %s is both %s and %s: her ontology asks for one", t, was, r[1])
		}
		types.isA[t] = r[1]
	}
	for _, r := range labels { // the plugin's own name for one of its kinds (*kind label): a label names one kind
		if len(r) != 2 || !strings.HasPrefix(r[0], "*") {
			continue
		}
		if types.knownAs == nil {
			types.knownAs = map[string]string{}
		}
		t := r[0][1:]
		if was, twice := types.knownAs[r[1]]; twice && was != t {
			// a kind's rule holds of its sub-kinds too (known_as(X, fan) :- X : ha_fan names a recuperator under
			// ha_fan): the label names the kind above, and the sub-kind is its plugin's to declare
			switch {
			case types.under(t, was):
				continue
			case types.under(was, t):
			default:
				return nil, types, fmt.Errorf("known_as: %s names both %s and %s: a label names one kind", r[1], was, t)
			}
		}
		types.knownAs[r[1]] = t
	}
	for _, rs := range table {
		for _, r := range rs {
			for i, c := range r {
				if strings.HasPrefix(c, "=") { // W 2: the member of an earlier cell
					if j, err := strconv.Atoi(c[1:]); err == nil && j >= 0 && j < i {
						r[i] = r[j]
					}
				}
			}
		}
	}
	return table, types, nil
}

// ReadPort reads a domain's rows into what her link knows of it. verbs: the domain's own (its intent.yaml), whose
// spelling a verb keeps (a constant of the language is in lower case: heat_on is HEAT_ON); nil for a member with no
// card, its rules' own commands.
func ReadPort(domain, rows string, verbs map[string]bool) (*Bridge, error) {
	table, types, err := readTyped(rows)
	if err != nil {
		return nil, err
	}
	// a cell `*t` of a class: what class of hers a member of the plugin's device type t is (its is_a)
	var untyped []string
	base := func(t string) bool { // a type with no class whose members arrive in the types under it (spec 21 §4)
		for _, up := range types.parent {
			if up == t {
				return true
			}
		}
		return false
	}
	class := func(c string) (string, string) {
		if !strings.HasPrefix(c, "*") {
			return c, ""
		}
		if k, ok := types.classOf(c[1:]); ok {
			return k, c[1:]
		}
		if !base(c[1:]) {
			untyped = append(untyped, c[1:])
		}
		return "", c[1:]
	}
	spelt := map[string]string{}
	for _, v := range sorted(verbs) {
		low := strings.ToLower(v)
		if was, twice := spelt[low]; twice {
			return nil, fmt.Errorf("the verbs %s and %s are one word to the language", was, v)
		}
		spelt[low] = v
	}
	var unknown []string
	verb := func(c string) string {
		if verbs == nil {
			return c
		}
		if v, ok := spelt[c]; ok {
			return v
		}
		unknown = append(unknown, c)
		return c
	}
	b := &Bridge{Plugin: domain, Domain: domain, Ontology: spoken, Verbs: verbs, Concepts: map[string]Concept{},
		Offers: map[string]Offer{}, Own: map[string]Own{}, Reports: map[string]Report{}, Noted: map[string][]string{},
		Measures: map[string]Measure{}, Rows: table}
	// each verb's meaning: one deed on one class; over the plugin's types of thing, one for each type (a base's row is
	// its types' rows, which the compiler writes too). Types that agree are one meaning; ones that differ are Kinds.
	kinds := map[string]map[string]DeedOn{}
	for _, r := range table["does"] {
		k, device := class(r[2])
		v := verb(r[0])
		if k == "" {
			continue // a base: its types say
		}
		if kinds[v] == nil {
			kinds[v] = map[string]DeedOn{}
		}
		if was, twice := kinds[v][device]; twice && was != (DeedOn{r[1], k}) {
			return nil, fmt.Errorf("does: %s is %s %s and %s %s: one deed on one class", v, was.Deed, was.Class, r[1], k)
		}
		kinds[v][device] = DeedOn{r[1], k}
	}
	if len(untyped) > 0 {
		slices.Sort(untyped)
		return nil, fmt.Errorf("no class of hers for the members of %s: is_a says nothing of them", strings.Join(slices.Compact(untyped), ", "))
	}
	for v, ks := range kinds {
		var one *DeedOn
		devices := sorted(ks)
		for _, t := range devices {
			if x := ks[t]; one == nil || *one == x {
				one = &x
			} else {
				one = nil
				break
			}
		}
		switch {
		case one != nil && len(devices) == 1:
			b.Offers[v] = Offer{Deed: one.Deed, Class: one.Class, Device: devices[0]}
		case one != nil:
			b.Offers[v] = Offer{Deed: one.Deed, Class: one.Class}
		default:
			b.Offers[v] = Offer{Kinds: ks}
		}
	}
	if len(types.parent) > 0 {
		b.Types = types.parent
	}
	for _, r := range table["passes"] {
		b.Own[verb(r[0])] = Own{Effects: "state"}
	}
	for _, r := range table["replays"] {
		verb(r[0])
		b.Kind = "replays"
	}
	if b.Kind != "" && len(b.Offers)+len(b.Own) > 0 {
		return nil, fmt.Errorf("it asks for earlier requests again, and has verbs of its own besides")
	}
	offer := func(p string, change func(o *Offer, r []string)) {
		for _, r := range table[p] {
			v := verb(r[0])
			if o, ok := b.Offers[v]; ok {
				change(&o, r)
				b.Offers[v] = o
			} else if _, own := b.Own[v]; !own || p != "runs" {
				err = fmt.Errorf("%s(%s): it is no deed of hers", p, strings.Join(r, ", "))
			}
		}
	}
	offer("told_by", func(o *Offer, r []string) {
		if o.Where == nil {
			o.Where = map[string]string{}
		}
		if r[2] == "any" {
			r[2] = "*"
		}
		o.Where[r[1]] = r[2]
	})
	offer("usual", func(o *Offer, _ []string) { o.Default = true })
	offer("persons", func(o *Offer, _ []string) { no := false; o.Hers = &no })
	offer("filled", func(o *Offer, r []string) {
		if o.Takes == nil {
			o.Takes = map[string]string{}
		}
		o.Takes[r[1]] = r[2]
	})
	offer("runs", func(o *Offer, r []string) { o.Cmd = r[1] })
	if err != nil {
		return nil, err
	}
	own := func(p string, change func(o *Own, r []string)) {
		for _, r := range table[p] {
			if o, ok := b.Own[verb(r[0])]; ok {
				change(&o, r)
				b.Own[verb(r[0])] = o
			}
		}
	}
	own("runs", func(o *Own, r []string) { o.Cmd = r[1] })
	own("drafts", func(o *Own, r []string) { o.Toward = verb(r[1]) })
	for _, r := range table["stands_for"] {
		k, _ := class(r[2])
		b.Concepts[r[0]] = Concept{Match: r[1], Class: k}
	}
	for _, p := range []string{"raises", "shows", "proposes", "happened", "notes"} {
		for _, r := range table[p] {
			r[2], _ = class(r[2])
		}
	}
	report := func(p string, change func(m *Report, r []string)) {
		for _, r := range table[p] {
			m := b.Reports[r[0]]
			change(&m, r)
			b.Reports[r[0]] = m
		}
	}
	report("reports", func(*Report, []string) {})
	report("gives", func(m *Report, r []string) { m.Frame = append(m.Frame, r[1]) })
	report("raises", func(m *Report, r []string) { m.Edges = append(m.Edges, r[1]+"("+r[2]+")") })
	report("shows", func(m *Report, r []string) { m.Readings = append(m.Readings, r[1]+"("+r[2]+")") })
	report("proposes", func(m *Report, r []string) { m.Idea = append(m.Idea, r[1:]...) })
	report("happened", func(m *Report, r []string) { m.Noted = append(m.Noted, r[1:]...) })
	report("opens_wait", func(m *Report, _ []string) { m.Waits = true })
	for _, r := range table["notes"] {
		if b.Noted[r[0]] != nil {
			return nil, fmt.Errorf("notes: %s is two deeds", r[0])
		}
		b.Noted[r[0]] = r[1:]
	}
	for _, r := range table["measures"] {
		b.Measures[r[0]] = Measure{r[1], r[2], r[3]}
	}
	// what an adapter said (steps/upcast-complete.md O3); a port built against a port.llp without them has none
	for _, r := range table["reads"] {
		if o, ok := b.Own[verb(r[0])]; ok {
			o.Reads, _ = class(r[1])
			b.Own[verb(r[0])] = o
		} else {
			return nil, fmt.Errorf("reads(%s, %s): it is no verb of its own", r[0], r[1])
		}
	}
	for _, r := range table["hosted"] {
		if o, ok := b.Own[verb(r[0])]; ok {
			o.Hosted = true
			b.Own[verb(r[0])] = o
		} else {
			return nil, fmt.Errorf("hosted(%s): it is no verb of its own", r[0])
		}
	}
	for _, r := range table["by"] {
		v := verb(r[0])
		if o, ok := b.Offers[v]; ok {
			o.By = map[string]string{r[1]: r[2]}
			b.Offers[v] = o
		} else if o, ok := b.Own[v]; ok {
			o.By = map[string]string{r[1]: r[2]}
			b.Own[v] = o
		} else {
			return nil, fmt.Errorf("by(%s, %s, %s): no verb of the domain's", r[0], r[1], r[2])
		}
	}
	for _, r := range table["reads_as"] {
		if b.ReadsAs == nil {
			b.ReadsAs = map[string]Reading{}
		}
		b.ReadsAs[r[0]] = Reading{r[1], r[2]}
	}
	for _, r := range table["signs"] {
		if b.Signs == nil {
			b.Signs = map[string]string{}
		}
		b.Signs[r[0]], _ = class(r[1])
	}
	for _, r := range table["reaches"] {
		v := verb(r[0])
		o, ok := b.Offers[v]
		if !ok {
			return nil, fmt.Errorf("reaches(%s, %s): it is no deed of the domain's", r[0], r[1])
		}
		o.Reaches = append(o.Reaches, r[1])
		b.Offers[v] = o
	}
	b.KnownAs = types.knownAs
	for _, r := range table["provides"] {
		if b.Provides == nil {
			b.Provides = map[string][]string{}
		}
		k, _ := class(r[1])
		b.Provides[r[0]] = append(b.Provides[r[0]], k)
	}
	if len(untyped) > 0 {
		slices.Sort(untyped)
		return nil, fmt.Errorf("no class of hers for the members of %s: is_a says nothing of them", strings.Join(slices.Compact(untyped), ", "))
	}
	if len(unknown) > 0 {
		slices.Sort(unknown)
		return nil, fmt.Errorf("not one of the domain's verbs: %s", strings.Join(slices.Compact(unknown), ", "))
	}
	return b, nil
}
