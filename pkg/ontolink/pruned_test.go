package ontolink

import (
	"os"
	"path/filepath"
	"testing"
)

// the tree of her classes the tests walk: humidifying and lighting under function, mowing and cleaning under
// procedure (nina-narratives classes; humidifying and mowing are ported: only a plugin's port brings them)
func prunedTables(pruned ...string) *Tables {
	t := &Tables{Classes: map[string]bool{}, Above: map[string]string{
		"humidifying": "function", "lighting": "function", "function": "occurrence",
		"mowing": "procedure", "cleaning": "procedure", "procedure": "activity", "activity": "occurrence"}}
	for c := range t.Above {
		t.Classes[c] = true
	}
	t.Prune(pruned)
	return t
}

// a switch offers begin on function (HA's switch says no more than on and off); a robot vacuum begin on procedure
func prunedBridge() *Bridge {
	return &Bridge{Offers: map[string]Offer{
		"switch_on":  {Deed: "begin", Class: "function"},
		"vacuum_run": {Deed: "begin", Class: "procedure"},
	}}
}

// A class the image dropped is never judged as the class above it: "start humidifying" finds no offer, though a
// switch offers begin on function, and "start mowing" none, though a vacuum offers begin on procedure.
func TestAPrunedClassFindsNoOffer(t *testing.T) {
	tb, b := prunedTables("humidifying", "mowing"), prunedBridge()
	for _, c := range []string{"humidifying", "mowing"} {
		if v, why := verbFor(b, tb, "begin", c, Frame{}); v != "" || why != "no_plugin" {
			t.Errorf("begin %s: got %q (%s), want no offer: a pruned class climbs to nothing", c, v, why)
		}
		if tb.Classes[c] {
			t.Errorf("%s is pruned and still one of Classes", c)
		}
	}
	// what is not pruned walks as before
	if v, _ := verbFor(b, tb, "begin", "lighting", Frame{}); v != "switch_on" {
		t.Errorf("begin lighting: got %q, want switch_on", v)
	}
	if v, _ := verbFor(b, tb, "begin", "cleaning", Frame{}); v != "vacuum_run" {
		t.Errorf("begin cleaning: got %q, want vacuum_run", v)
	}
}

// CONTROL: unpruned, the same walk climbs as it always did: humidifying to the switch, mowing to the vacuum.
func TestUnprunedTheWalkIsAsBefore(t *testing.T) {
	tb, b := prunedTables(), prunedBridge()
	for c, want := range map[string]string{"humidifying": "switch_on", "mowing": "vacuum_run"} {
		if v, _ := verbFor(b, tb, "begin", c, Frame{}); v != want {
			t.Errorf("CONTROL begin %s: got %q, want %q", c, v, want)
		}
	}
}

// The pruned list is the director's sidecar's "pruned"; a sidecar with none, or no sidecar, prunes nothing.
func TestThePrunedListIsTheSidecars(t *testing.T) {
	dir := t.TempDir()
	if got, err := PrunedOf(dir); err != nil || len(got) != 0 {
		t.Fatalf("no sidecar: got %v, %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sidecar.json"), []byte(`{"format": 1, "events": [], "pruned": ["humidifying", "mowing"]}`), 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := PrunedOf(dir)
	if err != nil || len(got) != 2 || got[0] != "humidifying" || got[1] != "mowing" {
		t.Fatalf("got %v, %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(dir, "sidecar.json"), []byte(`{"format": 1, "events": []}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := PrunedOf(dir); err != nil || len(got) != 0 {
		t.Fatalf("no pruned key: got %v, %v", got, err)
	}
}
