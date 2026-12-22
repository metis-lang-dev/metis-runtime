package metishome

import (
	"path/filepath"
	"reflect"
	"testing"
)

// prunedGate: a director gate that only records the classes Open gives it (Pruner)
type prunedGate struct {
	fakeGate
	pruned []string
	given  bool
}

func (g *prunedGate) Attach(Asker)           {}
func (g *prunedGate) Beat() error            { return nil }
func (g *prunedGate) Prune(classes []string) { g.pruned, g.given = classes, true }

// The gate takes the classes the director's image dropped (metis-lang spec 21 §11), read by Open from the director's
// sidecar, before any call: extra, a ported category no member's port reaches. CONTROL: not ported, nothing is
// pruned, and the gate is given an empty list.
func TestTheGateTakesTheDirectorsPrunedClasses(t *testing.T) {
	for _, ported := range []bool{true, false} {
		edit := func(domains string) {
			dir := filepath.Join(domains, fixtureDirector, "director.llp")
			if ported {
				editFile(t, dir, "", "type ported < category {extra}.\n")
			} else { // CONTROL: a category like any other
				editFile(t, dir, "type category {whole first second}.", "type category {whole first second extra}.")
			}
			editFile(t, dir, "sub(first, whole).", "sub(first, whole). sub(extra, whole).")
			editFile(t, filepath.Join(domains, "composition.yaml"), "", "given: {ported: [ports]}\n")
		}
		g := &prunedGate{fakeGate: fakeGate{ask: pass}}
		o := Options{Composed: true, GateOf: func(DirectorImage) (DirectorGate, error) { return g, nil }}
		openedWith(t, o, fixturePackage, edit, nil)
		want := []string(nil)
		if ported {
			want = []string{"extra"}
		}
		if !g.given || !reflect.DeepEqual(g.pruned, want) {
			t.Errorf("ported %v: the gate was given %v (%v), want %v", ported, g.pruned, g.given, want)
		}
	}
}
