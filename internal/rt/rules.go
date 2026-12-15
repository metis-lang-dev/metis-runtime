package rt

/*
#include <stdlib.h>
#include <metis_rt.h>
*/
import "C"

import (
	"iter"
	"slices"
	"sort"
	"strings"
	"unsafe"
)

// A program is carried as its ground events (ground.wire) or as its rules (rules.wire, metis-lang spec/21). The
// runtime matches rules against the state: its event table then holds the events met so far, and what a program can
// ever do is asked of the rules (Every).

// Rule is one rule of a rule program, as written.
type Rule struct {
	Name                              string
	Stage, Post                       int // Post: a link's destination, -1 for a clause
	Weight                            float64
	Vars, Types                       []string
	Consume, Produce, Persist, Guards []string // "in_room(X,R)"
}

// Kind is "link" or "clause".
func (r Rule) Kind() string { return Def{Post: r.Post}.Kind() }

// Touches reports whether the rule takes, leaves or reads an atom of one of the predicates.
func (r Rule) Touches(preds ...string) bool {
	for _, side := range [][]string{r.Consume, r.Produce, r.Persist} {
		for _, a := range side {
			if slices.Contains(preds, Pred(a)) {
				return true
			}
		}
	}
	return false
}

// Pred is an atom's predicate.
func Pred(atom string) string {
	p, _, _ := strings.Cut(atom, "(")
	return p
}

// Matched reports whether the loaded program is carried as its rules.
func (r *Runtime) Matched() bool {
	var m C.int
	return r.check(C.metis_rt_matched(r.p, &m)) == nil && m != 0
}

// Rules are a rule program's rules in the program's order; none for a ground one.
func (r *Runtime) Rules() ([]Rule, error) {
	var n C.size_t
	if err := r.check(C.metis_rt_n_rules(r.p, &n)); err != nil {
		return nil, err
	}
	out := make([]Rule, int(n))
	for i := range out {
		var d C.metis_rt_rule_def
		if err := r.check(C.metis_rt_rule_at(r.p, C.size_t(i), &d)); err != nil {
			return nil, err
		}
		out[i] = Rule{Name: C.GoString(d.name), Stage: int(d.stage), Post: int(d.post), Weight: float64(d.weight),
			Vars: goStrings(d.vars, d.n_vars), Types: goStrings(d.types, d.n_vars),
			Consume: goStrings(d.consume, d.n_consume), Produce: goStrings(d.produce, d.n_produce),
			Persist: goStrings(d.persist, d.n_persist), Guards: goStrings(d.guards, d.n_guards)}
	}
	return out, nil
}

// cStrings copies strings into C memory, the array too; free frees all of it.
func cStrings(ss []string) (arr **C.char, free func()) {
	n := max(len(ss), 1)
	arr = (**C.char)(C.malloc(C.size_t(n) * C.size_t(unsafe.Sizeof(uintptr(0)))))
	cs := unsafe.Slice(arr, n)
	for i, s := range ss {
		cs[i] = C.CString(s)
	}
	return arr, func() {
		for i := range ss {
			C.free(unsafe.Pointer(cs[i]))
		}
		C.free(unsafe.Pointer(arr))
	}
}

// Instances are the names of the rule's events that agree with the values given its variables, whatever the state
// holds, sorted; at most limit (0: all). It serves both kinds of program.
func (r *Runtime) Instances(rule string, given map[string]string, limit int) ([]string, error) {
	vars := make([]string, 0, len(given))
	for v := range given {
		vars = append(vars, v)
	}
	sort.Strings(vars)
	vals := make([]string, len(vars))
	for i, v := range vars {
		vals[i] = given[v]
	}
	cr := C.CString(rule)
	defer C.free(unsafe.Pointer(cr))
	av, freeVars := cStrings(vars)
	defer freeVars()
	ac, freeVals := cStrings(vals)
	defer freeVals()
	var names **C.char
	var n C.size_t
	if err := r.check(C.metis_rt_instances(r.p, cr, av, ac, C.size_t(len(vars)), C.size_t(limit), &names, &n)); err != nil {
		return nil, err
	}
	return goStrings(names, n), nil
}

