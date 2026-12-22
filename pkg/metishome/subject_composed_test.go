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

// A subject package as a member of a composition (her deployed form: her packages under a director), the person's
// call routed through the director: the host takes it before the member's tick, as it does for a package alone
// (HOME-MODEL.md step 7: her packages onto the subject need nothing more of the runtime). testdata/subject-composed:
// nina-narratives workspaces/named's composition (cfc1703), its member given the subject card and spec.
func TestASubjectMemberOfAComposition(t *testing.T) {
	t.Setenv("METIS_HOME_HA", "")
	metisc := os.Getenv("METISC")
	if metisc == "" {
		t.Skip("set METISC to the compiler")
	}
	root := filepath.Join(t.TempDir(), "home")
	if out, err := exec.Command("cp", "-r", "testdata/subject-composed", root).CombinedOutput(); err != nil {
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
		hs.read(e, "off")
	}
	s, err := Open(Options{Root: root, Packages: []string{"home"}, Records: "off", Composed: true, RouteIntents: true, Sem: homeworld.Of(w), Device: &fakeDevice{}, Carrier: hs})
	if err != nil {
		t.Fatal(err)
	}
	defer beating(s)()
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	o := s.Call(ctx, "home_home", map[string]any{"intent": "ON", "room": "kitchen", "kind": "light"})
	got := hs.took()
	if o.Status != "done" || !slices.Equal(got, []string{"turn_on light.kitchen_ceiling", "turn_on light.counter"}) {
		t.Fatalf("the kitchen's lights on: %+v, carried %v", o, got)
	}
}
