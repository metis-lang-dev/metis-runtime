package ontolink

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

func airPort(t *testing.T) (rows string, b Bridge, verbs map[string]bool) {
	t.Helper()
	raw, err := os.ReadFile("testdata/port/air.rows")
	if err != nil {
		t.Fatal(err)
	}
	y, err := os.ReadFile("testdata/port/air.bridge.yaml")
	if err != nil {
		t.Fatal(err)
	}
	if err := yaml.Unmarshal(y, &b); err != nil {
		t.Fatal(err)
	}
	verbs = map[string]bool{}
	for v := range b.Offers {
		verbs[v] = true
	}
	for v := range b.Own {
		verbs[v] = true
	}
	return string(raw), b, verbs
}

// The ventilation's port is its bridge: the same verbs, deeds, classes and what tells them apart.
func TestAPortSaysWhatTheBridgeSaid(t *testing.T) {
	rows, b, verbs := airPort(t)
	p, err := ReadPort(rows, verbs)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.Offers, b.Offers) {
		t.Errorf("offers:\n port   %v\n bridge %v", p.Offers, b.Offers)
	}
	if !reflect.DeepEqual(p.Own, b.Own) {
		t.Errorf("own: port %v, bridge %v", p.Own, b.Own)
	}
	if want := map[string]Measure{"out_cold": {"temperature", "outside", "low"}}; !reflect.DeepEqual(p.Measures, want) {
		t.Errorf("measures %v, want %v", p.Measures, want)
	}
}

// What the compiler cannot know is refused here: the card's verbs, and a port of another version.
func TestAPortThatDoesNotFitIsRefused(t *testing.T) {
	rows, _, verbs := airPort(t)
	more := map[string]bool{"TURBO": true}
	less := map[string]bool{}
	for v := range verbs {
		more[v] = true
		if v != "BOOST" {
			less[v] = true
		}
	}
	for name, c := range map[string]struct {
		rows  string
		verbs map[string]bool
		want  string
	}{
		"a verb of the card it does not say": {rows, more, "its verb TURBO is neither offered nor its own"},
		"a verb the card has not":            {rows, less, "not one of the domain's verbs: boost"},
		"another port.llp":                   {strings.Replace(rows, "H measures", "H senses", 1), verbs, "nothing under measures"},
		"no port":                            {"M 1\nN 1 0\n", verbs, "not `W 1`"},
		"two verbs that are one word":        {rows, map[string]bool{"On": true, "ON": true}, "the verbs ON and On are one word"},
	} {
		if _, err := ReadPort(c.rows, c.verbs); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, err, c.want)
		}
	}
}
