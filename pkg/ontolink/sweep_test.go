package ontolink

import (
	"errors"
	"strings"
	"testing"
)

// Everything off here, asked once (nina-narratives agency: asked_all and sweep): a lamp and a dehumidifier going on
// are each admitted by one question, and each device's own call then goes on its pass, with no second question.
// CONTROLS: a class that is still there is not asked, and its device has no pass (its call asks her as ever); a pass
// is its device's and its verb's, once; rules with no asked_all are told apart (ErrNoSweep).
func TestEverythingThereIsAskedOnce(t *testing.T) {
	r := newRig(t)
	if !r.T.Preds["asked_all"] {
		t.Skip("this checkout's agency has no asked_all")
	}
	b := readTypedDomain(t, "devices", "devices_kinds")
	b.Plugin = "devices_kinds"
	r.Plugins["devices_kinds"] = &Plugin{Bridge: b}
	devs := map[string]string{"lamp1": "ha_lamp", "dry1": "ha_dehumidifier"}
	for name, typ := range devs {
		if err := r.Device("devices_kinds", name, typ); err != nil {
			t.Fatal(err)
		}
	}
	questions := 0
	r.Log = func(c Crossing) {
		if c.From == "link" && c.To == "director" {
			questions++
		}
	}
	there := []string{"dehumidifying", "lighting"}
	r.readings = []string{"going_on(lighting,here)", "going_on(dehumidifying,here)"}
	got, err := r.AskAll("owner", "devices_kinds", "off", "occurrence", devs, there, Frame{})
	if err != nil || questions != 1 {
		t.Fatalf("asked %d times: %v", questions, err)
	}
	for _, c := range there {
		if got[c].Status != "admitted" || got[c].Deed != "end" {
			t.Errorf("%s: %+v", c, got[c])
		}
	}
	for dev, class := range map[string]string{"lamp1": "lighting", "dry1": "dehumidifying"} {
		tk, o, err := r.Ask("owner", "devices_kinds", "off", Frame{"device": dev})
		if err != nil || o.Status != "admitted" || tk.Class != class {
			t.Errorf("off %s on its pass: %+v %+v %v", dev, tk, o, err)
		}
		r.Done(tk, Outcome{Status: "done"})
	}
	if questions != 1 {
		t.Errorf("each device's call asked her again: %d questions", questions)
	}
	tk, _, _ := r.Ask("owner", "devices_kinds", "off", Frame{"device": "lamp1"})
	r.Done(tk, Outcome{Status: "done"})
	r.control("a pass is taken once: the lamp's second call asks her", questions == 2)
	tk, _, _ = r.Ask("owner", "devices_kinds", "on", Frame{"device": "lamp1"})
	r.Done(tk, Outcome{Status: "done"})
	r.control("a pass is its verb's: on asks her", questions == 3)

	r.readings = []string{"going_on(lighting,here)", "still(dehumidifying,here)"}
	got, _ = r.AskAll("owner", "devices_kinds", "off", "occurrence", devs, there, Frame{})
	if got["lighting"].Status != "admitted" || got["dehumidifying"].Reason != "not_asked" {
		t.Errorf("the dryer still: %+v", got)
	}
	n := questions
	tk, _, _ = r.Ask("owner", "devices_kinds", "off", Frame{"device": "dry1"})
	r.Done(tk, Outcome{Status: "done"})
	r.control("a device of a class not asked has no pass: its call asks her", questions == n+1)
	r.DropPasses()
	tk, _, _ = r.Ask("owner", "devices_kinds", "off", Frame{"device": "lamp1"})
	r.Done(tk, Outcome{Status: "done"})
	r.control("dropped, the lamp's pass is gone", questions == n+2)

	saved := r.T.Preds
	r.T.Preds = map[string]bool{}
	_, err = r.AskAll("owner", "devices_kinds", "off", "occurrence", devs, there, Frame{})
	r.T.Preds = saved
	if !errors.Is(err, ErrNoSweep) {
		t.Errorf("CONTROL: rules with no asked_all: %v", err)
	}
}

// WHAT A DEVICE KEEPS IS HER PORT'S (nina-narratives port/her.rows: kept, activity's kept block, generated from the
// plugins' ports): airing and lighting are kept, so the world says in every place whether one goes on. CONTROL: a
// timer is loose (no device keeps it).
func TestWhatADeviceKeepsIsHerTables(t *testing.T) {
	r := newRig(t)
	for _, c := range []string{"airing", "lighting"} {
		if !r.T.Kept[c] {
			t.Errorf("%s is not kept: %v", c, r.T.Kept)
		}
	}
	if r.T.Kept["timer"] || r.T.Kept["occurrence"] {
		t.Errorf("CONTROL: a loose class is kept: %v", r.T.Kept)
	}
}

// A PERSON'S VERB IS NEVER HERS TO ASK (the Fire, 2026-12-16: her acting task, the comfort card having refused it,
// set the thermostat through the devices card's SET, a verb its port marks persons). Asked as her own (Her), the
// port's persons verb is declined at the link before her director is asked, alone and for everything there; a
// person's own call of it is asked of her rules as ever. CONTROL: ON, a verb of the same card that is hers too, is
// still asked of her director for her; and the test's verb is one the port marks (else it says nothing).
func TestAPersonsVerbIsNeverHersToAsk(t *testing.T) {
	r := newRig(t)
	b := readTypedDomain(t, "devices", "devices_kinds")
	b.Plugin = "devices_kinds"
	r.Plugins["devices_kinds"] = &Plugin{Bridge: b}
	if err := r.Device("devices_kinds", "lamp1", "ha_lamp"); err != nil {
		t.Fatal(err)
	}
	o := b.Offers["brighter"]
	r.control("the port marks brighter a person's verb", o.Hers != nil && !*o.Hers)
	questions := 0
	r.Log = func(c Crossing) {
		if c.From == "link" && c.To == "director" {
			questions++
		}
	}
	tk, out, err := r.Ask(Her, "devices_kinds", "brighter", Frame{"device": "lamp1"})
	if err != nil || out.Status != "declined" || out.Reason != "persons" || tk.ID != 0 || questions != 0 {
		t.Fatalf("her brighter: %+v %+v %v, %d questions", tk, out, err, questions)
	}
	if txt := declinedText(out); !strings.Contains(txt, "only a person asks for this") {
		t.Errorf("her brighter is told %q", txt)
	}
	if r.T.Preds["asked_all"] {
		got, err := r.AskAll(Her, "devices_kinds", "brighter", "lighting", map[string]string{"lamp1": "ha_lamp"}, []string{"lighting"}, Frame{})
		if err != nil || len(got) != 0 || questions != 0 {
			t.Errorf("her brighter for everything there: %+v %v, %d questions", got, err, questions)
		}
	}
	_, out, err = r.Ask("owner", "devices_kinds", "brighter", Frame{"device": "lamp1"})
	if err != nil || out.Reason == "persons" || questions != 1 {
		t.Errorf("the owner's brighter: %+v %v, %d questions", out, err, questions)
	}
	tk, out, err = r.Ask(Her, "devices_kinds", "on", Frame{"device": "lamp1"})
	r.control("her ON is asked of her director", err == nil && out.Reason != "persons" && questions == 2)
	if tk.ID != 0 {
		r.Done(tk, Outcome{Status: "done"})
	}
}
