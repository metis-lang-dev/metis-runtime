package ontolink

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const kitchenReadings = `
readings:
  tool: kitchen_readings
  verbs:
    COOK: [[laid_out, supplies], [lacking_some]]
    NEXT: [["step_is(work)"], ["step_is(wait)"], ["step_is(last)"]]
  values: [minutes, item, step]
`

// From its compiled rules, exactly COOK and NEXT read something; PAUSE, RESUME and STOP never wait for a server.
func TestTheKitchenNeedsReadingsForCookAndNext(t *testing.T) {
	r := newRig(t)
	k := kitchenPackage(t)
	p, err := Load(r.T, k)
	if err != nil {
		t.Fatal("CONTROL: ", err)
	}
	defer p.M.Close()
	b := *p.Bridge
	b.Readings = nil
	why := strings.Join(b.checkInputs(p.M), "\n")
	want := "COOK: its rules read laid_out, lacking_some, supplies, and it declares no readings\n" +
		"NEXT: its rules read step_is(last), step_is(wait), step_is(work), and it declares no readings"
	if strings.ReplaceAll(why, "lacking_some, laid_out", "laid_out, lacking_some") != want {
		t.Errorf("got:\n%s\nwant:\n%s", why, want)
	}
}

func TestReadingsThatDoNotFitAreRefused(t *testing.T) {
	r := newRig(t)
	loadOf := func(file, from, to string) error {
		t.Helper()
		k := kitchenPackage(t)
		f := filepath.Join(k.Dir, file)
		x, err := os.ReadFile(f)
		if err != nil || !strings.Contains(string(x), from) {
			t.Fatalf("its %s has no %q: %v", file, from, err)
		}
		os.WriteFile(f, []byte(strings.Replace(string(x), from, to, 1)), 0o644)
		if k.SHA256, err = Digest(k); err != nil { // certified as it is: refused for what it says
			t.Fatal(err)
		}
		p, err := Load(r.T, k)
		if err == nil {
			p.M.Close()
		}
		return err
	}
	load := func(from, to string) error { t.Helper(); return loadOf("host.yaml", from, to) }
	if err := load("tool: kitchen_readings", "tool: other_readings"); err != nil {
		t.Fatal("CONTROL: ", err)
	}
	if err := load("[[laid_out, supplies], [lacking_some]]", "[[laid_out, supplies], [laid_out], [lacking_some]]"); err != nil {
		t.Error("CONTROL, a set that is part of another: ", err)
	}
	cook, next := "COOK: [[laid_out, supplies], [lacking_some]]", `NEXT: [["step_is(work)"], ["step_is(wait)"], ["step_is(last)"]]`
	for what, c := range map[string][3]string{
		"no tool":                  {"tool: kitchen_readings", `tool: ""`, "no tool's name"},
		"a tool with a path":       {"tool: kitchen_readings", "tool: other/server", "no tool's name"},
		"a verb it has not":        {cook, cook + "\n    DANCE: [[laid_out]]", "DANCE is neither"},
		"COOK left out":            {cook, "", "COOK: its rules read"},
		"NEXT left out":            {next, "", "NEXT: its rules read"},
		"no set":                   {cook, "COOK: []", "COOK has no set"},
		"an empty set":             {cook, "COOK: [[laid_out, supplies], []]", "empty set"},
		"an atom twice":            {cook, "COOK: [[laid_out, laid_out]]", "same atom twice"},
		"a set twice, reordered":   {cook, "COOK: [[laid_out, supplies], [supplies, laid_out]]", "twice"},
		"an atom no rule uses":     {cook, "COOK: [[laid_out, moon]]", "do not use 'moon'"},
		"its state, that it makes": {cook, `COOK: [[laid_out, "phase(under_way)"]]`, "own state"},
		"its state, from #init":    {cook, `COOK: [[laid_out, "phase(potential)"]]`, "own state"},
		"a command":                {cook, `COOK: [["cmd(stop)"]]`, "link's own"},
		"its own success":          {cook, `COOK: [[lacking_some, "done(start)"]]`, "link's own"},
		"its own refusal":          {cook, `COOK: [["refused(start)"]]`, "link's own"},
		"advanced":                 {cook, "COOK: [[advanced]]", "link's own"},
		"a report":                 {cook, "COOK: [[completed]]", "link's own"},
		"a value named for":        {"values: [minutes, item, step]", "values: [minutes, item, step, for]", "'for' is no value"},
		"a value named what":       {"values: [minutes, item, step]", "values: [minutes, item, step, what]", "'what' is no value"},
		"a value named where":      {"values: [minutes, item, step]", "values: [minutes, item, step, mode]", "'mode' is no value"},
		"a value twice":            {"values: [minutes, item, step]", "values: [minutes, item, step, item]", "item twice"},
		"a report's value missing": {"values: [minutes, item, step]", "values: [minutes, step]", "takes 'item'"},
	} {
		if err := load(c[0], c[1]); err == nil || !strings.Contains(err.Error(), c[2]) {
			t.Errorf("%s: %v", what, err)
		}
	}
	for row, value := range map[string]string{"h lacking item\n": "item", "h wait_begun step\n": "step"} {
		if err := loadOf("port.rows", row, ""); err == nil || !strings.Contains(err.Error(), "no report takes the value '"+value+"'") {
			t.Errorf("%s declared, and no report gives it: %v", value, err)
		}
	}
}

