package metishome

import (
	"os"
	"path/filepath"
	"testing"
)

// A host that must know a request's handle before the rules resolve it (a check that does nothing: nina-live's
// agenda, whose backend says whose event it is) reads it from the card: the handle's own name, or a word of its
// description, case aside. CONTROLs: a word no handle has, a type the card has not, and no card are none.
func TestAHandleIsTheOneACardsWordNames(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "domains", "agenda")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "intent.yaml"), []byte(`handles:
  target:
    her_cal: {description: ["hers", "her calendar", "the calendar"]}
    shopping: {description: ["shopping list"]}
`), 0o644)
	for _, c := range []struct{ typ, word, want string }{
		{"target", "hers", "her_cal"},
		{"target", "The Calendar", "her_cal"},
		{"target", "shopping", "shopping"}, // its own name
		{"target", "Shopping List", "shopping"},
		{"target", "the invented ledger", ""}, // CONTROL
		{"room", "hers", ""},                  // CONTROL: a type the card has not
	} {
		got, ok := CardHandleOf(root, "agenda", c.typ, c.word)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("%s %q: %q %v, want %q", c.typ, c.word, got, ok, c.want)
		}
	}
	if _, ok := CardHandleOf(root, "timers", "target", "hers"); ok {
		t.Error("CONTROL: no card, no handle")
	}
}
