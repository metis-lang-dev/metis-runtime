package ontolink

import (
	"os"
	"reflect"
	"strings"
	"testing"
)

// testdata/typed: nina-ha-plugin's air port (149fe77) as it is, its classes named in each verb's row, and the same port
// over its own device types (`type ha_recuperator < individual open. is_a(X, airing) :- X : ha_recuperator.`), each
// compiled by metisc --rows against her ontology with `individual` and `is_a` (spec 21 §3; s-bc9a6dee
// steps/upcast-complete.md). Read by the link they are one bridge: the class of each verb comes from its device.
func readTypedPort(t *testing.T, name string) *Bridge {
	return readTypedDomain(t, strings.SplitN(name, "_", 2)[0], name)
}

func readTypedDomain(t *testing.T, domain, name string) *Bridge {
	t.Helper()
	raw, err := os.ReadFile("testdata/typed/" + name + "/port.rows")
	if err != nil {
		t.Fatal(err)
	}
	b, err := ReadPort(domain, string(raw), nil)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// glow, a type unrelated to air's: its lamps light. A notion over the device type is read as the class too.
func TestALampOverItsDeviceSaysWhatItsClassSaid(t *testing.T) {
	byClass, byDevice := readTypedPort(t, "glow_class"), readTypedPort(t, "glow_typed")
	if len(byClass.Offers) != 6 {
		t.Fatalf("%d offers", len(byClass.Offers))
	}
	for v, o := range byClass.Offers {
		d := byDevice.Offers[v]
		if d.Device != "ha_light" || d.Deed != o.Deed || d.Class != o.Class {
			t.Errorf("%s: %+v by device, %+v by class", v, d, o)
		}
	}
	for n, c := range byClass.Concepts {
		if byDevice.Concepts[n] != c {
			t.Errorf("%s: %+v by device, %+v by class", n, byDevice.Concepts[n], c)
		}
	}
	if len(byDevice.Reports) != len(byClass.Reports) {
		t.Errorf("reports %d/%d", len(byDevice.Reports), len(byClass.Reports))
	}
}

func TestAPortOverItsDevicesSaysWhatItsClassesSaid(t *testing.T) {
	byClass, byDevice := readTypedPort(t, "air_class"), readTypedPort(t, "air_typed")
	if len(byClass.Offers) != 9 || len(byDevice.Offers) != len(byClass.Offers) {
		t.Fatalf("offers: %d by class, %d by device", len(byClass.Offers), len(byDevice.Offers))
	}
	for v, o := range byClass.Offers {
		d := byDevice.Offers[v]
		want := map[string]string{"heating": "ha_heater", "airing": "ha_recuperator"}[o.Class]
		if d.Device != want || o.Device != "" {
			t.Errorf("%s: device %q (by class %q), want %q", v, d.Device, o.Device, want)
		}
		d.Device = ""
		if d.Deed != o.Deed || d.Class != o.Class || len(d.Where) != len(o.Where) || (d.Hers == nil) != (o.Hers == nil) {
			t.Errorf("%s: %+v by device, %+v by class", v, d, o)
		}
	}
	if len(byDevice.Concepts) != len(byClass.Concepts) || len(byDevice.Measures) != len(byClass.Measures) {
		t.Errorf("concepts %d/%d, measures %d/%d", len(byDevice.Concepts), len(byClass.Concepts),
			len(byDevice.Measures), len(byClass.Measures))
	}
}

// A device type her ontology gives no class is refused, as a verb with no deed is: CONTROL for the reading above
// (without is_a's rows the verbs' cells stay `*ha_recuperator`, which is no class of hers).
func TestADeviceTypeWithNoClassIsRefused(t *testing.T) {
	raw, err := os.ReadFile("testdata/typed/air_typed/port.rows")
	if err != nil {
		t.Fatal(err)
	}
	var kept []string
	under := ""
	for _, l := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(l, "H ") {
			under = l
		}
		if under == "H is_a" && strings.HasPrefix(l, "h *ha_recuperator ") {
			continue
		}
		kept = append(kept, l)
	}
	_, err = ReadPort("air", strings.Join(kept, "\n"), nil)
	if err == nil || !strings.Contains(err.Error(), "ha_recuperator") {
		t.Fatalf("read without its is_a: %v", err)
	}
	two := strings.Replace(string(raw), "h *ha_recuperator airing", "h *ha_recuperator airing\nh *ha_recuperator heating", 1)
	if _, err := ReadPort("air", two, nil); err == nil || !strings.Contains(err.Error(), "both") {
		t.Fatalf("read with two classes for one device type: %v", err)
	}
}