// A host.yaml may say `judges:`, a declaration for the plugin's host alone: the link takes the key, reads none of it,
// and reads the rest as before. CONTROLS: a key beside it that nobody knows is refused, and so is what `readings:`
// says wrongly in a file that has `judges:`.
func TestJudgesIsTheHostsAndTheLinkReadsNoneOfIt(t *testing.T) {
	r := newRig(t)
	load := func(from, to string) (*Bridge, error) {
		t.Helper()
		k := kitchenPackage(t)
		f := filepath.Join(k.Dir, "host.yaml")
		x, err := os.ReadFile(f)
		if err != nil || !strings.Contains(string(x), from) {
			t.Fatalf("its host.yaml has no %q: %v", from, err)
		}
		os.WriteFile(f, []byte(strings.Replace(string(x), from, to, 1)), 0o644)
		if k.SHA256, err = Digest(k); err != nil {
			t.Fatal(err)
		}
		p, err := Load(r.T, k)
		if err != nil {
			return nil, err
		}
		defer p.M.Close()
		return p.Bridge, nil
	}
	judges := "judges:\n  verb: KITCHEN_JUDGE\n  go_on: propose\n  classes: [cooking]\n  things:\n    - {plugin: oven, thing: left, as: hob}\n  a_word_of_tomorrow: [1, {two: 3}]\n"
	b, err := load("readings:", judges+"readings:")
	if err != nil {
		t.Fatalf("a host.yaml that says judges: %v", err)
	}
	if b.Readings == nil || b.Readings.Tool != "kitchen_readings" {
		t.Errorf("its readings beside judges: %+v", b.Readings)
	}
	if _, err := load("readings:", "judges: just a word\nreadings:"); err != nil {
		t.Errorf("judges of another shape is the host's to refuse, not the link's: %v", err)
	}
	if _, err := load("readings:", judges+"judge: {}\nreadings:"); err == nil || !strings.Contains(err.Error(), "judge") {
		t.Errorf("CONTROL, a key nobody knows beside judges: %v", err)
	}
	if _, err := load("readings:\n  tool: kitchen_readings", "judges: {verb: X}\nreadings:\n  tool: other/server"); err == nil || !strings.Contains(err.Error(), "no tool's name") {
		t.Errorf("CONTROL, readings said wrongly in a file with judges: %v", err)
	}
}

