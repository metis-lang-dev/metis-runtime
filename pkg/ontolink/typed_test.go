package ontolink

import (
	"os"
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
