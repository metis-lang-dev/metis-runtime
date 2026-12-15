package dagent

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

const staticsSrc = `catalog statics_probe 1.
layers (dyn).
stages (act).
type quality {temperature humidity}.
type level {low fair high}.
type span {ten_minutes two_hours}.
type guard {alerts ideas}.
type thing {}.
type device < thing {lamp}.
type room < thing {kitchen hall}.
namespace world produce (dyn).
bwd again_after(guard, span).
again_after(alerts, ten_minutes).
again_after(ideas, two_hours).
bwd unread(guard).
unread(alerts).
pred alerted(guard) : world.
pred quiet(guard) : world.
pred lit(thing) : world.
stage act {
  %% an alert whose span is ten minutes goes quiet.
  hush [dyn] : alerted(G) * again_after(G, ten_minutes) -o quiet(G).
}
`

// The statics a rules.wire states, read by the runtime from the bytes it loads: the tree and the rows a rule reads.
func TestStaticsAreTheWiresTypesAndRows(t *testing.T) {
	metisc := os.Getenv("METISC")
	if metisc == "" {
		t.Skip("METISC names metis-lang's src/metisc")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "probe.llp")
	if err := os.WriteFile(src, []byte(staticsSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	wire, err := exec.Command(metisc, "--rules", src).Output()
	if err != nil {
		t.Fatalf("metisc --rules: %v", err)
	}
	s, err := ReadStatics(wire)
	if err != nil {
		t.Fatal(err)
	}
	if q, ok := s.Type("quality"); !ok || !slices.Equal(q.Own, []string{"temperature", "humidity"}) || q.Parent != "" {
		t.Errorf("quality: %+v %v", q, ok)
	}
	if r, _ := s.Type("room"); r.Parent != "thing" {
		t.Errorf("room: %+v", r)
	}
	if m := s.Members("thing"); !slices.Equal(m, []string{"lamp", "kitchen", "hall"}) {
		t.Errorf("thing's members: %v", m)
	}
	if s.Members("nothing") != nil {
		t.Errorf("a type not in the tree has members")
	}
	rows := s.Rows("again_after")
	if len(rows) != 2 || !s.Holds(Term{"again_after", []string{"ideas", "two_hours"}}) {
		t.Errorf("again_after: %v", rows)
	}
	// CONTROL: a static pred no rule reads is not on the wire: its rows come from no image (her port states them)
	if s.Rows("unread") != nil || s.Holds(Term{"again_after", []string{"ideas", "ten_minutes"}}) {
		t.Errorf("unread %v; a row that is none held", s.Rows("unread"))
	}
	if err := os.WriteFile(filepath.Join(dir, "rules.wire"), wire, 0o644); err != nil {
		t.Fatal(err)
	}
	if d, err := ReadStaticsDir(dir); err != nil || len(d.Rows("again_after")) != 2 {
		t.Errorf("from its directory: %v", err)
	}
	if _, err := ReadStaticsDir(t.TempDir()); err == nil {
		t.Errorf("a program carried as its events has statics")
	}
	if _, err := ReadStatics([]byte("W 1\nH does\n")); err == nil {
		t.Errorf("a port's rows read as a rule wire")
	}
}
