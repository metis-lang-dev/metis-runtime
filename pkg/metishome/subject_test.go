package metishome

import (
	"github.com/metis-lang-dev/metis-runtime/pkg/homeworld"

	"context"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/metis-lang-dev/metis-runtime/internal/host"
	semhome "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/home"
)

// flat is a provider's discovery: two rooms, three lights, the kitchen's presence sensor.
func flat() *semhome.Discovered {
	onoff := map[string]map[string]string{"power": {"off": "off", "*": "on"}}
	return &semhome.Discovered{Source: "ha",
		Rooms: []semhome.DRoom{{UID: "a1", Name: "Kitchen", Presence: "binary_sensor.kitchen_presence"}, {UID: "a2", Name: "Living room"}},
		Devices: []semhome.DDevice{
			{UID: "d1", Name: "Kitchen ceiling light", Room: "a1", Kind: "light", Entity: "light.kitchen_ceiling", Can: []string{"power"}, Read: onoff},
			{UID: "d2", Name: "Counter lamp", Room: "a1", Kind: "light", Entity: "light.counter", Can: []string{"power"}, Read: onoff},
			{UID: "d3", Name: "Living room light", Room: "a2", Kind: "light", Entity: "light.living", Can: []string{"power"}, Read: onoff},
		}}
}

// house is a fake provider: its devices' states, an order carried as Home Assistant would (the state read back).
type house struct {
	mu      sync.Mutex
	w       *semhome.Home
	carried []string
	refuse  map[string]bool
}

func (h *house) read(entity, state string) {
	if _, err := h.w.Apply(semhome.Event{At: host.Now(), Kind: "ha_state", HA: &semhome.HAState{EntityID: entity, State: state}}); err != nil {
		panic(err)
	}
}

func (h *house) Carry(o semhome.Order) error {
	h.mu.Lock()
	h.carried = append(h.carried, o.Act+" "+o.Entity)
	refused := h.refuse[o.Entity]
	h.mu.Unlock()
	if refused {
		return context.DeadlineExceeded
	}
	h.read(o.Entity, map[string]string{"turn_on": "on", "turn_off": "off"}[o.Act])
	return nil
}

func (h *house) took() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := h.carried
	h.carried = nil
	return out
}

// TestASubjectPackageServesTheDiscoveredHome: her running host on the subject model. The package names no device;
// the home is the semantic world's, as its provider found it. A call's target is a selection, the rules decide on
// the world's frame of it, the deed's orders go to the provider, what was left is said; what the world sees happen
// is brought to the rules with its subject.
func TestASubjectPackageServesTheDiscoveredHome(t *testing.T) {
	t.Run("the world's writer", func(t *testing.T) { subjectHome(t, false) })
	// an embedding that writes the world (Nina's log): it applies every event, and hands each settle's occurrences in
	t.Run("an embedding's log", func(t *testing.T) { subjectHome(t, true) })
}

