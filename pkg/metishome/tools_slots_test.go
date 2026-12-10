package metishome

import (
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

// A kind the home's map has none of: the slot says there is none, so her voice passes the words and the rules refuse
// (plagiator, 2026-12-09: an office with no home provider answered "which light? there are a few here").
// CONTROL: the card's own names without a map.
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
	t.Setenv("METIS_HOME_MAP", filepath.Join(t.TempDir(), "none.json"))
	if d := desc("device"); !strings.Contains(d, "'living room light'") {
		t.Fatalf("CONTROL: no map, the card's names: %q", d)
	}
	p := filepath.Join(t.TempDir(), "home.map.json")
	if err := os.WriteFile(p, []byte(`{"rooms": {}, "lights": {}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Setenv("METIS_HOME_MAP", p)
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
