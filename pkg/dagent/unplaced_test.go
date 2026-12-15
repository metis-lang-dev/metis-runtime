package dagent

import "testing"

// The mapper's three reasons about an argument, read back as the data they were written from: the words are the
// ones py writes (the twins' goldens do not move), and what a host reads of them is what the mapper meant.
// CONTROL: a reason that is not about an argument (no row for the verb) is no Unplaced.
func TestWhatTheMapperCouldNotPlaceIsReadBack(t *testing.T) {
	card := Card{
		Rows: []Row{
			{Verb: "ON", Atom: "on({room:room})"},
			{Verb: "SET", Atom: "set({mode:mode})"},
		},
		Values:  map[string]map[string]any{"mode": {"AUTO": "auto"}},
		Handles: map[string][]Handle{"room": {{Name: "r1", Match: map[string]any{"description": []any{"hall"}}}}},
	}
	m := NewMapper(card)
	for _, c := range []struct {
		verb, text string
		args       map[string]any
		want       *Unplaced
	}{
		{"ON", "no room given", map[string]any{}, &Unplaced{Why: NotGiven, Slot: "room"}},
		{"SET", "mode 'loud' is not a mode here", map[string]any{"mode": "loud"},
			&Unplaced{Why: NotAValue, Slot: "mode", Type: "mode", Word: "loud"}},
		{"SET", `mode "Nina's" is not a mode here`, map[string]any{"mode": "Nina's"},
			&Unplaced{Why: NotAValue, Slot: "mode", Type: "mode", Word: "Nina's"}},
		{"SET", "mode 3 is not a mode here", map[string]any{"mode": 3.0},
			&Unplaced{Why: NotAValue, Slot: "mode", Type: "mode", Word: "3"}},
		{"ON", "no room for room 'loft'", map[string]any{"room": "loft"},
			&Unplaced{Why: NoneThere, Slot: "room", Type: "room", Word: "loft"}},
		{"ON", "no room for room 'it\\'s \"up\"'", map[string]any{"room": `it's "up"`},
			&Unplaced{Why: NoneThere, Slot: "room", Type: "room", Word: `it's "up"`}},
		{"OFF", "no row for verb 'OFF'", map[string]any{}, nil},
	} {
		got, text := m.Map(c.verb, c.args)
		if got != nil || text != c.text {
			t.Errorf("%s %v: the mapper said %q, not %q", c.verb, c.args, text, c.text)
			continue
		}
		u := ParseUnplaced("mapper: " + text)
		switch {
		case (u == nil) != (c.want == nil):
			t.Errorf("%q read as %+v, not %+v", text, u, c.want)
		case u != nil && (u.Why != c.want.Why || u.Slot != c.want.Slot || u.Type != c.want.Type || u.Word != c.want.Word):
			t.Errorf("%q read as %+v, not %+v", text, *u, *c.want)
		case u != nil && u.Why != NotAValue && u.Text() != text:
			t.Errorf("%q written again as %q", text, u.Text())
		}
	}
	for _, other := range []string{"no row for SET mode=loud", "not this domain: 'x'", "RuntimeError: this domain has no host: it takes no intents"} {
		if u := ParseUnplaced("mapper: " + other); u != nil {
			t.Errorf("CONTROL: %q read as %+v", other, *u)
		}
	}
}