func subjectHome(t *testing.T, logged bool) {
	t.Setenv("METIS_HOME_HA", "")
	root := filepath.Join(t.TempDir(), "home")
	if out, err := exec.Command("cp", "-r", "testdata/subject", root).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	var err error
	m, err := semhome.LoadMap(filepath.Join(root, "world", "home.map.json"))
	if err != nil {
		t.Fatal(err)
	}
	w := semhome.New(m, semhome.DefaultParams)
	if _, err := w.Apply(semhome.Event{At: host.Now(), Kind: "discovered", Home: flat()}); err != nil {
		t.Fatal(err)
	}
	hs := &house{w: w, refuse: map[string]bool{}}
	for _, e := range []string{"light.kitchen_ceiling", "light.counter", "light.living"} {
		hs.read(e, "off")
	}
	hs.read("binary_sensor.kitchen_presence", "on")
	var mu sync.Mutex
	var said []string
	var s *Service
	var apply func(semhome.Event) (semhome.Out, error)
	if logged {
		var logMu sync.Mutex
		apply = func(ev semhome.Event) (semhome.Out, error) {
			logMu.Lock()
			out, err := w.Apply(ev)
			logMu.Unlock()
			if ev.Kind == "settle" && s != nil {
				s.Occurred(out.Occurred)
			}
			return out, err
		}
	}
	s, err = Open(Options{Root: root, Packages: []string{"home"}, Records: "off", Sem: homeworld.Of(w), Apply: homeworld.ApplyOf(apply), Device: &fakeDevice{}, Carrier: hs,
		OnReasoning: func(r Reasoning) {
			mu.Lock()
			said = append(said, r.Line)
			mu.Unlock()
		}})
	if err != nil {
		t.Fatal(err)
	}
	defer beating(s)()
	call := func(args map[string]any) Outcome {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		return s.Call(ctx, "home_home", args)
	}
	tools := s.Tools()
	if len(tools) != 1 || tools[0].Function.Name != "home_home" {
		t.Fatalf("the tools: %+v", tools)
	}

	o := call(map[string]any{"intent": "ON", "device": "kitchen ceiling light"})
	if o.Status != "done" || !slices.Equal(hs.took(), []string{"turn_on light.kitchen_ceiling"}) {
		t.Fatalf("one light on: %+v", o)
	}
	o = call(map[string]any{"intent": "ON", "device": "kitchen ceiling light"})
	if o.Status != "refused" || hs.took() != nil {
		t.Fatalf("on again: %+v", o)
	}
	o = call(map[string]any{"intent": "ON", "room": "kitchen", "kind": "light"})
	if got := hs.took(); o.Status != "done" || !slices.Equal(got, []string{"turn_on light.counter"}) ||
		!strings.HasSuffix(o.Text, " Left: kitchen ceiling light (already so).") {
		t.Fatalf("the kitchen's lights on: %+v, carried %v", o, got)
	}
	o = call(map[string]any{"intent": "OFF", "device": "no such lamp"})
	if o.Status != "refused" || hs.took() != nil {
		t.Fatalf("a lamp the home lacks: %+v", o)
	}
	hs.refuse["light.living"] = true
	o = call(map[string]any{"intent": "ON", "device": "living room light"})
	if o.Status != "failed" || !strings.Contains(o.Text, "Not reached: living room light.") || !slices.Equal(hs.took(), []string{"turn_on light.living"}) {
		t.Fatalf("a provider that refuses: %+v", o)
	}
	// the failure is what is told of the call too, not the rule's "I do it" (her voice and her log hear it: nina-live)
	if strings.HasPrefix(o.Text, "I do it") {
		t.Fatalf("a failed call says it was done: %q", o.Text)
	}
	mu.Lock()
	toldFailed := slices.ContainsFunc(said, func(l string) bool { return strings.Contains(l, "Not reached: living room light.") })
	mu.Unlock()
	if !toldFailed {
		t.Fatalf("the failure was not told: %q", said)
	}
	// the refused order taken back: asked again, it is tried again, not "already so" (Pascal, 2026-12-12)
	o = call(map[string]any{"intent": "ON", "device": "living room light"})
	if o.Status != "failed" || !slices.Equal(hs.took(), []string{"turn_on light.living"}) {
		t.Fatalf("asked again after a refusal: %+v", o)
	}
	hs.refuse["light.living"] = false

	// someone turns the living room light on themselves, then it stops answering: the world says so at a settle,
	// the host brings each to the rules with its subject; she tells the one her rules tell
	hs.read("light.living", "on")
	hs.read("light.living", "unavailable")
	deadline := time.Now().Add(5 * time.Second)
	for {
		mu.Lock()
		got := slices.ContainsFunc(said, func(l string) bool { return strings.Contains(l, "does not answer") })
		mu.Unlock()
		if got || time.Now().After(deadline) {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.ContainsFunc(said, func(l string) bool { return strings.Contains(l, "does not answer") }) {
		t.Fatalf("the light lost: the reasoning %q", said)
	}
	if hs.took() != nil {
		t.Fatal("an occurrence ordered something")
	}
}