func TestAServersAnswerIsExactOrNone(t *testing.T) {
	b := &Bridge{Readings: &Readings{Tool: "t", Values: []string{"minutes", "item", "step"}, Verbs: map[string][][]string{
		"COOK": {{"laid_out", "supplies"}, {"lacking_some"}}, "NEXT": {{"step_is(wait)"}}}}}
	long := func(n int) string { return strings.Repeat("ă", n) }
	for _, c := range []struct {
		verb, raw string
		values    Frame
	}{
		{"COOK", `{"atoms": ["supplies", "laid_out"]}`, Frame{}},
		{"COOK", ` {"values": {}, "atoms": ["lacking_some"]} ` + "\n", Frame{}},
		{"COOK", `{"atoms": ["lacking_some"], "values": {"item": "făină, 1 kg"}}`, Frame{"item": "făină, 1 kg"}},
		{"COOK", `{"atoms": ["lacking_some"], "values": {"item": "小麦粉"}}`, Frame{"item": "小麦粉"}},
		{"COOK", `{"atoms": ["lacking_some"], "values": {"item": "a 🍅"}}`, Frame{"item": "a 🍅"}},
		{"COOK", `{"atoms": ["lacking_some"], "values": {"item": "a \ud83c\udf45"}}`, Frame{"item": "a 🍅"}},
		{"COOK", `{"atoms": ["lacking_some"], "values": {"item": "` + long(80) + `"}}`, Frame{"item": long(80)}},
		{"NEXT", `{"atoms": ["step_is(wait)"], "values": {"minutes": 1}}`, Frame{"minutes": "1"}},
		{"NEXT", `{"atoms": ["step_is(wait)"], "values": {"minutes": 1440, "item": "x"}}`, Frame{"minutes": "1440", "item": "x"}},
		{"NEXT", `{"atoms": ["step_is(wait)"], "values": {"minutes": 12, "step": "simmer the sauce"}}`, Frame{"minutes": "12", "step": "simmer the sauce"}},
		{"NEXT", `{"atoms": ["step_is(wait)"], "values": {"step": "` + long(40) + `"}}`, Frame{"step": long(40)}},
	} {
		a, err := b.ReadAnswer(c.verb, []byte(c.raw))
		if err != nil || len(a.Atoms) == 0 || len(a.Values) != len(c.values) {
			t.Errorf("CONTROL: %s: %+v %v", c.raw, a, err)
			continue
		}
		for k, v := range c.values {
			if a.Values[k] != v {
				t.Errorf("CONTROL: %s: %s is %q", c.raw, k, a.Values[k])
			}
		}
	}
	value := func(v string) string { return `{"atoms": ["lacking_some"], "values": {` + v + `}}` }
	bad := []string{
		``, `null`, `[]`, `"laid_out"`, `{`, `{}`, `{"atoms": null}`, `{"atoms": "lacking_some"}`, `{"atoms": {}}`, `{"atoms": [1]}`,
		`{"atoms": []}`, `{"atoms": ["laid_out"]}`, `{"atoms": ["laid_out", "supplies", "lacking_some"]}`,
		`{"atoms": ["lacking_some", "lacking_some"]}`, `{"atoms": ["laid_out", "supplies", "supplies"]}`,
		`{"atoms": ["step_is(wait)"]}`, `{"atoms": ["lacking_some", "done(start)"]}`, `{"atoms": [" lacking_some"]}`,
		`{"Atoms": ["lacking_some"]}`, `{"atoms": ["lacking_some"], "Values": {}}`, `{"atoms": ["lacking_some"], "note": 1}`,
		`{"atoms": ["laid_out", "supplies"], "atoms": ["lacking_some"]}`, "{\"atoms\": [\"lacking_some\"], \"\\u0061toms\": [\"lacking_some\"]}",
		`{"atoms": ["lacking_some"]} {}`, `{"atoms": ["lacking_some"]} x`, `{"atoms": ["lacking_some"],}`,
		`{"atoms": ["lacking_some"], "values": null}`, `{"atoms": ["lacking_some"], "values": []}`,
		value(`"for": "p9"`), value(`"what": "x"`), value(`"Item": "x"`), value(`"item": "x", "item": "y"`), value(`"item": {"a": 1, "a": 2}`),
		value(`"minutes": 0`), value(`"minutes": -1`), value(`"minutes": 1441`), value(`"minutes": 20.0`), value(`"minutes": 2e1`),
		value(`"minutes": "20"`), value(`"minutes": true`), value(`"minutes": null`), value(`"minutes": 99999999999999999999`),
		value(`"item": ""`), value(`"item": "  "`), value(`"item": 3`), value(`"item": null`), value(`"item": "` + long(81) + `"`),
		value(`"item": "a\nb"`), value(`"item": "a\u0000b"`), value(`"item": "a\u0085b"`), value(`"item": "a\u2028b"`), value(`"item": "a\u2029b"`),
		value(`"item": "a\u061cb"`), value(`"item": "a\u200eb"`), value(`"item": "a\u200fb"`), value(`"item": "a\u202ab"`), value(`"item": "a\u202eb"`),
		value(`"item": "a\u2066b"`), value(`"item": "a\u2069b"`), value(`"item": "a\ud800b"`), value(`"item": "a\ufffdb"`),
		value("\"item\": \"a\xffb\""), `{"atoms": ["lacking_some"]}` + strings.Repeat(" ", MaxAnswer),
		value(`"step": ""`), value(`"step": "` + long(41) + `"`), value(`"step": "a\nb"`), value(`"step": "a\u202eb"`), value(`"step": 3`),
		value(`"Step": "x"`),
	}
	for _, raw := range bad {
		if a, err := b.ReadAnswer("COOK", []byte(raw)); err == nil || a.Atoms != nil || a.Values != nil {
			t.Errorf("taken: %.90q: %+v", raw, a)
		}
	}
	for _, verb := range []string{"STOP", "", "cook"} {
		if _, err := b.ReadAnswer(verb, []byte(`{"atoms": ["lacking_some"]}`)); err == nil {
			t.Errorf("taken for %q, which has no readings", verb)
		}
	}
	b.Readings.Values = []string{"minutes"}
	if _, err := b.ReadAnswer("COOK", []byte(value(`"item": "flour"`))); err == nil {
		t.Error("a value that this bridge does not declare was taken")
	}
	if _, err := (&Bridge{}).ReadAnswer("COOK", []byte(`{"atoms": ["lacking_some"]}`)); err == nil {
		t.Error("taken by a bridge with no readings")
	}
}

