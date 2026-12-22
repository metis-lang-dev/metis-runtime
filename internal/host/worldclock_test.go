package host

import (
	"math"
	"os"
	"path/filepath"
	"testing"
	"time"

	semhome "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/home"
)

type noDevice struct{}

func (noDevice) Do(kind, role, op string, value any) bool { return true }

// The world's own settles are stamped by the embedding's clock when it gives one (nina-testing R1, 2026-12-18: a
// harness's simulated clock was 79 days ahead of the machine's; her timer's deadline was set on hers while the world
// settled on the machine's, and the timer never rang). CONTROL: with none given, the machine's.
func TestTheWorldSettlesOnTheEmbeddingsClock(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "world"), 0o755)
	p := filepath.Join(root, "world", "home.map.json")
	if err := os.WriteFile(p, []byte(fiveRooms), 0o644); err != nil {
		t.Fatal(err)
	}
	sm, err := semhome.LoadMap(p)
	if err != nil {
		t.Fatal(err)
	}
	ahead := float64(time.Date(2027, 3, 8, 9, 0, 0, 0, time.UTC).Unix())
	for _, c := range []struct {
		name string
		now  func() float64
		want func() float64
	}{{"the embedding's clock", func() float64 { return ahead }, func() float64 { return ahead }},
		{"CONTROL: none given", nil, Now}} {
		w := semhome.New(sm, semhome.DefaultParams)
		var at []float64
		apply := func(ev semhome.Event) (semhome.Out, error) {
			if ev.Kind == "settle" {
				at = append(at, ev.At)
			}
			return w.Apply(ev)
		}
		s := &Shared{Root: root, Sem: homeOf{w}, Apply: applyOf(apply), Device: noDevice{}, Now: c.now}
		h, err := s.Home()
		if err != nil {
			t.Fatal(err)
		}
		sem, ok := h.Back.(*HomeSem)
		if !ok {
			t.Fatalf("%s: not the semantic world: %T", c.name, h.Back)
		}
		sem.Settle()
		if len(at) != 1 || math.Abs(at[0]-c.want()) > 5 {
			t.Errorf("%s: settled at %v, want about %.0f", c.name, at, c.want())
		}
	}
}
