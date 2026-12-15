package ontolink

import (
	"fmt"
	"slices"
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

// readRows: each predicate's rows, without those that stand for a type's members yet to come (`*t`).
func readRows(rows string) (map[string][][]string, error) {
	lines := strings.Split(strings.TrimRight(rows, "\n"), "\n")
	for len(lines) > 0 && strings.HasPrefix(lines[0], "#") {
		lines = lines[1:]
	}
	if len(lines) == 0 || lines[0] != "W 1" {
		return nil, fmt.Errorf("no port: its first line is not `W 1` (metisc --rows)")
	}
	table, pred := map[string][][]string{}, ""
	for i, l := range lines[1:] {
		f := strings.Fields(l)
		switch {
		case len(f) == 0:
		case f[0] == "E" || f[0] == "T":
			pred = ""
		case f[0] == "H" && len(f) == 2:
			pred = f[1]
			table[pred] = nil
		case f[0] == "h" && pred != "" && len(f) > 1:
			if n, known := portRows[pred]; known && len(f)-1 != n {
				return nil, fmt.Errorf("%s %s: %d values, not %d", pred, strings.Join(f[1:], " "), len(f)-1, n)
			}
			if !strings.HasPrefix(f[1], "*") {
				table[pred] = append(table[pred], f[1:])
			}
		default:
			return nil, fmt.Errorf("line %d: %q is no line of a port", i+2, l)
		}
	}
	for _, p := range sorted(portRows) {
		if _, there := table[p]; !there {
			return nil, fmt.Errorf("it says nothing under %s: it was built against another port.llp", p)
		}
	}
	return table, nil
}

// ReadPort reads a domain's rows into what her link knows of it. verbs: the domain's own (its intent.yaml), whose
// spelling a verb keeps (a constant of the language is in lower case: heat_on is HEAT_ON); nil for a member with no
// card, its rules' own commands.
func ReadPort(domain, rows string, verbs map[string]bool) (*Bridge, error) {
	table, err := readRows(rows)
	if err != nil {
		return nil, err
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
		Measures: map[string]Measure{}}
	for _, r := range table["does"] {
		b.Offers[verb(r[0])] = Offer{Deed: r[1], Class: r[2]}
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
		b.Concepts[r[0]] = Concept{Match: r[1], Class: r[2]}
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
	if len(unknown) > 0 {
		slices.Sort(unknown)
		return nil, fmt.Errorf("not one of the domain's verbs: %s", strings.Join(slices.Compact(unknown), ", "))
	}
	return b, nil
}