// testdata/typed/devices_kinds: one card for a lamp and a dehumidifier under one type of the plugin's (ha_device, a
// base: no class of its own). ON is a deed for each kind: begin on a lamp's lighting, begin on a dehumidifier's
// dehumidifying. The called device's declared kind says which; with none, the call is declined, never taken as the
// lamp's (step 5's bug: the voice's ON on a dehumidifier became begin lighting).
func TestOneVerbIsEachKindsDeed(t *testing.T) {
	b := readTypedDomain(t, "devices", "devices_kinds")
	on := b.Offers["on"]
	want := map[string]DeedOn{"ha_lamp": {"begin", "lighting"}, "ha_dehumidifier": {"begin", "dehumidifying"}}
	if on.Deed != "" || on.Class != "" || !reflect.DeepEqual(on.Kinds, want) {
		t.Fatalf("on: %+v", on)
	}
	if br := b.Offers["brighter"]; br.Deed != "raise" || br.Class != "lighting" || br.Device != "ha_lamp" || br.Kinds != nil {
		t.Fatalf("brighter, the lamp's only: %+v", br)
	}
	for typ, d := range want {
		if o, ok := on.For(typ, b.Types); !ok || o.Deed != d.Deed || o.Class != d.Class || o.Device != typ {
			t.Errorf("on for a %s: %+v %v", typ, o, ok)
		}
	}
	if _, ok := on.For("ha_device", b.Types); ok {
		t.Error("on for a device of no kind: taken")
	}
	if b.Types["ha_lamp"] != "ha_device" || b.Types["ha_device"] != "individual" {
		t.Errorf("types %v", b.Types)
	}
}

// A request by verb: the device's kind is declared by its host (Link.Device). With no device named, with one whose
// kind is not declared, or of a kind with no deed for the verb, the call is declined at the port, before the director
// is asked: CONTROL for the director's test below (the same calls with the kinds declared reach it).
func TestAKindlessDeviceIsNeverGuessed(t *testing.T) {
	b := readTypedDomain(t, "devices", "devices_kinds")
	l := &Link{Plugins: map[string]*Plugin{"devices": {Bridge: b}}}
	if err := l.Device("devices", "dry1", "ha_toaster"); err == nil {
		t.Error("a kind its port does not have: taken")
	}
	if err := l.Device("nobody", "dry1", "ha_dehumidifier"); err == nil {
		t.Error("a device of no plugin: taken")
	}
	if err := l.Device("devices", "base1", "ha_device"); err != nil {
		t.Fatal(err)
	}
	for _, f := range []Frame{{}, {"device": "dry1"}, {"device": "base1"}} {
		if tk, o, err := l.Ask("owner", "devices", "on", f); err != nil || o.Status != "declined" || o.Reason != "cannot" || tk.Class != "" {
			t.Errorf("on %v: %+v %+v %v", f, tk, o, err)
		}
	}
	if err := l.Device("devices", "base1", ""); err != nil || b.Devices["base1"] != "" {
		t.Errorf("forgotten: %v %v", err, b.Devices)
	}
}

