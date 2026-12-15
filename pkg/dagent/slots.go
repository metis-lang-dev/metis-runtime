package dagent

import (
	"fmt"
	"slices"
	"sort"
)

// SlotCalls is an intent.yaml slot that names things of the world in the person's words, for its host to find:
//
//	slots:
//	  except: {calls: home, many: true, verbs: [NIGHT, AWAY], ask: "Which room or light should I leave as it is?"}
//
// The rules never hold it (it rides to the host); the host checks that each part calls exactly one thing, and asks
// Ask when none or several do. For the tools and the grammar it is a string slot, as `except: string` was.
type SlotCalls struct {
	Calls string   `json:"calls"` // the world it names things of: home
	Many  bool     `json:"many"`  // several, separated by commas
	Verbs []string `json:"verbs"` // the verbs it goes with; empty: every verb of the card
	Ask   string   `json:"ask"`   // the card's question when a part calls nothing or several things; empty: the host's own
}

// SlotCallsWorlds: the worlds a slot may call things of.
var SlotCallsWorlds = []string{"home"}

// ParseSlotCalls reads one slot's declaration: ok false when it is not of the calls form (a number, string, enum,
// object or relations slot); an error when it is, and is not well formed. verbs: the card's own, to check Verbs by.
func ParseSlotCalls(slot string, v any, verbs []string) (SlotCalls, bool, error) {
	m, isMap := v.(map[string]any)
	if !isMap {
		return SlotCalls{}, false, nil
	}
	w, has := m["calls"]
	if !has {
		return SlotCalls{}, false, nil
	}
	var s SlotCalls
	bad := func(f string, a ...any) (SlotCalls, bool, error) {
		return SlotCalls{}, true, fmt.Errorf("slot %s: "+f, append([]any{slot}, a...)...)
	}
	var unknown []string
	for k := range m {
		switch k {
		case "calls", "many", "verbs", "ask":
		default:
			unknown = append(unknown, k)
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return bad("%v is no key of a calls slot (calls, many, verbs, ask)", unknown)
	}
	if s.Calls, _ = w.(string); !slices.Contains(SlotCallsWorlds, s.Calls) {
		return bad("calls %v: one of %v", w, SlotCallsWorlds)
	}
	if x, has := m["many"]; has {
		b, isBool := yaml11Bool(x)
		if !isBool {
			return bad("many %v: true or false", x)
		}
		s.Many = b
	}
	if x, has := m["verbs"]; has {
		vs, isList := x.([]any)
		if !isList || len(vs) == 0 {
			return bad("verbs %v: a list of the card's verbs", x)
		}
		for _, v := range vs {
			n, isStr := v.(string)
			if !isStr || len(verbs) > 0 && !slices.Contains(verbs, n) {
				return bad("verb %v is not one of the card's (%v)", v, verbs)
			}
			s.Verbs = append(s.Verbs, n)
		}
	}
	if x, has := m["ask"]; has {
		q, isStr := x.(string)
		if !isStr || q == "" {
			return bad("ask %v: the question, in words", x)
		}
		s.Ask = q
	}
	return s, true, nil
}

// For: whether the slot goes with verb (its Verbs, or every verb).
func (s SlotCalls) For(verb string) bool { return len(s.Verbs) == 0 || slices.Contains(s.Verbs, verb) }

// CardVerbs: the verbs an intent.yaml's `verbs` names (a row's verb, or a list of them).
func CardVerbs(raw any) []string {
	rows, _ := raw.([]any)
	out := []string{}
	for _, r := range rows {
		m, _ := r.(map[string]any)
		switch v := m["verb"].(type) {
		case string:
			out = append(out, v)
		case []any:
			for _, x := range v {
				if n, ok := x.(string); ok {
					out = append(out, n)
				}
			}
		}
	}
	return out
}

// yaml11Bool: a bool as py's YAML (1.1) reads one: yaml.v3 leaves yes, no, on and off as words (the twins agree).
func yaml11Bool(x any) (bool, bool) {
	switch v := x.(type) {
	case bool:
		return v, true
	case string: // PyYAML's: not y or n, and only these spellings
		switch v {
		case "yes", "Yes", "YES", "on", "On", "ON":
			return true, true
		case "no", "No", "NO", "off", "Off", "OFF":
			return false, true
		}
	}
	return false, false
}
