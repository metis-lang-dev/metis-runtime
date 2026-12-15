package ontolink

import (
	"os"
	"sort"
	"testing"
	"time"
)

// TestWhatAQuestionCosts times whole questions through the host (opt in: ONTOLINK_COST=1): the director's beat, its
// conclusions read back and taken away, the link's journal. The rules' own time is metis-lang runtime/tools/live_bench.
func TestWhatAQuestionCosts(t *testing.T) {
	if os.Getenv("ONTOLINK_COST") == "" {
		t.Skip("ONTOLINK_COST is not set")
	}
	r := newRig(t)
	r.readings = []string{"level_is(temperature,here,high)", "level_is(humidity,outside,low)", "at(cooking,here)", "at(rest,here)", "part(evening)"}
	for _, q := range []struct {
		name string
		ask  func() error
	}{
		{"nothing to conclude", func() error { _, err := r.Consider(Frame{}, "became(light,here,fair)"); return err }},
		{"a deed asked", func() error { _, _, err := r.Ask("owner", "devices", "ON", Frame{}); return err }},
		{"why is it hot", func() error { _, err := r.Consider(Frame{}, "became(temperature,here,high)"); return err }},
	} {
		var took []time.Duration
		steps := 0
		r.Fired = func(_ Frame, _ string, f []Fired) { steps = len(f) }
		for i := 0; i < 400; i++ {
			r.Context, r.Notes = nil, nil
			at := time.Now()
			if err := q.ask(); err != nil {
				t.Fatal(err)
			}
			took = append(took, time.Since(at))
		}
		first := took[0]
		sort.Slice(took, func(i, j int) bool { return took[i] < took[j] })
		t.Logf("%-20s first %v, median %v, 95%% %v (%d steps)", q.name, first, took[200], took[380], steps)
	}
}