// Through her director (the rig; ONTOLINK_NARRATIVES): ON asked on a lamp is begin lighting, ON asked on a
// dehumidifier is begin dehumidifying, each judged by her rules on its own class.
func TestOnIsTheCalledDevicesDeed(t *testing.T) {
	r := newRig(t)
	b := readTypedDomain(t, "devices_kinds", "devices_kinds")
	b.Plugin = "devices_kinds"
	r.Plugins["devices_kinds"] = &Plugin{Bridge: b}
	for name, typ := range map[string]string{"lamp1": "ha_lamp", "dry1": "ha_dehumidifier"} {
		if err := r.Device("devices_kinds", name, typ); err != nil {
			t.Fatal(err)
		}
	}
	for dev, class := range map[string]string{"lamp1": "lighting", "dry1": "dehumidifying"} {
		tk, o, err := r.Ask("owner", "devices_kinds", "on", Frame{"device": dev})
		if err != nil || o.Status == "declined" || tk.Deed != "begin" || tk.Class != class {
			t.Errorf("on %s: %+v %+v %v, want begin %s", dev, tk, o, err, class)
		}
		r.Done(tk, Outcome{Status: "done"})
	}
}

// testdata/typed/tuya_adapter: an adapter's ontology.yaml (providers.py's tuya example) said as a port, its six new
// rows declared there as her port.llp will (steps/upcast-complete.md O3). Read, it says what the YAML said.
func TestAnAdapterSaidAsAPort(t *testing.T) {
	b := readTypedDomain(t, "tuya", "tuya_adapter")
	for v, want := range map[string]Offer{
		"lamp_dim": {Deed: "set", Class: "lighting", Device: "tuya_lamp", Cmd: "lamp_dim"},
		"on":       {Deed: "begin", Class: "function", Device: "tuya_scenter", Cmd: "tuya_control", By: map[string]string{"action": "on"}},
		"off":      {Deed: "end", Class: "function", Device: "tuya_scenter", Cmd: "tuya_control", By: map[string]string{"action": "off"}},
	} {
		if got := b.Offers[v]; !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %+v, want %+v", v, got, want)
		}
	}
	if o := b.Own["docs_read"]; o.Reads != "document" || o.Hosted {
		t.Errorf("docs_read: %+v", o)
	}
	if o := b.Own["kitchen_readings"]; !o.Hosted || o.Reads != "" {
		t.Errorf("kitchen_readings: %+v", o)
	}
	if o, ok := b.Own["tuya_devices"]; !ok || o.Reads != "" || o.Hosted {
		t.Errorf("tuya_devices: %+v %v", o, ok)
	}
	if b.ReadsAs["temperature"] != (Reading{"temperature", "here"}) || b.Signs["speed"] != "airing" ||
		!reflect.DeepEqual(b.Provides["home"], []string{"lighting"}) {
		t.Errorf("readings %v, signs %v, provides %v", b.ReadsAs, b.Signs, b.Provides)
	}
	// a port of before (testdata/typed/air_class) has none of them
	if a := readTypedPort(t, "air_class"); a.ReadsAs != nil || a.Signs != nil || a.Provides != nil {
		t.Errorf("air: %v %v %v", a.ReadsAs, a.Signs, a.Provides)
	}
}

// known_as (nina-narratives ontology/port/port.llp): the plugin's own label for each kind of its devices, as its
// discovery says it of a device. Read, each label names its kind, and a device declared by it gets that kind's deed:
// a "light" is a lamp, ON on it begin lighting; a "dryer" a dehumidifier, ON on it begin dehumidifying. CONTROLS: a
// label the port does not have names nothing; a port without the rows (devices_kinds) has none; rows in which one
// label names two kinds are refused.
func TestADevicesKindIsKnownByItsPortsLabel(t *testing.T) {
	b := readTypedDomain(t, "known", "known_kinds")
	if !reflect.DeepEqual(b.KnownAs, map[string]string{"light": "kd_lamp", "dryer": "kd_dehumidifier"}) {
		t.Fatalf("known as %v", b.KnownAs)
	}
	l := &Link{Plugins: map[string]*Plugin{"known": {Bridge: b}}}
	for name, label := range map[string]string{"desk": "light", "cellar": "dryer"} {
		if err := l.Device("known", name, b.KnownAs[label]); err != nil {
			t.Fatal(err)
		}
	}
	for name, class := range map[string]string{"desk": "lighting", "cellar": "dehumidifying"} {
		if o, ok := b.Offers["on"].For(b.Devices[name], b.Types); !ok || o.Deed != "begin" || o.Class != class {
			t.Errorf("on the %s: %+v %v, want begin %s", name, o, ok, class)
		}
	}
	if b.KnownAs["fan"] != "" {
		t.Errorf("CONTROL: a label it does not have names %s", b.KnownAs["fan"])
	}
	if a := readTypedDomain(t, "devices", "devices_kinds"); a.KnownAs != nil {
		t.Errorf("CONTROL: a port without known_as: %v", a.KnownAs)
	}
	raw, _ := os.ReadFile("testdata/typed/known_kinds/port.rows")
	twice := strings.Replace(string(raw), "h *kd_lamp light\n", "h *kd_lamp light\nh *kd_lamp dryer\n", 1)
	if _, err := ReadPort("known", twice, nil); err == nil || !strings.Contains(err.Error(), "one kind") {
		t.Errorf("CONTROL: a label naming two kinds: %v", err)
	}
}