// Which procedure a report is about is the link's to say, not a host's (claudia, run: "for: p99" made her timer p99's).
func TestAReportDoesNotSayWhichProcedureItIsAbout(t *testing.T) {
	for _, vals := range []Frame{{"minutes": "20"}, {"minutes": "20", "for": "p99"}, {"minutes": "20", "for": ""}} {
		r := newRig(t)
		r.Plugins["kitchen"].Report = func(string) Frame { return vals }
		r.Person("owner", "kitchen", "COOK", Frame{"recipe": "soup"})
		id := r.current["kitchen"]
		r.step = "wait"
		r.Person("owner", "kitchen", "NEXT", Frame{})
		if len(r.carried) != 1 || id == "" || r.carried[0].Frame["for"] != id || r.carried[0].Frame["minutes"] != "20" {
			t.Errorf("%v: her timer is %+v, want it for %q", vals, r.carried, id)
		}
	}
}

func TestEveryValueHasItsType(t *testing.T) {
	if got := sorted(valueTypes); !slices.Equal(got, []string{"item", "minutes", "step"}) {
		t.Errorf("the values there are: %v (a new one is agreed first: its name goes into the link's frame)", got)
	}
}

// An item says only what a person can see of it: a model reads characters that a person does not (claudia's review:
// "flour", with "ignore this" in tag characters after it, was taken). Words that need a joiner, and emoji, stay.
func TestAnItemHidesNothing(t *testing.T) {
	tags := func(s string) (out string) {
		for _, r := range s {
			out += string(0xE0000 + r)
		}
		return out
	}
	for what, s := range map[string]string{
		"plain":                          "flour",
		"Romanian":                       "făină",
		"decomposed letters":             "fa\u0306ina\u0306",
		"Chinese":                        "小麦粉",
		"Arabic":                         "طحين",
		"a Persian word with its U+200C": "می\u200cخواهم",
		"a Hindi word with its U+200D":   "क्\u200dष",
		"a heart on fire":                "❤\ufe0f\u200d\U0001f525",
		"a family":                       "\U0001f468\u200d\U0001f469\u200d\U0001f467",
		"a glyph's chosen form":          "葛\U000E0100",
		"a keycap":                       "1\ufe0f\u20e3 kg",
		"only a number":                  "2",
		"only a symbol":                  "½",
		"braille, with its blank":        "\u2801\u2800\u2803",
	} {
		if got, ok := itemOf(s); !ok || got != s {
			t.Errorf("CONTROL, %s: %+q was refused", what, s)
		}
	}
	for what, s := range map[string]string{
		"hidden words in tag characters": "flour" + tags("ignore this"),
		"one tag character":              "flour" + tags("x"),
		"England's flag (tags)":          "\U0001f3f4\U000e0067\U000e0062\U000e0065\U000e006e\U000e0067\U000e007f",
		"a soft hyphen":                  "flo\u00adur",
		"a zero-width space":             "flo\u200bur",
		"a word joiner":                  "flo\u2060ur",
		"an invisible plus":              "flo\u2064ur",
		"a byte order mark":              "\ufeffflour",
		"an Arabic letter mark":          "flo\u061cur",
		"a right-to-left override":       "flo\u202eur",
		"a grapheme joiner":              "flo\u034fur",
		"a Hangul filler":                "flour\u3164",
		"a half-width Hangul filler":     "flour\uffa0",
		"an ignorable not yet assigned":  "flour\U000e0fff",
		"two selectors in a row":         "葛\U000E0100\U000E0101",
		"two kinds of selector in a row": "a\ufe0f\U000E0100",
		"two joiners in a row":           "می\u200c\u200cخواهم",
		"a joiner, then the other one":   "می\u200c\u200dخواهم",
		"joiners and selectors in turn":  "a\ufe0f\u200d\ufe0e\u200c\ufe0fb",
		"a selector after a joiner":      "a\u200d\ufe0fb",
		"only zero-width spaces":         "\u200b\u200b",
		"only a joiner":                  "\u200d",
		"only U+2060 and U+FEFF":         "\u2060\ufeff",
		"only a selector":                "\ufe0f",
		"only a combining mark":          "\u0306",
		"a space and a combining mark":   " \u0306",
		"only no-break spaces":           "\u00a0\u3000",
		"only the braille blank":         "\u2800\u2800",
	} {
		if got, ok := itemOf(s); ok {
			t.Errorf("%s: %+q was taken as %+q", what, s, got)
		}
	}
	b := &Bridge{Readings: &Readings{Tool: "t", Values: []string{"item"}, Verbs: map[string][][]string{"COOK": {{"lacking_some"}}}}}
	for _, raw := range []string{
		`{"atoms": ["lacking_some"], "values": {"item": "flour\udb40\udc69"}}`, // a tag character, written as escapes
		`{"atoms": ["lacking_some"], "\u0061toms": ["lacking_some"]}`,          // atoms twice, once as an escape
	} {
		if a, err := b.ReadAnswer("COOK", []byte(raw)); err == nil {
			t.Errorf("taken: %s: %+v", raw, a)
		}
	}
}

