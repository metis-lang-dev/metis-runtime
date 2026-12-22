package metishome

import (
	"github.com/metis-lang-dev/metis-runtime/pkg/homeworld"

	"context"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/metis-lang-dev/metis-runtime/internal/host"
	semhome "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/home"
)

// A scene's lights without pools (nina-narratives HOME-MODEL.md §10 step 7): "good night, but keep the living room
// bright" is the scenes card's call; the scenes keep the mode, and the world brings the dark mode to the home's
// devices as an occurrence on the home less the living room. The devices' rule turns off what is on there; the
// living room's light, left out, stays on. CONTROL: the morning (HOME) changes no light.
func TestASceneTurnsTheLightsOffThroughTheWorld(t *testing.T) {
	t.Setenv("METIS_HOME_HA", "")
	metisc := os.Getenv("METISC")
	if metisc == "" {
		t.Skip("set METISC to the compiler")
	}
	root := filepath.Join(t.TempDir(), "home")
	if out, err := exec.Command("cp", "-r", "testdata/subject-scenes", root).CombinedOutput(); err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	build := exec.Command(metisc, "build", ".")
	build.Dir = filepath.Join(root, "domains")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("metisc build: %v: %s", err, out)
	}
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
		hs.read(e, "on")
	}
	s, err := Open(Options{Root: root, Packages: []string{"devices", "scenes"}, Records: "off", Composed: true, RouteIntents: true, Sem: homeworld.Of(w), Device: &fakeDevice{}, Carrier: hs})
	if err != nil {
		t.Fatal(err)
	}
	defer beating(s)()
	call := func(args map[string]any) Outcome {
		ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
		defer cancel()
		return s.Call(ctx, "home_scenes", args)
	}
	carried := func(want int) []string {
		var got []string
		for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline) && len(got) < want; time.Sleep(50 * time.Millisecond) {
			got = append(got, hs.took()...)
		}
		time.Sleep(300 * time.Millisecond) // nothing more comes
		got = append(got, hs.took()...)
		slices.Sort(got)
		return got
	}

	if o := call(map[string]any{"intent": "NIGHT", "except": "living room"}); o.Status != "done" {
		t.Fatalf("good night: %+v", o)
	}
	if got := carried(2); !slices.Equal(got, []string{"turn_off light.counter", "turn_off light.kitchen_ceiling"}) {
		t.Fatalf("the night, less the living room: carried %v", got)
	}
	if o := call(map[string]any{"intent": "HOME"}); o.Status != "done" {
		t.Fatalf("good morning: %+v", o)
	}
	if got := carried(0); got != nil {
		t.Fatalf("CONTROL: the morning carried %v", got)
	}
}
