package metishome

import "testing"

// A result that did not happen is failed, whatever path it came by; a done or a waiting one is not (CONTROL).
func TestFailedIsDecidedByTheStatusAlone(t *testing.T) {
	for _, s := range []string{"refused", "failed", "error", "expired", "cancelled"} {
		if !(Outcome{Status: s, Text: "I have drafted the email."}).Failed() {
			t.Fatalf("%s is not failed", s)
		}
	}
	for _, s := range []string{"done", pending, "doubted", ""} {
		if (Outcome{Status: s, Text: "Nothing was done."}).Failed() {
			t.Fatalf("CONTROL: %q is failed", s)
		}
	}
}
