package metishome

// The home's tools as the conversation's LLM sees them: one per package, its
// intent schema (metispy metis.intents schema, ported) with the package's
// vocabulary written into the descriptions (FSTTM fsttm/feeds/metis.py
// describe(), ported): each intent's meaning, and for each string slot the
// names the rules know, so the model passes "lab ventilation", not "lab".

import (
	"fmt"
	"github.com/metis-lang-dev/metis-runtime/internal/host"
	"github.com/metis-lang-dev/metis-runtime/pkg/dagent"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// Tool is an OpenAI function tool spec.
type Tool struct {
	Type     string       `json:"type"`
	Function ToolFunction `json:"function"`
}

type ToolFunction struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

func names(vs []any) ([]any, error) {
	for _, v := range vs {
		if _, ok := v.(string); !ok {
			return nil, fmt.Errorf("enum value %v is not a name: quote it in intent.yaml", v)
		}
	}
	return vs, nil
}

func ref(types []any) map[string]any {
	return map[string]any{"type": "object", "properties": map[string]any{
		"type": map[string]any{"enum": types}, "description": map[string]any{"type": "string"},
		"attributes": map[string]any{"type": "object", "properties": map[string]any{
			"color": map[string]any{"type": "string"}, "size": map[string]any{"type": "string"},
			"material": map[string]any{"type": "string"}}}},
		"required": []any{"type", "description"}}
}

func slotSchema(s any) (map[string]any, error) {
	switch x := s.(type) {
	case string:
		if x == "number" || x == "string" {
			return map[string]any{"type": x}, nil
		}
	case map[string]any:
		if _, ok := x["calls"]; ok { // words for the host to find: a string to the model (dagent.SlotCalls)
			return map[string]any{"type": "string"}, nil
		}
		if e, ok := x["enum"].([]any); ok {
			n, err := names(e)
			return map[string]any{"enum": n}, err
		}
		if o, ok := x["object"].([]any); ok {
			n, err := names(o)
			return ref(n), err
		}
		if rl, ok := x["relations"].([]any); ok {
			rn, err := names(rl)
			if err != nil {
				return nil, err
			}
			rf, _ := x["reference"].([]any)
			fn, err := names(rf)
			return map[string]any{"type": "array", "items": map[string]any{"type": "object", "properties": map[string]any{
				"relation": map[string]any{"enum": rn}, "reference": ref(fn)}, "required": []any{"relation", "reference"}}}, err
		}
	}
	return nil, fmt.Errorf("slot %v: number | string | {enum} | {object} | {relations, reference} | {calls}", s)
}

// intentSpec is the part of intent.yaml the tools read, slots in their order.
type intentSpec struct {
	Verbs []struct {
		Verb    any    `yaml:"verb"`
		Meaning string `yaml:"meaning"`
	} `yaml:"verbs"`
	Slots    yaml.Node `yaml:"slots"`
	Guidance string    `yaml:"guidance"`
}

func verbNames(v any) []string {
	switch x := v.(type) {
	case string:
		return []string{x}
	case []any:
		var out []string
		for _, y := range x {
			if s, ok := y.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// toolFor is the package's tool: its manifest line and its schema, described.
// ToolFor is package pkg's tool under the catalog root: home_<pkg>, its intents and slots.
func ToolFor(root, pkg string) (Tool, error) {
	return toolFor(filepath.Join(root, "domains", pkg), pkg, root)
}

// ToolForDir is package pkg's tool from the folder with its intent.yaml, wherever it is: an installed plugin's own
// package (ontolink.Package's Dir) is not under the catalog's domains, and the home's map names none of its handles.
func ToolForDir(dir, pkg string) (Tool, error) { return toolFor(dir, pkg, "") }

// toolFor: root is the catalog whose home map names the package's devices ("": none).
func toolFor(dir, pkg, root string) (Tool, error) {
	b, err := os.ReadFile(filepath.Join(dir, "intent.yaml"))
	if err != nil {
		return Tool{}, err
	}
	var spec intentSpec
	if err := yaml.Unmarshal(b, &spec); err != nil {
		return Tool{}, fmt.Errorf("%s/intent.yaml: %w", pkg, err)
	}
	var verbs []any
	var meanings []string
	for _, v := range spec.Verbs {
		for _, n := range verbNames(v.Verb) {
			verbs = append(verbs, n)
			meanings = append(meanings, n+": "+v.Meaning)
		}
	}
	intent := map[string]any{"enum": verbs}
	if len(meanings) > 0 {
		intent["description"] = strings.Join(meanings, "; ")
	}
	props := map[string]any{"intent": intent}
	known, rank := knownWords(b, root)
	slots := &spec.Slots
	var cardVerbs []string
	for _, v := range spec.Verbs {
		cardVerbs = append(cardVerbs, verbNames(v.Verb)...)
	}
	strs := 0 // the string slots: the only one takes the package's names (a calls slot is one)
	for i := 0; i+1 < len(slots.Content); i += 2 {
		var v any
		if err := slots.Content[i+1].Decode(&v); err != nil {
			return Tool{}, err
		}
		_, isCalls, err := dagent.ParseSlotCalls(slots.Content[i].Value, v, cardVerbs)
		if err != nil {
			return Tool{}, fmt.Errorf("%s: %w", pkg, err)
		}
		if slots.Content[i+1].Value == "string" || isCalls {
			strs++
		}
	}
	for i := 0; i+1 < len(slots.Content); i += 2 {
		k := slots.Content[i].Value
		var v any
		if err := slots.Content[i+1].Decode(&v); err != nil {
			return Tool{}, err
		}
		s, err := slotSchema(v)
		if err != nil {
			return Tool{}, fmt.Errorf("%s: %w", pkg, err)
		}
		guide := slotGuidance(spec.Guidance, k) // what the package's guidance says of this slot
		if s["type"] == "string" {
			// a kind's names are this slot's when they are clearly its own: the slot named after the kind, the
			// package's only string slot, or its guidance naming them. Not every string slot's: a clock time
			// described as "one of 'leaving', 'going to bed'" was left out by the model (timers' at and
			// every, Nina's v0.3.0 acceptance, 2026-11-28)
			var said []string
			_, ofKind := known["room"] // the slot names a kind of the home's (rooms, devices)
			if k == "room" {
				said = known["room"]
			} else {
				ofKind = false
				for kind, ns := range known {
					if kind != "room" && (kind == k || strs == 1 || mentionsAny(guide, ns)) {
						said = append(said, ns...)
						ofKind = true
					}
				}
				orderBy(said, rank)
			}
			if len(said) == 0 && ofKind { // the home's map has none of it: she says so, never guesses one (an office
				// with no home provider, 2026-12-09: "which light? there are a few here")
				s["description"] = fmt.Sprintf("This place has no %s the rules know of: always pass the person's words for "+
					"it as said, even 'here' or 'the %s', and the rules answer that there is none; never name or guess one", k, k)
			}
			if len(said) > 0 {
				q := make([]string, len(said))
				for i, n := range said {
					q[i] = "'" + n + "'"
				}
				s["description"] = fmt.Sprintf("the %s as the rules name it: one of %s (use the full name, e.g. '%s', not "+
					"just the room); another name is passed as said and refused if unknown", k, strings.Join(q, ", "), said[0])
			}
		}
		if guide != "" {
			if d, _ := s["description"].(string); d != "" {
				s["description"] = guide + " " + d
			} else {
				s["description"] = guide
			}
		}
		props[k] = s
	}
	line := ""
	if mb, err := os.ReadFile(filepath.Join(dir, "domain.yaml")); err == nil {
		var man struct{ Line, Display string }
		if yaml.Unmarshal(mb, &man) == nil {
			line = man.Line
			if line == "" {
				line = man.Display
			}
		}
	}
	return Tool{Type: "function", Function: ToolFunction{
		Name: "home_" + pkg,
		Description: fmt.Sprintf("Ask the %s's rule engine (package %s) to act or answer: %s. "+
			"The rules decide; the result is their outcome.", host.PlaceWord(), pkg, line),
		Parameters: map[string]any{"type": "object", "properties": props, "required": []any{"intent"}},
	}}, nil
}

// knownWords: a card's handles' first words by kind, in the card's order; with root, the kinds the home's map binds
// named by the map's words (HandleWords) instead. What the tool tells the model of each slot's names.
func knownWords(b []byte, root string) (map[string][]string, map[string]int) {
	known := map[string][]string{}
	var hn yaml.Node
	_ = yaml.Unmarshal(b, &hn)
	if hs := mapValue(&hn, "handles"); hs != nil {
		for i := 0; i+1 < len(hs.Content); i += 2 {
			kind := hs.Content[i].Value
			roles := hs.Content[i+1]
			for j := 0; j+1 < len(roles.Content); j += 2 {
				if d := mapValue(roles.Content[j+1], "description"); d != nil && len(d.Content) > 0 {
					known[kind] = append(known[kind], d.Content[0].Value)
				}
			}
		}
	}
	rank := yamlRank(hn)
	if root != "" {
		if k := host.Kind(); k.Handles != nil { // the world names its devices (a home's map: its HandleWords)
			if kinds, order, words, ok := k.Handles(root); ok {
				known, rank = mapKnown(known, kinds, order, words)
			}
		}
	}
	return known, rank
}

// Handles: the words package pkg's card calls its handles of type typ by, in order (the home's map's for the kinds
// it binds): the names its tool gives the model, for a host that tells the person what there is (a mood the card
// has none of: "which mood: calm, cozy, ...?"). nil: the card has none of the type, or no such package.
func (s *Service) Handles(pkg, typ string) []string { return CardHandles(s.o.Root, pkg, typ) }

// CardHandles is Handles for the catalog at root.
func CardHandles(root, pkg, typ string) []string {
	b, err := os.ReadFile(filepath.Join(root, "domains", pkg, "intent.yaml"))
	if err != nil {
		return nil
	}
	known, rank := knownWords(b, root)
	out := slices.Clone(known[typ])
	orderBy(out, rank)
	return out
}

// HandleOf: the handle of package pkg's card, of type typ, that a person's word names, as its intent.yaml writes it:
// the handle's own name, or one of its description's words (case aside). ok false: none does, or the card does not
// read. For a host that must know a request's handle before the rules resolve it (a check that does nothing).
func (s *Service) HandleOf(pkg, typ, word string) (string, bool) {
	return CardHandleOf(s.o.Root, pkg, typ, word)
}

// CardHandleOf: HandleOf for the composition at root.
func CardHandleOf(root, pkg, typ, word string) (string, bool) {
	b, err := os.ReadFile(filepath.Join(root, "domains", pkg, "intent.yaml"))
	if err != nil {
		return "", false
	}
	var card struct {
		Handles map[string]map[string]struct {
			Description []string `yaml:"description"`
		} `yaml:"handles"`
	}
	if yaml.Unmarshal(b, &card) != nil {
		return "", false
	}
	w := strings.TrimSpace(word)
	for _, name := range slices.Sorted(maps.Keys(card.Handles[typ])) {
		if strings.EqualFold(name, w) || slices.ContainsFunc(card.Handles[typ][name].Description, func(d string) bool {
			return strings.EqualFold(d, w)
		}) {
			return name, true
		}
	}
	return "", false
}

// orderLike keeps the names in the order the handles are written (map iteration over kinds is not).
// mapKnown is known with the KINDS the world binds (ORDER and WORDS: its handles' words, as a home's map's
// HandleWords) named by the world's first words instead, and their rank in the world's order; the other kinds keep
// the card's words and rank after them.
func mapKnown(known map[string][]string, kinds []string, order, words map[string][]string) (map[string][]string, map[string]int) {
	out, rank := map[string][]string{}, map[string]int{}
	i := 0
	for _, kind := range kinds {
		if _, has := known[kind]; !has {
			continue
		}
		roles, ok := order[kind]
		if !ok {
			continue
		}
		out[kind] = []string{}
		for _, r := range roles {
			if w := words[r]; len(w) > 0 {
				out[kind] = append(out[kind], w[0])
				if _, seen := rank[w[0]]; !seen {
					rank[w[0]] = i
					i++
				}
			}
		}
	}
	for kind, ns := range known {
		if _, done := out[kind]; done {
			continue
		}
		out[kind] = ns
		for _, n := range ns {
			if _, seen := rank[n]; !seen {
				rank[n] = i
				i++
			}
		}
	}
	return out, rank
}

func orderBy(said []string, pos map[string]int) {
	for a := 1; a < len(said); a++ {
		for b := a; b > 0 && pos[said[b]] < pos[said[b-1]]; b-- {
			said[b], said[b-1] = said[b-1], said[b]
		}
	}
}

// yamlRank is each scalar's first position under the card's handles (the card's order).
func yamlRank(root yaml.Node) map[string]int {
	pos := map[string]int{}
	i := 0
	var walk func(n *yaml.Node)
	walk = func(n *yaml.Node) {
		if n.Kind == yaml.ScalarNode {
			if _, ok := pos[n.Value]; !ok {
				pos[n.Value] = i
				i++
			}
		}
		for _, c := range n.Content {
			walk(c)
		}
	}
	if hs := mapValue(&root, "handles"); hs != nil {
		walk(hs)
	}
	return pos
}

func mapValue(n *yaml.Node, key string) *yaml.Node {
	if n == nil {
		return nil
	}
	if n.Kind == yaml.DocumentNode && len(n.Content) > 0 {
		n = n.Content[0]
	}
	if n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i+1 < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}

// slotGuidance: the guidance's sentences that name slot k (`k`), joined.
func slotGuidance(g, k string) string {
	var out []string
	for _, sen := range strings.SplitAfter(strings.Join(strings.Fields(g), " "), ". ") {
		if strings.Contains(sen, "`"+k+"`") {
			out = append(out, strings.TrimSpace(sen))
		}
	}
	return strings.Join(out, " ")
}

// mentionsAny: whether text names one of ns, as a word or words (case and punctuation aside).
func mentionsAny(text string, ns []string) bool {
	norm := func(x string) string {
		return " " + strings.Join(strings.Fields(strings.ToLower(strings.Map(func(r rune) rune {
			if strings.ContainsRune("\"',();:.`", r) {
				return ' '
			}
			return r
		}, x))), " ") + " "
	}
	t := norm(text)
	for _, n := range ns {
		if n := norm(n); n != "  " && strings.Contains(t, n) {
			return true
		}
	}
	return false
}
