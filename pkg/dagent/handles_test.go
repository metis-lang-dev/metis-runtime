package dagent

import "testing"

// The home's map replaces the card's handles of the kinds the card has (one image for every home); the other kinds
// stay as the card has them, and a slot with no words stays out.
func TestTheMapsHandlesReplaceTheCards(t *testing.T) {
	s := &Spec{Card: Card{Handles: map[string][]Handle{
		"light": {{Name: "l1", Match: map[string]any{"description": []any{"old light"}}}},
		"timer": {{Name: "t1", Match: map[string]any{"description": []any{"egg timer"}}}}}}}
	got := s.WithHandles(map[string][]string{"light": {"l1", "l4", "l5", "la"}, "room": {"r1"}},
		map[string][]string{"l1": {"hall light"}, "l4": {"reading lamp"}, "l5": nil, "la": {"light"}, "r1": {"hall"}})
	var names []string
	for _, h := range got.Card.Handles["light"] {
		names = append(names, h.Name)
	}
	if len(names) != 3 || names[0] != "l1" || names[1] != "l4" || names[2] != "la" {
		t.Errorf("lights: %v", names)
	}
	if _, ok := got.Card.Handles["room"]; ok {
		t.Error("a kind the card has no handles of was added")
	}
	if got.Card.Handles["timer"][0].Name != "t1" || s.Card.Handles["light"][0].Match["description"].([]any)[0] != "old light" {
		t.Error("the other kinds, or the card itself, changed")
	}
	m := NewMapper(got.Card)
	var used []string
	if h, why := m.resolve("light", "device", map[string]any{"device": "reading lamp"}, &used, false); h != "l4" {
		t.Errorf("reading lamp: %q %s", h, why)
	}
}

// A kind the map has none of (an empty order) leaves the card with no handle of it: "the light" is the standing
// fallback (lx: "there is no such light"), never the card's own l1. CONTROL: the card's handle before.
func TestAKindTheMapHasNoneOfLeavesOnlyTheFallback(t *testing.T) {
	s := &Spec{Card: Card{Handles: map[string][]Handle{
		"light": {{Name: "l1", Match: map[string]any{"description": []any{"light", "studio light"}}}}},
		Fallback: map[string]string{"light": "lx"}}}
	var used []string
	if h, _ := NewMapper(s.Card).resolve("light", "device", map[string]any{"device": "light"}, &used, false); h != "l1" {
		t.Fatalf("CONTROL: the card's light: %q", h)
	}
	got := s.WithHandles(map[string][]string{"light": {}}, map[string][]string{})
	if hs := got.Card.Handles["light"]; len(hs) != 0 {
		t.Errorf("handles kept: %v", hs)
	}
	m := NewMapper(got.Card)
	if h, _ := m.resolve("light", "device", map[string]any{"device": "light"}, &used, false); h != "" {
		t.Errorf("strict: %q", h)
	}
	if h, _ := m.resolve("light", "device", map[string]any{"device": "light"}, &used, true); h != "lx" {
		t.Errorf("fallback: %q", h)
	}
}

// The place has none of a kind and nothing was said of it: the standing handle takes it, so the rules refuse (rx:
// there is no such room) instead of an error. CONTROL: with a handle of the kind, nothing said is still asked for.
func TestNothingSaidOfAKindThePlaceHasNoneOfIsTheFallback(t *testing.T) {
	none := Card{Handles: map[string][]Handle{"room": nil}, Fallback: map[string]string{"room": "rx"}}
	var used []string
	if h, why := NewMapper(none).resolve("room", "room", map[string]any{}, &used, true); h != "rx" {
		t.Errorf("none: %q %s", h, why)
	}
	if h, why := NewMapper(none).resolve("room", "room", map[string]any{}, &used, false); h != "" || why != "no room given" {
		t.Errorf("strict: %q %s", h, why)
	}
	one := Card{Handles: map[string][]Handle{"room": {{Name: "r1", Match: map[string]any{"description": []any{"hall"}}}}},
		Fallback: map[string]string{"room": "rx"}}
	if h, why := NewMapper(one).resolve("room", "room", map[string]any{}, &used, true); h != "" || why != "no room given" {
		t.Errorf("CONTROL: a room here: %q %s", h, why)
	}
}
