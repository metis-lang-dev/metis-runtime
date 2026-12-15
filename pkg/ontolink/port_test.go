package ontolink

import (
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func portOf(t *testing.T, dir string) (rows string, b *Bridge, verbs map[string]bool) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, "port.rows"))
	if err != nil {
		t.Fatal(err)
	}
	y, err := os.ReadFile(filepath.Join(dir, "bridge.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	b = &Bridge{}
	if err := yaml.Unmarshal(y, b); err != nil {
		t.Fatal(err)
	}
	if verbs, _, err = intentOf(dir); err != nil {
		t.Fatal(err)
	}
	return string(raw), b, verbs
}

// Each domain's port says what its bridge said. PORTS names a folder of them all; here four that use every kind of row.
func TestAPortSaysWhatTheBridgeSaid(t *testing.T) {
	root := "testdata/port"
	if x := os.Getenv("PORTS"); x != "" {
		root = x
	}
	dirs, _ := filepath.Glob(filepath.Join(root, "*", "port.rows"))
	if len(dirs) < 4 {
		t.Fatalf("%d ports under %s", len(dirs), root)
	}
	for _, f := range dirs {
		dir := filepath.Dir(f)
		t.Run(filepath.Base(dir), func(t *testing.T) {
			rows, b, verbs := portOf(t, dir)
			p, err := ReadPort(b.Domain, rows, verbs)
			if err != nil {
				t.Fatal(err)
			}
			same := func(what string, port, bridge any) {
				t.Helper()
				if reflect.ValueOf(port).Len() == 0 && reflect.ValueOf(bridge).Len() == 0 {
					return
				}
				if !reflect.DeepEqual(port, bridge) {
					t.Errorf("%s:\n port   %+v\n bridge %+v", what, port, bridge)
				}
			}
			for n, r := range b.Reports { // a report that means nothing to her need not be named; its values have no order
				if slices.Sort(r.Frame); reflect.ValueOf(r).IsZero() {
					delete(b.Reports, n)
				}
			}
			same("offers", p.Offers, b.Offers)
			same("own", p.Own, b.Own)
			same("concepts", p.Concepts, b.Concepts)
			same("reports", p.Reports, b.Reports)
			same("noted", p.Noted, b.Noted)
			if p.Kind != b.Kind || p.Domain != b.Domain {
				t.Errorf("kind %q of %q, want %q of %q", p.Kind, p.Domain, b.Kind, b.Domain)
			}
			for v := range verbs {
				_, offered := p.Offers[v]
				if _, own := p.Own[v]; !offered && !own && p.Kind == "" {
					t.Errorf("%s is lost", v)
				}
			}
		})
	}
}

// What the compiler cannot know is refused here: the card's verbs, and a port of another version.
func TestAPortThatDoesNotFitIsRefused(t *testing.T) {
	rows, _, verbs := portOf(t, "testdata/port/air")
	less := map[string]bool{}
	for v := range verbs {
		if v != "BOOST" {
			less[v] = true
		}
	}
	for name, c := range map[string]struct {
		rows  string
		verbs map[string]bool
		want  string
	}{
		"a verb the card has not":     {rows, less, "not one of the domain's verbs: boost"},
		"another port.llp":            {strings.Replace(rows, "H measures", "H senses", 1), verbs, "nothing under measures"},
		"a row of another width":      {strings.Replace(rows, "h on begin airing", "h on begin", 1), verbs, "2 values, not 3"},
		"no port":                     {"M 1\nN 1 0\n", verbs, "not `W 1`"},
		"two verbs that are one word": {rows, map[string]bool{"On": true, "ON": true}, "the verbs ON and On are one word"},
	} {
		if _, err := ReadPort("air", c.rows, c.verbs); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}