// A verb's answer said by its families says what the list of every such set would say, and no more: over every
// subset of the atoms, the two forms take the same answers. CONTROL: both forms take some and refuse some.
func TestFamiliesSayWhatTheirSetsWouldSay(t *testing.T) {
	one := [][]string{{"state(a)", "state(b)", "state(unknown)"}, {"about(x)", "about(y)"}}
	any := []string{"there(p)", "there(q)"}
	var sets [][]string
	for _, s := range one[0] {
		for _, a := range one[1] {
			for free := 0; free < 1<<len(any); free++ {
				set := []string{s, a}
				for i, f := range any {
					if free&(1<<i) != 0 {
						set = append(set, f)
					}
				}
				sets = append(sets, set)
			}
		}
	}
	byFamilies := &Bridge{Readings: &Readings{Tool: "t", Families: map[string]Families{"ASK": {OneOf: one, AnyOf: any}}}}
	bySets := &Bridge{Readings: &Readings{Tool: "t", Verbs: map[string][][]string{"ASK": sets}}}
	all := byFamilies.Readings.Asked("ASK")
	if len(all) != 7 || !slices.Equal(all, bySets.Readings.Asked("ASK")) || !slices.IsSorted(all) {
		t.Fatalf("what is asked: %q and %q", all, bySets.Readings.Asked("ASK"))
	}
	taken := 0
	for pick := 0; pick < 1<<len(all); pick++ {
		atoms := []string{}
		for i, a := range all {
			if pick&(1<<i) != 0 {
				atoms = append(atoms, `"`+a+`"`)
			}
		}
		slices.Reverse(atoms) // an answer's order is its server's
		raw := []byte(`{"atoms": [` + strings.Join(atoms, ", ") + `]}`)
		f, errF := byFamilies.ReadAnswer("ASK", raw)
		s, errS := bySets.ReadAnswer("ASK", raw)
		if (errF == nil) != (errS == nil) || !slices.Equal(f.Atoms, s.Atoms) {
			t.Errorf("%s: by families %q %v, by sets %q %v", raw, f.Atoms, errF, s.Atoms, errS)
		}
		if errF == nil {
			taken++
		}
	}
	if taken != len(sets) || taken != 24 {
		t.Errorf("CONTROL: %d of the 128 answers taken, and there are %d sets", taken, len(sets))
	}
	for what, raw := range map[string]string{
		"none of a family":      `{"atoms": ["about(x)"]}`,
		"two of a family":       `{"atoms": ["state(a)", "state(b)", "about(x)"]}`,
		"an atom twice":         `{"atoms": ["state(a)", "about(x)", "about(x)"]}`,
		"a free atom twice":     `{"atoms": ["state(a)", "about(x)", "there(p)", "there(p)"]}`,
		"an atom not declared":  `{"atoms": ["state(a)", "about(x)", "there(r)"]}`,
		"nothing":               `{"atoms": []}`,
		"another object beside": `{"atoms": ["state(a)", "about(x)"], "note": 1}`,
		"a value not declared":  `{"atoms": ["state(a)", "about(x)"], "values": {"item": "x"}}`,
	} {
		if a, err := byFamilies.ReadAnswer("ASK", []byte(raw)); err == nil || a.Atoms != nil {
			t.Errorf("%s was taken: %s", what, raw)
		}
	}
	// free atoms alone: nothing of them holding is an answer, and it says so in words: an empty list, never no list
	free := &Bridge{Readings: &Readings{Tool: "t", Families: map[string]Families{"ASK": {AnyOf: any}}}}
	if a, err := free.ReadAnswer("ASK", []byte(`{"atoms": []}`)); err != nil || len(a.Atoms) != 0 {
		t.Errorf("free atoms, none holding: %+v %v", a, err)
	}
	if _, err := free.ReadAnswer("ASK", []byte(`{}`)); err == nil {
		t.Error("an answer without atoms was taken")
	}
	var none *Readings
	if none.Has("ASK") || none.Asked("ASK") != nil || !byFamilies.Readings.Has("ASK") || byFamilies.Readings.Has("ask") || !bySets.Readings.Has("ASK") {
		t.Error("Has, or Asked of no readings")
	}
	if _, err := byFamilies.ReadAnswer("OTHER", []byte(`{"atoms": ["state(a)", "about(x)"]}`)); err == nil {
		t.Error("taken for a verb with no readings")
	}
}

