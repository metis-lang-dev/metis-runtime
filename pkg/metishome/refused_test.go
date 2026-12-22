package metishome

import (
	"github.com/metis-lang-dev/metis-runtime/pkg/homeworld"

	"path/filepath"
	"testing"

	"github.com/metis-lang-dev/metis-runtime/internal/host"
	semhome "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/home"
)

type refusingDevice struct{}

func (refusingDevice) Do(kind, role, op string, value any) bool { return false }

// A rule's command its provider did not take (Pascal, 2026-12-12: Tuya's cloud refused) leaves the world as before
// it: the prediction is taken back, so the next same command is no "already so". CONTROL: one that is taken stands.
func TestARefusedDeviceCallLeavesTheWorldAsBefore(t *testing.T) {
	m, err := semhome.LoadMap(filepath.Join("testdata", "subject", "world", "home.map.json"))
	if err != nil {
		t.Fatal(err)
	}
	w := semhome.New(m, semhome.DefaultParams)
	out, err := w.Apply(semhome.Event{At: host.Now(), Kind: "discovered", Home: flat()})
	if err != nil {
		t.Fatal(err)
	}
	id := ""
	for _, n := range out.Found.Names {
		if n.UID == "d1" {
			id = n.ID
		}
	}
	(&house{w: w}).read("light.kitchen_ceiling", "on")
	h := host.NewHomeSem(&host.HomeMap{}, homeworld.Of(w), refusingDevice{})
	if h.Do("light", id, "off", nil) {
		t.Fatal("CONTROL: the device took it")
	}
	if p := w.W.Var(id, "power").P("on"); p < 0.9 {
		t.Fatalf("after the refused off the light is on with %.2f", p)
	}
	h.HA = &fakeDevice{}
	if !h.Do("light", id, "off", nil) || w.W.Var(id, "power").P("off") < 0.5 {
		t.Fatal("CONTROL: a command taken is believed")
	}
}
