package metishome

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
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
// sidecar, before any call: humidifying, a ported class no port of hers reaches. CONTROL: not ported, nothing is
// pruned, and the gate is given an empty list.
func TestTheGateTakesTheDirectorsPrunedClasses(t *testing.T) {
	for _, ported := range []bool{true, false} {
		beforeBuild = func(root string) {
			f := filepath.Join(root, "ontology", "classes", "facts.llp")
			extra := "sub_class(humidifying, function).\n"
			if ported {
				extra += "type ported < class {humidifying}.\n"
			} else { // CONTROL: one of her classes like any other
				raw, _ := os.ReadFile(f)
				os.WriteFile(f, []byte(strings.Replace(string(raw), " unnamed_c}", " unnamed_c humidifying}", 1)), 0o644)
			}
			a, _ := os.OpenFile(f, os.O_APPEND|os.O_WRONLY, 0)
			a.WriteString(extra)
			a.Close()
			comp := filepath.Join(root, "domains", "composition.yaml")
			raw, _ := os.ReadFile(comp)
			if !strings.Contains(string(raw), "\ngiven:") {
				os.WriteFile(comp, append(raw, []byte("given: {ported: [ports]}\n")...), 0o644)
			}
		}
		g := &prunedGate{fakeGate: fakeGate{ask: pass}}
		o := Options{Composed: true, Packages: herPackages, GateOf: func(DirectorImage) (DirectorGate, error) { return g, nil }}
		s, _ := openedWith(t, o, "air", nil)
		beforeBuild = nil
		_ = s
		want := []string(nil)
		if ported {
			want = []string{"humidifying"}
		}
		if !g.given || !reflect.DeepEqual(g.pruned, want) {
			t.Errorf("ported %v: the gate was given %v (%v), want %v", ported, g.pruned, g.given, want)
		}
	}
}