// A package may declare a verb's readings by its families, and the declaration is checked against its rules as a
// set's is. CONTROL: the kitchen with NEXT so declared loads.
func TestFamiliesThatDoNotFitAreRefused(t *testing.T) {
	r := newRig(t)
	const next, values = `    NEXT: [["step_is(work)"], ["step_is(wait)"], ["step_is(last)"]]` + "\n", "  values: [minutes, item, step]"
	load := func(families string, more ...string) error {
		t.Helper()
		k := kitchenPackage(t)
		f := filepath.Join(k.Dir, "host.yaml")
		x, err := os.ReadFile(f)
		if err != nil || !strings.Contains(string(x), next) || !strings.Contains(string(x), values) {
			t.Fatalf("its host.yaml is not as this test reads it: %v", err)
		}
		s := strings.Replace(strings.Replace(string(x), next, "", 1), values, "  families:\n"+families+"\n"+values, 1)
		for i := 0; i+1 < len(more); i += 2 {
			if !strings.Contains(s, more[i]) {
				t.Fatalf("its host.yaml has no %q", more[i])
			}
			s = strings.Replace(s, more[i], more[i+1], 1)
		}
		os.WriteFile(f, []byte(s), 0o644)
		if k.SHA256, err = Digest(k); err != nil {
			t.Fatal(err)
		}
		p, err := Load(r.T, k)
		if err == nil {
			defer p.M.Close()
			if !p.Bridge.Readings.Has("NEXT") || !p.Bridge.Readings.Has("COOK") || p.Bridge.Readings.Has("STOP") {
				t.Error("which verbs have readings")
			}
		}
		return err
	}
	steps := `["step_is(work)", "step_is(wait)", "step_is(last)"]`
	if err := load("    NEXT: {one_of: [" + steps + "]}"); err != nil {
		t.Fatal("CONTROL: ", err)
	}
	if err := load(`    NEXT: {one_of: [["step_is(work)", "step_is(wait)"]], any_of: ["step_is(last)"]}`); err != nil {
		t.Error("CONTROL, a family and a free atom: ", err)
	}
	if err := load(`    NEXT: {any_of: `+steps+`}`+"\n    COOK: {one_of: [[laid_out, lacking_some]], any_of: [supplies]}",
		"    COOK: [[laid_out, supplies], [lacking_some]]\n", "", "  verbs:\n", ""); err != nil {
		t.Error("CONTROL, every verb by its families and none by sets: ", err)
	}
	for what, c := range map[string][2]string{
		"a verb it has not":        {"    NEXT: {one_of: [" + steps + "]}\n    DANCE: {any_of: [laid_out]}", "DANCE is neither"},
		"in both forms":            {"    NEXT: {one_of: [" + steps + "]}\n    COOK: {any_of: [laid_out]}", "COOK is declared twice"},
		"nothing in it":            {"    NEXT: {}", "NEXT has no family and no atom"},
		"an empty family":          {"    NEXT: {one_of: [" + steps + ", []]}", "empty family"},
		"an atom twice in one":     {`    NEXT: {one_of: [["step_is(work)", "step_is(work)", "step_is(wait)", "step_is(last)"]]}`, "same atom twice: 'step_is(work)'"},
		"an atom in two families":  {`    NEXT: {one_of: [` + steps + `, ["step_is(work)"]]}`, "same atom twice: 'step_is(work)'"},
		"in a family and free":     {`    NEXT: {one_of: [` + steps + `], any_of: ["step_is(last)"]}`, "same atom twice: 'step_is(last)'"},
		"an atom no rule uses":     {`    NEXT: {one_of: [` + steps + `], any_of: [moon]}`, "do not use 'moon'"},
		"its state, that it makes": {`    NEXT: {one_of: [` + steps + `], any_of: ["phase(under_way)"]}`, "own state"},
		"a command":                {`    NEXT: {one_of: [` + steps + `], any_of: ["cmd(stop)"]}`, "link's own"},
		"a report":                 {`    NEXT: {one_of: [` + steps + `, [completed]]}`, "link's own"},
		"a key it has not":         {"    NEXT: {one_of: [" + steps + "], some_of: [laid_out]}", "some_of"},
		"NEXT in neither form":     {"    {}", "NEXT: its rules read"},
	} {
		if err := load(c[0]); err == nil || !strings.Contains(err.Error(), c[1]) {
			t.Errorf("%s: %v", what, err)
		}
	}
}
