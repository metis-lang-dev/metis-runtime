package ontolink

import (
	"fmt"
	"slices"
	"strings"
)

// A plugin's port is what it says of itself in her terms, as rows its compiler has checked against her ontology
// (nina-narratives ontology/port/port.llp): which deed on which class each verb is, what tells it from the others, what
// its sensors measure. `metisc --rows` writes them (metis-lang spec/21 §4); this reads them. A row that is wrong never gets here:
// a verb with no deed, with two, with one that does not apply is refused where the plugin is built.

// Measure is what one of a plugin's sensors observes when it reads true.
type Measure struct{ Quality, Sphere, Level string }

// Port is a plugin's rows.
type Port struct {
	Offers   map[string]Offer
	Own      map[string]Own
	Measures map[string]Measure
}

// ReadPort reads the rows. verbs: the domain's own (its intent.yaml), whose spelling a verb keeps (a constant of the
// language is in lower case: heat_on is HEAT_ON); nil for a member with no card, its rules' commands as they are.
func ReadPort(rows string, verbs map[string]bool) (*Port, error) {
	lines := strings.Split(strings.TrimRight(rows, "\n"), "\n")
	for len(lines) > 0 && strings.HasPrefix(lines[0], "#") {
		lines = lines[1:]
	}
	if len(lines) == 0 || lines[0] != "W 1" {
		return nil, fmt.Errorf("no port: its first line is not `W 1` (metisc --rows)")
	}
	spelt := map[string]string{}
	for v := range verbs {
		low := strings.ToLower(v)
		if was, twice := spelt[low]; twice {
			return nil, fmt.Errorf("the verbs %s and %s are one word to the language", min(was, v), max(was, v))
		}
		spelt[low] = v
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
		case f[0] == "h" && pred != "":
			table[pred] = append(table[pred], f[1:])
		default:
			return nil, fmt.Errorf("line %d: %q is no line of a port", i+2, l)
		}
	}
	// wants: her port unit's predicates. One that is missing is another version of it, not a plugin with nothing to say.
	rowsOf := func(p string, width int) ([][]string, error) {
		got, there := table[p]
		if !there {
			return nil, fmt.Errorf("it says nothing under %s: it was built against another port.llp", p)
		}
		for _, r := range got {
			if len(r) != width {
				return nil, fmt.Errorf("%s %s: %d values, not %d", p, strings.Join(r, " "), len(r), width)
			}
		}
		return got, nil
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
	out := &Port{Offers: map[string]Offer{}, Own: map[string]Own{}, Measures: map[string]Measure{}}
	does, err := rowsOf("does", 3)
	if err != nil {
		return nil, err
	}
	for _, r := range does {
		if strings.HasPrefix(r[0], "*") {
			continue // what every verb of an open type would be: no verb yet
		}
		out.Offers[verb(r[0])] = Offer{Deed: r[1], Class: r[2]}
	}
	offer := func(p, c string, change func(*Offer)) error {
		if strings.HasPrefix(c, "*") {
			return nil
		}
		o, ok := out.Offers[verb(c)]
		if !ok {
			return fmt.Errorf("%s %s: it is no deed", p, c)
		}
		change(&o)
		out.Offers[verb(c)] = o
		return nil
	}
	told, err := rowsOf("told_by", 3)
	if err != nil {
		return nil, err
	}
	for _, r := range told {
		x := r[2]
		if x == "any" {
			x = "*"
		}
		if err := offer("told_by", r[0], func(o *Offer) {
			if o.Where == nil {
				o.Where = map[string]string{}
			}
			o.Where[r[1]] = x
		}); err != nil {
			return nil, err
		}
	}
	for p, change := range map[string]func(*Offer){
		"usual":   func(o *Offer) { o.Default = true },
		"persons": func(o *Offer) { no := false; o.Hers = &no },
	} {
		got, err := rowsOf(p, 1)
		if err != nil {
			return nil, err
		}
		for _, r := range got {
			if err := offer(p, r[0], change); err != nil {
				return nil, err
			}
		}
	}
	passes, err := rowsOf("passes", 1)
	if err != nil {
		return nil, err
	}
	for _, r := range passes {
		if !strings.HasPrefix(r[0], "*") {
			out.Own[verb(r[0])] = Own{Effects: "state"}
		}
	}
	measures, err := rowsOf("measures", 4)
	if err != nil {
		return nil, err
	}
	for _, r := range measures {
		if !strings.HasPrefix(r[0], "*") {
			out.Measures[r[0]] = Measure{r[1], r[2], r[3]}
		}
	}
	if len(unknown) > 0 {
		slices.Sort(unknown)
		return nil, fmt.Errorf("not one of the domain's verbs: %s", strings.Join(slices.Compact(unknown), ", "))
	}
	for _, v := range sorted(verbs) {
		_, offered := out.Offers[v]
		if _, own := out.Own[v]; !offered && !own {
			return nil, fmt.Errorf("its verb %s is neither offered nor its own", v)
		}
	}
	return out, nil
}
