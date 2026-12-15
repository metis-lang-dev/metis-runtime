package metishome

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/metis-lang-dev/metis-runtime/pkg/dagent"
	"gopkg.in/yaml.v3"
)

// the scenes card as nina-live writes it, its `except` slot in the form given ("string", or the calls form)
func scenesCard(except string) string {
	return `verbs:
  - {verb: NIGHT, meaning: "the night scene"}
  - {verb: AWAY, meaning: "the away scene"}
  - {verb: MOOD, meaning: "the home's mood"}
slots:
  mood: string
  except: ` + except + `
guidance: |
  ` + "`except`" + ` names what NIGHT or AWAY should leave as it is: rooms or lights, as the person calls them.
map:
  - {verb: NIGHT, atom: "cmd_scene(night)", act: scene}
  - {verb: AWAY, atom: "cmd_scene(away)", act: scene}
  - {verb: MOOD, atom: "cmd_mood({mood:mood})", act: scene}
handles:
  mood:
    calm: {description: ["calm"]}
`
}

const exceptCalls = `{calls: home, many: true, verbs: [NIGHT, AWAY], ask: "Which room or light should I leave as it is?"}`

func cardDir(t *testing.T, card string) string {
	d := t.TempDir()
	if err := os.WriteFile(filepath.Join(d, "intent.yaml"), []byte(card), 0o644); err != nil {
		t.Fatal(err)
	}
	return d
}

// A slot that calls things of the home is a string to the model: the tool made from the card is the same, byte for
// byte, as with `except: string` (her voice is asked the same), and the card's declaration is the host's to read
// (dagent.Spec.Slots). CONTROL: the string slots are not in Spec.Slots.
func TestASlotThatCallsTheHomeIsAStringToTheModel(t *testing.T) {
	tool := func(except string) string {
		tl, err := ToolForDir(cardDir(t, scenesCard(except)), "scenes")
		if err != nil {
			t.Fatal(err)
		}
		b, _ := json.Marshal(tl)
		return string(b)
	}
	if a, b := tool("string"), tool(exceptCalls); a != b {
		t.Errorf("the tool moved:\n%s\n%s", a, b)
	}
	d := cardDir(t, scenesCard(exceptCalls))
	s, err := dagent.LoadSpec(filepath.Join(d, "intent.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]dagent.SlotCalls{"except": {Calls: "home", Many: true, Verbs: []string{"NIGHT", "AWAY"},
		Ask: "Which room or light should I leave as it is?"}}
	if !reflect.DeepEqual(s.Slots, want) {
		t.Errorf("Spec.Slots %+v", s.Slots)
	}
	if !s.Slots["except"].For("NIGHT") || s.Slots["except"].For("MOOD") {
		t.Error("the slot's verbs")
	}
}

// What is not a calls slot is refused by the tools and by the agent alike, in the slot's name.
var badCalls = []string{
	`{calls: garden}`,
	`{calls: home, many: yes please}`,
	`{calls: home, verbs: [SLEEP]}`,
	`{calls: home, verbs: []}`,
	`{calls: home, ask: ""}`,
	`{calls: home, leave: true}`,
}

func TestAMalformedCallsSlotIsRefused(t *testing.T) {
	for _, bad := range badCalls {
		d := cardDir(t, scenesCard(bad))
		if _, err := ToolForDir(d, "scenes"); err == nil || !strings.Contains(err.Error(), "slot except") {
			t.Errorf("%s: the tool: %v", bad, err)
		}
		if _, err := dagent.LoadSpec(filepath.Join(d, "intent.yaml")); err == nil || !strings.Contains(err.Error(), "slot except") {
			t.Errorf("%s: the agent: %v", bad, err)
		}
	}
}

// The twins agree (nina-controller, adhoc-to-rules H3): for the same intent.yaml, metispy's metis.intents gives each
// slot the same schema as the tools here, and the same calls declarations as dagent.Spec.Slots; what one refuses the
// other refuses. Skips without a metispy checkout (METISPY, else ../metispy beside this one).
func TestTheTwinsReadACallsSlotAlike(t *testing.T) {
	py := os.Getenv("METISPY")
	if py == "" {
		py, _ = filepath.Abs("../../../metispy")
	}
	if _, err := os.Stat(filepath.Join(py, "metis", "intents", "__init__.py")); err != nil {
		t.Skipf("no metispy checkout at %s (METISPY)", py)
	}
	const script = `
import json, sys, yaml
import metis.intents as m
spec = yaml.safe_load(open(sys.argv[1]))
try:
    out = {"slots": {k: m.slot_schema(s) for k, s in spec["slots"].items()}, "calls": m.slots_calls(spec)}
    m.schema(spec)
except ValueError as e:
    out = {"error": str(e)}
print(json.dumps(out))
`
	pyRead := func(path string) map[string]any {
		cmd := exec.Command("python3", "-c", script, path)
		cmd.Env = append(os.Environ(), "PYTHONPATH="+py)
		b, err := cmd.Output()
		if err != nil {
			t.Fatalf("metispy: %v", err)
		}
		var out map[string]any
		if err := json.Unmarshal(b, &out); err != nil {
			t.Fatalf("metispy: %v: %s", err, b)
		}
		return out
	}
	asJSON := func(v any) any {
		b, _ := json.Marshal(v)
		var x any
		_ = json.Unmarshal(b, &x)
		return x
	}
	cards := []string{"string", exceptCalls, `{calls: home}`, `{calls: home, verbs: [AWAY]}`,
		`{calls: home, many: yes}`, `{calls: home, many: off}`, `{calls: home, many: Yes}`, // YAML 1.1's words (claudia)
		`{calls: home, many: y}`, `{calls: home, many: yEs}`} // words to PyYAML too: refused by both
	for _, c := range append(cards, badCalls...) {
		path := filepath.Join(cardDir(t, scenesCard(c)), "intent.yaml")
		theirs := pyRead(path)
		s, err := dagent.LoadSpec(path)
		if err != nil {
			if _, refused := theirs["error"]; !refused {
				t.Errorf("%s: refused here (%v), not by metispy: %v", c, err, theirs)
			}
			continue
		}
		if e, refused := theirs["error"]; refused {
			t.Errorf("%s: refused by metispy (%v), not here", c, e)
			continue
		}
		var spec struct{ Slots map[string]any }
		b, _ := os.ReadFile(path)
		if err := yaml.Unmarshal(b, &spec); err != nil {
			t.Fatal(err)
		}
		ours := map[string]any{}
		for k, v := range spec.Slots {
			sc, err := slotSchema(v)
			if err != nil {
				t.Fatal(err)
			}
			ours[k] = sc
		}
		calls := map[string]dagent.SlotCalls{}
		for k, v := range s.Slots {
			if v.Verbs == nil {
				v.Verbs = []string{}
			}
			calls[k] = v
		}
		if !reflect.DeepEqual(asJSON(ours), theirs["slots"]) {
			t.Errorf("%s: slot schemas %v, metispy's %v", c, asJSON(ours), theirs["slots"])
		}
		if !reflect.DeepEqual(asJSON(calls), theirs["calls"]) {
			t.Errorf("%s: calls %v, metispy's %v", c, asJSON(calls), theirs["calls"])
		}
	}
}
