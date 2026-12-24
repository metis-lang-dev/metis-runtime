package ontolink

import "testing"

// Offered: the deed and the class Ask would make of a verb with a frame, and nothing asked. Held against Ask itself:
// for a verb of one class and for a verb over several kinds of thing, the ticket's deed and class are Offered's.
// CONTROLS: where Ask makes no deed of it, Offered says so and names none.
func TestOfferedIsWhatAskWouldMakeOfIt(t *testing.T) {
	r := newRig(t)
	b := readTypedDomain(t, "devices_kinds", "devices_kinds")
	b.Plugin = "devices_kinds"
	r.Plugins["devices_kinds"] = &Plugin{Bridge: b}
	for name, typ := range map[string]string{"lamp1": "ha_lamp", "dry1": "ha_dehumidifier", "base1": "ha_device"} {
		if err := r.Device("devices_kinds", name, typ); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range []struct {
		plugin, verb string
		f            Frame
	}{
		{"air", "ON", nil},
		{"timers", "SET", Frame{"minutes": "10"}},
		{"devices_kinds", "on", Frame{"device": "lamp1"}},
		{"devices_kinds", "on", Frame{"device": "dry1"}},
		{"devices_kinds", "brighter", Frame{"device": "lamp1"}},
	} {
		crossed := len(r.Journal)
		deed, class, ok := r.Offered(c.plugin, c.verb, c.f)
		if !ok || deed == "" || class == "" {
			t.Errorf("%s %s %v: offered %q %q %v", c.plugin, c.verb, c.f, deed, class, ok)
			continue
		}
		if len(r.Journal) != crossed {
			t.Errorf("%s %s: Offered crossed something: %+v", c.plugin, c.verb, r.Journal[crossed:])
		}
		tk, o, err := r.Ask("owner", c.plugin, c.verb, c.f)
		if err != nil || tk.Deed != deed || tk.Class != class {
			t.Errorf("%s %s %v: Ask made %s on %s of it (%+v %v), Offered said %s on %s", c.plugin, c.verb, c.f, tk.Deed, tk.Class, o, err, deed, class)
		}
		r.Done(tk, Outcome{Status: "dropped"})
	}
	if d1, c1, _ := r.Offered("devices_kinds", "on", Frame{"device": "lamp1"}); d1 != "begin" || c1 != "lighting" {
		t.Errorf("on a lamp: %s %s", d1, c1)
	}
	if d2, c2, _ := r.Offered("devices_kinds", "on", Frame{"device": "dry1"}); d2 != "begin" || c2 != "dehumidifying" {
		t.Errorf("on a dehumidifier: %s %s, and never the lamp's", d2, c2)
	}
	for _, c := range []struct {
		what, plugin, verb string
		f                  Frame
	}{
		{"no such plugin", "nobody", "on", nil},
		{"a verb it does not offer", "air", "FLY", nil},
		{"a verb of its own, no deed of hers", "comfort", "QUERY", nil},
		{"each kind's deed, and no thing named", "devices_kinds", "on", nil},
		{"each kind's deed, on a thing nobody declared", "devices_kinds", "on", Frame{"device": "lamp9"}},
		{"each kind's deed, on a thing of a kind that has none", "devices_kinds", "on", Frame{"device": "base1"}},
	} {
		deed, class, ok := r.Offered(c.plugin, c.verb, c.f)
		if ok || deed != "" || class != "" {
			t.Errorf("CONTROL, %s: offered %q %q %v", c.what, deed, class, ok)
		}
		if tk, _, _ := r.Ask("owner", c.plugin, c.verb, c.f); tk.Deed != "" || tk.Class != "" {
			t.Errorf("CONTROL, %s: Ask made %s on %s of it, and Offered said none", c.what, tk.Deed, tk.Class)
		}
	}
	// a thing forgotten is no thing: the same verb has no deed again
	if err := r.Device("devices_kinds", "lamp1", ""); err != nil {
		t.Fatal(err)
	}
	if _, _, ok := r.Offered("devices_kinds", "on", Frame{"device": "lamp1"}); ok {
		t.Error("a thing its host forgot: still offered")
	}
}
