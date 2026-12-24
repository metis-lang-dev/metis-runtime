package metishome

import (
	"github.com/metis-lang-dev/metis-runtime/internal/host"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// A kind's names go to the slot that is theirs, not to every string slot; each slot carries its guidance
// (Nina's v0.3.0 acceptance: timers' at and every were "one of 'leaving', 'going to bed'", and left out).
func TestEachSlotGetsItsOwnNamesAndGuidance(t *testing.T) {
	desc := func(pkg, slot string) string {
		tl, err := ToolFor("testdata/tools", pkg)
		if err != nil {
			t.Fatal(err)
		}
		p, _ := tl.Function.Parameters["properties"].(map[string]any)
		s, _ := p[slot].(map[string]any)
		d, _ := s["description"].(string)
		return d
	}
	for _, c := range []struct {
		pkg, slot, has, hasNot string
	}{
		{"timers", "at", "HH:MM", "'leaving'"},
		{"timers", "every", "weekdays", "'leaving'"},
		{"timers", "subject", "in the person's words", "'leaving'"},
		{"timers", "occasion", "'leaving'", ""},
		{"agenda", "summary", "in the person's words", "'shopping'"},
		{"agenda", "start", "YYYY-MM-DDTHH:MM", "'shopping'"},
		{"agenda", "list", "'shopping'", ""},
		{"agenda", "calendar", "'nina'", ""},
		{"temperament", "moment", "'emergency'", "'playful'"},
		{"temperament", "mood", "'playful'", "'emergency'"},
		{"glow", "colour", "'amber'", ""},
		{"glow", "words", "verbatim", "'amber'"},
		{"lights", "device", "the device as the rules name it", ""}, // the only string slot: the names stay
	} {
		d := desc(c.pkg, c.slot)
		if !strings.Contains(d, c.has) || (c.hasNot != "" && strings.Contains(d, c.hasNot)) {
			t.Errorf("%s.%s: want %q, not %q, in %q", c.pkg, c.slot, c.has, c.hasNot, d)
		}
	}
}

// A kind the world has none of: the slot says there is none, so the voice passes the words and the rules refuse
// (plagiator, 2026-12-09: an office with no provider of the kind answered "which light? there are a few here").
// CONTROL: the card's own names without a world.
func TestASlotOfAKindTheMapHasNoneOfSaysSo(t *testing.T) {
	desc := func(slot string) string {
		tl, err := ToolFor("testdata/tools", "lights")
		if err != nil {
			t.Fatal(err)
		}
		p, _ := tl.Function.Parameters["properties"].(map[string]any)
		s, _ := p[slot].(map[string]any)
		d, _ := s["description"].(string)
		return d
	}
	withKind(t, host.WorldKind{})
	if d := desc("device"); !strings.Contains(d, "'living room light'") {
		t.Fatalf("CONTROL: no world, the card's names: %q", d)
	}
	withKind(t, noneOfAKind)
	if d := desc("device"); !strings.Contains(d, "no device the rules know of") || strings.Contains(d, "living room") {
		t.Errorf("device: %q", d)
	}
}

// An installed plugin's package is read where it is: its card is the same as from a catalog's domains.
func TestToolForDirReadsAPackageWhereItIs(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "domains", "kitchen")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	spec := "verbs:\n  - {verb: COOK, meaning: start cooking a recipe}\n  - {verb: STOP, meaning: stop cooking}\nslots:\n  recipe: string\n"
	if err := os.WriteFile(filepath.Join(dir, "intent.yaml"), []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	apart := filepath.Join(t.TempDir(), "dir") // as an install has it: not under domains/
	if err := os.CopyFS(apart, os.DirFS(dir)); err != nil {
		t.Fatal(err)
	}
	got, err := ToolForDir(apart, "kitchen")
	if err != nil {
		t.Fatal(err)
	}
	want, err := ToolFor(root, "kitchen")
	if err != nil {
		t.Fatal(err)
	}
	if got.Function.Name != "home_kitchen" || !reflect.DeepEqual(got, want) {
		t.Errorf("apart %+v\nunder domains %+v", got, want)
	}
	if _, err := ToolForDir(filepath.Join(t.TempDir(), "none"), "kitchen"); err == nil {
		t.Error("CONTROL: a folder with no intent.yaml gave a card")
	}
}

// A card's handles of a type, as its tool names them to the model, for a host that tells the person what there is
// (adhoc-to-rules H2: "which mood: calm, cozy, ...?"). In the card's order; the world's words for the kinds it
// binds. CONTROL: a type the card has none of, and a package that is not there, give none.
func TestACardsHandlesOfAType(t *testing.T) {
	withKind(t, host.WorldKind{})
	if got := CardHandles("testdata/tools", "glow", "offer"); !reflect.DeepEqual(got,
		[]string{"warm", "amber", "sunset", "ember", "white", "daylight", "cool"}) {
		t.Errorf("glow's offers: %q", got)
	}
	if got := CardHandles("testdata/tools", "lights", "room"); !reflect.DeepEqual(got, []string{"bedroom", "living room", "kitchen"}) {
		t.Errorf("the rooms: %q", got)
	}
	withKind(t, noneOfAKind)
	if got := CardHandles("testdata/tools", "lights", "light"); len(got) != 0 {
		t.Errorf("a world with no lights: %q", got)
	}
	if got := CardHandles("testdata/tools", "glow", "room"); got != nil && len(got) != 0 {
		t.Errorf("CONTROL: glow has no rooms: %q", got)
	}
	if got := CardHandles("testdata/tools", "nothing", "room"); got != nil {
		t.Errorf("CONTROL: no package: %q", got)
	}
}

// noneOfAKind is a world that binds the kinds light and room and has none of either (its handles' words).
var noneOfAKind = host.WorldKind{Name: "stub", Handles: func(string) ([]string, map[string][]string, map[string][]string, bool) {
	return []string{"light", "room"}, map[string][]string{"light": {}, "room": {}}, map[string][]string{}, true
}}

// What a model reads of a tool, and when the director stayed busy, names the place by the registered world's own word
// for it; a world that says none, and no world at all, is a home as before.
func TestTheToolsSentencesNameThePlaceByTheWorldsWord(t *testing.T) {
	dir := t.TempDir()
	spec := "verbs:\n  - {verb: COOK, meaning: start cooking a recipe}\nslots:\n  recipe: string\n"
	if err := os.WriteFile(filepath.Join(dir, "intent.yaml"), []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	says := func() string {
		tool, err := ToolForDir(dir, "kitchen")
		if err != nil {
			t.Fatal(err)
		}
		if tool.Function.Name != "home_kitchen" {
			t.Fatalf("the tool's name is not the place's to change: %q", tool.Function.Name)
		}
		return tool.Function.Description
	}
	const asBefore = "Ask the home's rule engine (package kitchen) to act or answer: "
	withKind(t, host.WorldKind{})
	if d := says(); !strings.HasPrefix(d, asBefore) || gateBusy() != GateBusy {
		t.Errorf("no world registered: %q, busy %q", d, gateBusy())
	}
	withKind(t, host.WorldKind{Name: "a world that says no word"})
	if d := says(); !strings.HasPrefix(d, asBefore) || gateBusy() != GateBusy {
		t.Errorf("a world with no word for its place: %q, busy %q", d, gateBusy())
	}
	withKind(t, host.WorldKind{Name: "boat", Place: "boat"})
	if d := says(); !strings.HasPrefix(d, "Ask the boat's rule engine (package kitchen) to act or answer: ") || strings.Contains(d, "home") {
		t.Errorf("a boat: %q", d)
	}
	if b := gateBusy(); !strings.Contains(b, "busy with something else in the boat.") || strings.Contains(b, "home") ||
		len(b) != len(GateBusy) {
		t.Errorf("busy, on a boat: %q", b)
	}
}
