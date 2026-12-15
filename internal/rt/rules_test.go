package rt

import (
	"maps"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"
)

// image builds a package with metisc, carried as its events or as its rules, and gives its one member's directory.
func image(t *testing.T, program, carried string) string {
	t.Helper()
	metisc := os.Getenv("METISC")
	if metisc == "" {
		t.Skip("no METISC")
	}
	dir := filepath.Join(t.TempDir(), "desk")
	out := t.TempDir()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for name, text := range map[string]string{"desk.llp": program,
		"domain.yaml": "# desk\nprogram: desk.llp\ncarried: " + carried + "\nclock: {beats: 1}\n"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if b, err := exec.Command(metisc, "--link", dir, "-o", out).CombinedOutput(); err != nil {
		t.Fatalf("metisc: %v\n%s", err, b)
	}
	m, _ := filepath.Glob(filepath.Join(out, "desk.image.v-*", "members", "desk"))
	if len(m) != 1 {
		t.Fatalf("images: %v", m)
	}
	return m[0]
}

const desk = `% a desk
catalog desk 1.
layers (dyn).
stages (desk ends).
type person {ann ben}.
type act {lamp door trip}.
type risk {light grave}.
bwd risks(act, risk).
risks(lamp, light).
risks(door, grave).
risks(trip, grave).
namespace desk produce (dyn).
pred asked(person, act) : desk.
pred owns(person, act) : desk.
pred waits(person, act) : desk.
pred cleared(act) : desk.
stage desk {
  %% a light act needs no one's word
  clear [dyn] : asked(P, A) * risks(A, light) -o cleared(A).
  %% a grave one waits for its owner
  hold [dyn] : asked(P, A) * $owns(O, A) * risks(A, grave) * P <> O -o waits(O, A).
}
%% the desk is clear
qui to_ends [dyn] : desk -o ends.
#init owns(ann,door) 1
`

func load(t *testing.T, dir string) *Program {
	t.Helper()
	p, err := Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	ports, err := p.Ports("weight")
	if err != nil {
		t.Fatal(err)
	}
	for _, port := range ports {
		if err := p.BindWeight(port, func([]string, Counts) float64 { return 0.5 }); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

// every is what the program can ever do, without the indices.
func every(p *Program) []Def {
	var out []Def
	for d := range p.Every(nil) {
		d.Index, d.Canon = 0, 0
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// alike drives the two programs through one random life: the same atoms put in, the same seed.
func alike(t *testing.T, ground, rules *Program, lives, steps int) {
	t.Helper()
	if ground.Matched() || !rules.Matched() {
		t.Fatal("which is which?")
	}
	a, b := every(ground), every(rules)
	if len(a) != len(b) {
		t.Fatalf("%d events, and the rules can do %d", len(a), len(b))
	}
	atoms := map[string]bool{}
	for i := range a {
		if !reflect.DeepEqual(a[i], b[i]) && !(sameCounts(a[i].Consume, b[i].Consume) &&
			sameCounts(a[i].Produce, b[i].Produce) && sameCounts(a[i].Persist, b[i].Persist) && a[i].Name == b[i].Name) {
			t.Fatalf("events\n%v\nrules\n%v", a[i], b[i])
		}
		for _, c := range append(slices.Clone(a[i].Consume), a[i].Persist...) {
			atoms[c.Atom] = true
		}
	}
	docs := func(p *Program) map[string]EventDoc {
		m := map[string]EventDoc{}
		for _, d := range p.Docs() {
			m[d.Rule] = d
		}
		return m
	}
	for rule, d := range docs(ground) { // a rule with no event at all is in the rules' docs only
		if docs(rules)[rule] != d {
			t.Fatalf("%s: %v / %v", rule, d, docs(rules)[rule])
		}
	}
	pool := slices.Sorted(maps.Keys(atoms))
	rng := rand.New(rand.NewSource(7))
	fresh := []string{}
	for _, p := range []*Program{ground, rules} {
		s, err := p.Snapshot()
		if err != nil {
			t.Fatal(err)
		}
		fresh = append(fresh, s)
	}
	fired := 0
	for life := range lives {
		for i, p := range []*Program{ground, rules} {
			if err := p.Restore(fresh[i]); err != nil {
				t.Fatal(err)
			}
			if err := p.Seed(uint64(life)); err != nil {
				t.Fatal(err)
			}
		}
		for range steps {
			var in []string
			for range rng.Intn(4) {
				in = append(in, "+"+pool[rng.Intn(len(pool))])
			}
			for _, p := range []*Program{ground, rules} {
				if _, err := p.Do(in...); err != nil {
					t.Fatal(err)
				}
			}
			ra, ea, erra := ground.Step()
			rb, eb, errb := rules.Step()
			if erra != nil || errb != nil || ra != rb || ea.Name != eb.Name || ea.P != eb.P {
				t.Fatalf("a step: %v %s %v %v / %v %s %v %v", ra, ea.Name, ea.P, erra, rb, eb.Name, eb.P, errb)
			}
			if ra == Fired {
				fired++
				if ground.Doc(ea.Index) != rules.Doc(eb.Index) {
					t.Fatalf("%s: its doc %v / %v", ea.Name, ground.Doc(ea.Index), rules.Doc(eb.Index))
				}
			}
			ca, _ := ground.Counts()
			cb, _ := rules.Counts()
			if !reflect.DeepEqual(ca, cb) {
				t.Fatalf("after %s: %v / %v", ea.Name, ca, cb)
			}
		}
	}
	t.Logf("%d events alike; %d lives, %d fired alike", len(a), lives, fired)
}

func sameCounts(a, b []Count) bool {
	return len(a) == len(b) && (len(a) == 0 || reflect.DeepEqual(a, b))
}

func TestRulesAsEvents(t *testing.T) {
	events, rules := image(t, desk, "events"), image(t, desk, "rules")
	ground, matched := load(t, events), load(t, rules)
	alike(t, ground, matched, 50, 20)

	if err := matched.MaskRules([]string{"nobody"}); err == nil {
		t.Fatal("a mask of no rule was taken")
	}
	for _, p := range []*Program{ground, matched} {
		if err := p.MaskRules([]string{"clear"}); err != nil {
			t.Fatal(err)
		}
		if _, err := p.Do("+asked(ann,lamp)"); err != nil {
			t.Fatal(err)
		}
		cs, err := p.Enabled()
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cs {
			if strings.HasPrefix(p.Name(c.Index), "clear") {
				t.Fatal("a masked rule is enabled")
			}
		}
	}
	key, err := matched.ProgramKey("desk", matched.Init)
	if err != nil || key != matched.Key {
		t.Fatalf("its key %s, the build's %s (%v)", key, matched.Key, err)
	}
	if err := matched.Reload(events); err != nil || matched.Matched() || matched.Doc(0).Rule == "" {
		t.Fatalf("from rules to events: %v", err)
	}
	if err := matched.Reload(rules); err != nil || !matched.Matched() {
		t.Fatalf("and back: %v", err)
	}
}

func TestMembersArrive(t *testing.T) {
	rules := image(t, strings.Replace(strings.Replace(desk, "type act {lamp door trip}.",
		"type act {lamp door trip} open.\ntype errand < act open.", 1),
		"risks(lamp, light).", "risks(lamp, light).\nrisks(X, grave) :- X : errand.", 1), "rules")
	p := load(t, rules)
	if _, err := p.Do("+asked(ben,parcel)"); err == nil {
		t.Fatal("an act nobody declared was held")
	}
	if err := p.Member("errand", "parcel"); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Do("+asked(ben,parcel)", "+owns(ann,parcel)"); err != nil {
		t.Fatal(err)
	}
	if _, ev, err := p.Step(); err != nil || ev.Name != "hold[P=ben,A=parcel,O=ann]" {
		t.Fatalf("%s %v", ev.Name, err)
	}
	if err := p.MemberLeave("parcel"); err == nil {
		t.Fatal("it left while the state holds it")
	}
}

// TestDirectorPair compares a real member built both ways: METIS_PAIR=EVENTS_DIR:RULES_DIR (an image's members/<name>).
func TestDirectorPair(t *testing.T) {
	a, b, ok := strings.Cut(os.Getenv("METIS_PAIR"), ":")
	if !ok {
		t.Skip("no METIS_PAIR")
	}
	alike(t, load(t, a), load(t, b), 300, 25)
}