// Every ranges over what the program can ever do, of the rules that keep accepts (nil: of all). A ground program's
// events come from its table, in wire order. A rule program's are worked out from its rules, rule by rule and by name,
// with Index and Canon -1: none is put in the event table, so give keep when few rules are meant.
func (r *Runtime) Every(keep func(rule string) bool) iter.Seq[Def] {
	if !r.Matched() {
		return func(yield func(Def) bool) {
			n, _ := r.NEvents()
			for i := 0; i < n; i++ {
				if keep != nil {
					if name, err := r.EventName(i); err != nil || !keep(RuleOf(name)) {
						continue
					}
				}
				if d, err := r.EventAt(i); err != nil || !yield(d) {
					return
				}
			}
		}
	}
	return func(yield func(Def) bool) {
		rules, err := r.Rules()
		if err != nil {
			return
		}
		for _, rule := range rules {
			if keep != nil && !keep(rule.Name) {
				continue
			}
			names, err := r.Instances(rule.Name, nil, 0)
			if err != nil {
				return
			}
			for _, name := range names {
				b := Bindings(name)
				if !yield(Def{Index: -1, Canon: -1, Stage: rule.Stage, Post: rule.Post, Weight: rule.Weight, Name: name,
					Consume: ground(rule.Consume, b), Produce: ground(rule.Produce, b), Persist: ground(rule.Persist, b)}) {
					return
				}
			}
		}
	}
}

// Touching is a filter for Every: the rules with an atom of one of the predicates. A ground program does not know its
// rules' atoms ahead, so there it accepts every rule.
func (r *Runtime) Touching(preds ...string) func(rule string) bool {
	rules, err := r.Rules()
	if err != nil || len(rules) == 0 {
		return nil
	}
	in := map[string]bool{}
	for _, x := range rules {
		in[x.Name] = in[x.Name] || x.Touches(preds...)
	}
	return func(rule string) bool { return in[rule] }
}

// RuleOf is the rule of an event's name.
func RuleOf(name string) string {
	rule, _, _ := strings.Cut(name, "[")
	return rule
}

// Bindings are an event's variables and values, read from its name: "go[P=tag3]".
func Bindings(name string) map[string]string {
	_, vs, ok := strings.Cut(strings.TrimSuffix(name, "]"), "[")
	if !ok {
		return nil
	}
	b := map[string]string{}
	for _, v := range strings.Split(vs, ",") {
		if x, c, ok := strings.Cut(v, "="); ok {
			b[x] = c
		}
	}
	return b
}

// ground puts the values into a side's atoms: each atom once with its count, by name.
func ground(side []string, b map[string]string) []Count {
	n := map[string]int{}
	for _, a := range side {
		pred, args, ok := strings.Cut(strings.TrimSuffix(a, ")"), "(")
		if !ok {
			n[a]++
			continue
		}
		ts := strings.Split(args, ",")
		for i, t := range ts {
			if c, ok := b[t]; ok {
				ts[i] = c
			}
		}
		n[pred+"("+strings.Join(ts, ",")+")"]++
	}
	out := make([]Count, 0, len(n))
	for a, k := range n {
		out = append(out, Count{a, k})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Atom < out[j].Atom })
	return out
}

// MaskRules replaces the mask by rule: every clause of the rules named. It serves both kinds of program.
func (r *Runtime) MaskRules(names []string) error {
	arr, free := cStrings(names)
	defer free()
	return r.check(C.metis_rt_mask_rules(r.p, arr, C.size_t(len(names))))
}

// Member declares a run-time member of an open type ("type room open."): atoms over it may be held from now on. The
// members are part of the snapshot.
func (r *Runtime) Member(typ, name string) error {
	ct, cn := C.CString(typ), C.CString(name)
	defer C.free(unsafe.Pointer(ct))
	defer C.free(unsafe.Pointer(cn))
	return r.check(C.metis_rt_member(r.p, ct, cn))
}

// MemberLeave takes a run-time member away; refused while the state holds an atom over it.
func (r *Runtime) MemberLeave(name string) error {
	cn := C.CString(name)
	defer C.free(unsafe.Pointer(cn))
	return r.check(C.metis_rt_member_leave(r.p, cn))
}