// reaches (nina-narratives ontology/port/port.llp): the parts of a contact a deed reaches someone at. Two unrelated
// providers: a mail draft reaches a contact's mail, a chat send their WhatsApp. CONTROLS: a port without the row
// reaches any part (Reaches empty); a reaches row on a verb that is no deed of the domain's is refused.
func TestADeedReachesThePartsItsPortSays(t *testing.T) {
	if r := readTypedDomain(t, "mail", "mail_reaches").Offers["draft"].Reaches; !reflect.DeepEqual(r, []string{"mail"}) {
		t.Errorf("draft reaches %v, want [mail]", r)
	}
	if r := readTypedDomain(t, "chat", "chat_reaches").Offers["chat_send"].Reaches; !reflect.DeepEqual(r, []string{"whatsapp"}) {
		t.Errorf("chat_send reaches %v, want [whatsapp]", r)
	}
	for v, o := range readTypedDomain(t, "devices", "devices_kinds").Offers {
		if o.Reaches != nil {
			t.Errorf("CONTROL: %s of a port without reaches reaches %v", v, o.Reaches)
		}
	}
	raw, _ := os.ReadFile("testdata/typed/mail_reaches/port.rows")
	own := strings.Replace(string(raw), "H reaches\nh draft mail\n", "H reaches\nh draft mail\nh search mail\n", 1)
	if own == string(raw) {
		t.Fatal("the mail rows have no reaches row to add to")
	}
	if _, err := ReadPort("mail", own, nil); err == nil || !strings.Contains(err.Error(), "no deed") {
		t.Errorf("CONTROL: reaches on a verb of its own: %v", err)
	}
}

// A kind's known_as holds of the kinds below it too (known_as(X, fan) :- X : ha_fan, and a plugin's recuperator
// under ha_fan): the label names the kind above, in either order of the rows; the sub-kind is its plugin's to
// declare. CONTROL: two kinds neither of which is below the other stay refused (the test above).
func TestALabelNamesTheKindAboveItsSubKinds(t *testing.T) {
	raw, _ := os.ReadFile("testdata/typed/known_kinds/port.rows")
	sub := strings.Replace(string(raw), "\nT kd_lamp ", "\nT kd_desk_lamp kd_lamp open\nT kd_lamp ", 1)
	for name, rows := range map[string]string{
		"after":  strings.Replace(sub, "h *kd_lamp light\n", "h *kd_lamp light\nh *kd_desk_lamp light\n", 1),
		"before": strings.Replace(sub, "h *kd_lamp light\n", "h *kd_desk_lamp light\nh *kd_lamp light\n", 1),
	} {
		if !strings.Contains(rows, "h *kd_desk_lamp light") || !strings.Contains(rows, "T kd_desk_lamp kd_lamp") {
			t.Fatalf("%s: the fixture did not take the sub-kind", name)
		}
		b, err := ReadPort("known", rows, nil)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if b.KnownAs["light"] != "kd_lamp" {
			t.Errorf("%s: light names %q, want kd_lamp", name, b.KnownAs["light"])
		}
	}
}
