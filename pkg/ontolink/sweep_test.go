package ontolink

import (
	"errors"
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
