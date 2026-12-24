package ontolink

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// Her link reads her through the director's image and her own port, never her sources (s-30d5fdc4 X2, the runtime's
// side): her predicates are the ones the image declares, its routing set apart; her class tree is her port's sub_class.
func TestTheTablesAreTheImageAndHerPort(t *testing.T) {
	r := newRig(t)
	onto := filepath.Join(r.src, "ontology")
	tb, err := TablesOf(r.ruleNames(), r.dir.Dir, onto)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"mentioned", "taken_back", "lent", "level_is"} {
		if !tb.Preds[p] {
			t.Errorf("%s: a predicate of hers the image declares, not known", p)
		}
	}
	for _, p := range routing {
		if tb.Preds[p] {
			t.Errorf("%s: the director's routing taken for hers", p)
		}
	}
	if len(tb.Above) < 50 || tb.Above["cooking"] != "procedure" || !tb.within("cooking", "activity") {
		t.Errorf("her class tree: %d classes, cooking under %q", len(tb.Above), tb.Above["cooking"])
	}
	// CONTROL: her port without its sub_class rows, and no image: refused, never an empty tree or no predicates
	raw, err := os.ReadFile(filepath.Join(onto, "port", "her.rows"))
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	on := false
	for _, l := range strings.Split(string(raw), "\n") {
		if f := strings.Fields(l); len(f) > 0 && (f[0] == "H" || f[0] == "E" || f[0] == "T") {
			on = len(f) == 2 && f[0] == "H" && f[1] == "sub_class"
		}
		if !on {
			kept = append(kept, l)
		}
	}
	bare := t.TempDir()
	os.MkdirAll(filepath.Join(bare, "port"), 0o755)
	os.WriteFile(filepath.Join(bare, "port", "her.rows"), []byte(strings.Join(kept, "\n")), 0o644)
	if _, err := TablesOf(r.ruleNames(), r.dir.Dir, bare); err == nil || !strings.Contains(err.Error(), "sub_class") {
		t.Errorf("her port without her tree: %v", err)
	}
	if _, err := TablesOf(r.ruleNames(), "", onto); err == nil {
		t.Errorf("no director image, and her predicates known")
	}
	if ps, err := PredsOf(r.dir.Dir); err != nil || !slices.Contains(ps, "sent") {
		t.Errorf("the image's own predicates, its routing among them: %v %v", len(ps), err)
	}
}

// A DIRECTOR'S OWN CLOCK IS NOT HERS (nina-live TestOfficeBindingSelectsTheRuntimeCatalogue): the office director
// declares beside its routing a clock over its specialists (changed(domain), tick_s(domain), age_of(domain, age)).
// Taken for hers, a question had to put age_of back while the clock moved it, and the director failed every question.
// A predicate over the composition's types (domain, kind) is the director's; hers stay hers. CONTROL: her still and
// level_is, and a predicate of hers added beside the clock, are known.
func TestADirectorsOwnClockIsNotHers(t *testing.T) {
	r := newRig(t)
	img := t.TempDir()
	raw, err := os.ReadFile(filepath.Join(r.dir.Dir, "sidecar.json"))
	if err != nil {
		t.Fatal(err)
	}
	var sc map[string]any
	if err := json.Unmarshal(raw, &sc); err != nil {
		t.Fatal(err)
	}
	card := sc["script"].([]any)[0].(map[string]any)
	card["atoms"] = append(card["atoms"].([]any),
		map[string]any{"name": "age_of", "doc": "", "args": []any{"domain", "age"}},
		map[string]any{"name": "tick_s", "doc": "", "args": []any{"domain"}},
		map[string]any{"name": "her_probe", "doc": "", "args": []any{"class", "sphere"}})
	b, _ := json.Marshal(sc)
	if err := os.WriteFile(filepath.Join(img, "sidecar.json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	tb, err := TablesOf(r.ruleNames(), img, filepath.Join(r.src, "ontology"))
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"age_of", "tick_s", "sent", "active"} {
		if tb.Preds[p] {
			t.Errorf("%s: the director's own, taken for hers", p)
		}
	}
	for _, p := range []string{"her_probe", "level_is", "mentioned"} {
		if !tb.Preds[p] {
			t.Errorf("CONTROL: %s, hers, not known", p)
		}
	}
}

// Which classes are judged before her director is her composition's to say, and her link reads it from the director's
// image as it reads who may do what: the ground instances of her rule unjudged. CONTROL: a composition without the
// unit has none, and its other tables are as they were.
func TestTheJudgedClassesAreTheImages(t *testing.T) {
	r := newRig(t)
	onto := filepath.Join(r.src, "ontology")
	names := r.ruleNames()
	plain, err := TablesOf(names, r.dir.Dir, onto)
	if err != nil {
		t.Fatal(err)
	}
	if plain.Judged == nil || len(plain.Judged) != 0 {
		t.Fatalf("CONTROL: a composition that judges nothing: %v", plain.Judged)
	}
	tb, err := TablesOf(append(slices.Clone(names), "unjudged[K=heating]", "unjudged[K=cooling]", "judged[K=music]", "unjudged_too[K=lighting]"), r.dir.Dir, onto)
	if err != nil {
		t.Fatal(err)
	}
	if len(tb.Judged) != 2 || !tb.Judged["heating"] || !tb.Judged["cooling"] {
		t.Errorf("the judged classes: %v", tb.Judged)
	}
	if len(tb.Applying) != len(plain.Applying) || len(tb.Allowed) != len(plain.Allowed) || len(tb.Classes) != len(plain.Classes) || len(tb.Binds) != len(plain.Binds) {
		t.Error("the rule moved another table")
	}
	if !ofOntology("unjudged") || ofOntology("judged") {
		t.Error("which rules the tables are read from")
	}
	// the rule under another variable's name: refused aloud, never read as a composition that judges nothing
	if _, err := TablesOf(append(slices.Clone(names), "unjudged[J=heating]"), r.dir.Dir, onto); err == nil || !strings.Contains(err.Error(), "names no class") {
		t.Errorf("a rule unjudged that names no class: %v", err)
	}
}
