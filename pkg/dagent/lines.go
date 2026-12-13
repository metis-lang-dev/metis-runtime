package dagent

import (
	"regexp"
	"strings"
)

// words is a name in words (py narrator.words).
func words(s string) string { return strings.ReplaceAll(s, "_", " ") }

var slotRe = regexp.MustCompile(`\{(\w+)\}`)
var bindsRe = regexp.MustCompile(`^[^\[]+\[(.*)\]$`)

// bindings of a ground event's name: rule[K=v,…] -> {K: v} (py's dict
// over the split; the last of a repeated key wins)
func bindings(name string) map[string]string {
	out := map[string]string{}
	m := bindsRe.FindStringSubmatch(name)
	if m == nil {
		return out
	}
	for _, b := range strings.Split(m[1], ",") {
		if k, v, ok := strings.Cut(b, "="); ok {
			out[k] = v
		}
	}
	return out
}

// bindLine is py narrator.bind_line: a %% line with its {P}/{T} slots filled
// from the event's bindings in display names -> (the line, the names filled).
func bindLine(doc, name string, display func(string) string) (string, []string) {
	b := bindings(name)
	var used []string
	out := slotRe.ReplaceAllStringFunc(doc, func(s string) string {
		k := slotRe.FindStringSubmatch(s)[1]
		v, ok := b[k]
		if !ok {
			return s
		}
		d := display(v)
		used = append(used, d)
		return d
	})
	return out, used
}

// BindLine is a %% sentence with its {K} slots filled from a ground rule's bindings (name[K=v,…]), each value as
// display says it (nil: in words); a slot the rule does not bind stays as it is.
func BindLine(doc, rule string, display func(string) string) string {
	if display == nil {
		display = words
	}
	line, _ := bindLine(doc, rule, display)
	return line
}

// FiredSince are the rules the agent's shell fired since its row n, in order (a line put in is none): each ground, its
// %% sentence unbound and bound by the replier's display, its probability, what it took and left.
// Sentence is a rule's %% sentence, its slots not bound ("" none): by the rule's name or a ground name of it
// (local[Q=freshness,...]). One sentence per rule, from the program's docs: a host that keeps what a rule concluded
// keeps the rule, and binds its sentence when it says it (BindLine).
func (a *Agent) Sentence(name string) string {
	if a == nil || a.Replier == nil {
		return ""
	}
	rule, base := ruleBase(name)
	if doc, ok := a.Replier.Docs[base]; ok {
		return doc
	}
	return a.Replier.Docs[rule]
}

func (a *Agent) FiredSince(n int) []TraceRow {
	if a == nil || a.Sh == nil || n < 0 || n > len(a.Sh.Rows) {
		return nil
	}
	var out []TraceRow
	for _, r := range a.Sh.Rows[n:] {
		if r.Kind == "exo" {
			continue
		}
		row := TraceRow{Kind: r.Kind, Rule: r.Ev.Name, P: r.Ev.P}
		if a.Sh.P != nil {
			row.Doc = a.Sh.P.Doc(r.Ev.Index).Line
		}
		if a.Replier != nil {
			row.Line, _ = a.Replier.Line(r.Ev.Name)
		} else {
			row.Line = BindLine(row.Doc, r.Ev.Name, nil)
		}
		for _, c := range r.Ev.Consume {
			row.Consume = append(row.Consume, c.Atom)
		}
		for _, c := range r.Ev.Produce {
			row.Produce = append(row.Produce, c.Atom)
		}
		out = append(out, row)
	}
	return out
}
