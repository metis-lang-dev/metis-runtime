package dagent

import (
	"encoding/json"
	"sort"
	"strings"
)

// Pred is a predicate as its program declares it: the sidecar's entry for it (spec 21 §6, metis-lang sidecar.ml), with
// its %% doc, its argument types in declared order, and its marks (spec 00 `mark`). The language gives a mark no
// meaning: it is the host's word, written beside the pred in the rules instead of in the host's code.
type Pred struct {
	Name  string   `json:"name"`
	Doc   string   `json:"doc"`
	Args  []string `json:"args"`
	Marks []Mark   `json:"marks,omitempty"`
}

// Mark is one mark of a pred: `@ends(pursuing)` is {ends, [pursuing]}.
type Mark struct {
	Name string   `json:"name"`
	Args []string `json:"args"`
}

// Mark reports whether the pred has the mark, and its arguments (the first such mark's).
func (p Pred) Mark(name string) ([]string, bool) {
	for _, m := range p.Marks {
		if m.Name == name {
			return m.Args, true
		}
	}
	return nil, false
}

// Pos is the position of the k-th argument (from 0) of the type typ, or -1.
func (p Pred) Pos(typ string, k int) int {
	for i, t := range p.Args {
		if t == typ {
			if k == 0 {
				return i
			}
			k--
		}
	}
	return -1
}

// Term is a ground atom: its predicate and its arguments, as the runtime writes it (`p(a,b)`, `p`).
type Term struct {
	Pred string
	Args []string
}

// ParseTerm reads the runtime's canonical atom: `name` or `name(a,b,…)`, its arguments constants (no nesting, as
// the wire has none). The one parser of an atom for a host: never a regular expression of its own.
func ParseTerm(s string) (Term, bool) {
	s = strings.TrimSpace(s)
	i := strings.IndexByte(s, '(')
	if i < 0 {
		if s == "" || strings.ContainsAny(s, "), ") {
			return Term{}, false
		}
		return Term{Pred: s}, true
	}
	if i == 0 || !strings.HasSuffix(s, ")") || strings.ContainsAny(s[:i], "), ") {
		return Term{}, false
	}
	inner := s[i+1 : len(s)-1]
	if inner == "" || strings.ContainsAny(inner, "()") { // "p()" is no term: a bare name is written "p"
		return Term{}, false
	}
	t := Term{Pred: s[:i]}
	for _, a := range strings.Split(inner, ",") {
		a = strings.TrimSpace(a)
		if a == "" {
			return Term{}, false
		}
		t.Args = append(t.Args, a)
	}
	return t, true
}

// String is the canonical atom again: ParseTerm(t.String()) == t.
func (t Term) String() string {
	if len(t.Args) == 0 {
		return t.Pred
	}
	return t.Pred + "(" + strings.Join(t.Args, ",") + ")"
}

// By is the term's first argument of the declared type typ (its pred's declaration p): pursuing(wish,temperature,fair)
// By "quality" is temperature. False when p is not its pred, the arity differs, or no argument has that type.
func (t Term) By(p Pred, typ string) (string, bool) { return t.ByN(p, typ, 0) }

// ByN is the k-th (from 0) argument of the type typ, for a pred that names one type twice (raise(quality, level,
// quality, level)).
func (t Term) ByN(p Pred, typ string, k int) (string, bool) {
	if p.Name != t.Pred || len(p.Args) != len(t.Args) {
		return "", false
	}
	i := p.Pos(typ, k)
	if i < 0 {
		return "", false
	}
	return t.Args[i], true
}

// Preds are the preds of a script (the sidecar's `script`: every card's atoms; the first entry of a name wins, the
// served card's coming first).
func Preds(script json.RawMessage) (map[string]Pred, error) {
	var cards []ScriptCard
	if err := json.Unmarshal(script, &cards); err != nil {
		return nil, err
	}
	out := map[string]Pred{}
	for _, c := range cards {
		for _, p := range c.Atoms {
			if _, ok := out[p.Name]; !ok {
				out[p.Name] = p
			}
		}
	}
	return out, nil
}

// Marked are the preds with the mark, by name.
func Marked(preds map[string]Pred, mark string) []Pred {
	var out []Pred
	for _, p := range preds {
		if _, ok := p.Mark(mark); ok {
			out = append(out, p)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Preds are the agent's preds, from its program's sidecar script (nil when it has none).
func (a *Agent) Preds() map[string]Pred {
	if a == nil || a.P == nil || len(a.P.Script) == 0 {
		return nil
	}
	p, err := Preds(a.P.Script)
	if err != nil {
		return nil
	}
	return p
}

// ParseFired reads an event's name as the runtime writes it, `rule` or `rule[X=a,Y=b]`: its rule and its bindings,
// variable → value (nil for a rule with no variables). The one parser of a fired event's name for a host: a binding is
// read by its variable, never cut out of the text.
func ParseFired(name string) (rule string, bindings map[string]string, ok bool) {
	name = strings.TrimSpace(name)
	i := strings.IndexByte(name, '[')
	if i < 0 {
		if name == "" || strings.ContainsAny(name, "[]=, ") {
			return "", nil, false
		}
		return name, nil, true
	}
	if i == 0 || !strings.HasSuffix(name, "]") || strings.ContainsAny(name[:i], "]=, ") {
		return "", nil, false
	}
	inner := name[i+1 : len(name)-1]
	if inner == "" || strings.ContainsAny(inner, "[]") {
		return "", nil, false
	}
	b := map[string]string{}
	for _, kv := range strings.Split(inner, ",") {
		v, c, cut := strings.Cut(strings.TrimSpace(kv), "=")
		if !cut || v == "" || c == "" {
			return "", nil, false
		}
		if _, twice := b[v]; twice {
			return "", nil, false
		}
		b[v] = c
	}
	return name[:i], b, true
}
