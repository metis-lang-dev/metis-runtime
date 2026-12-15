package portlink

import "testing"

// AN INTENT ROW'S COMMAND IS ITS TEMPLATE, CONSTANTS INCLUDED: what an offer is said to lead to is checked against
// the rules that take that command, not every command of its predicate. Two unrelated verbs of one predicate: a
// recuperator's night speed, and its heater (a heating switch). CONTROL: cmd_air(off, …) leads to nothing cmd_air(on,
// …) leads to; a rule over a variable takes every verb; a predicate of its own still works as before.
func TestAnIntentsCommandIsItsTemplateConstantsIncluded(t *testing.T) {
	src := `
  night [dyn] : cmd_air(night, U) * $power(on, U) -o night_mode(U) * done(night).
  heat_up [dyn] : cmd_air(heat_on, U) * heater_off(U) -o heater_on(U) * done(heat).
  air_off [dyn] : cmd_air(off, U) * $power(on, U) -o done(off).
  unknown [dyn] : cmd_air(V, ux) * act_of(V, A) -o refused(A).
  play [dyn] : cmd_play(O) * idle -o active(O) * done(play).
`
	for _, c := range []struct {
		cmd, leaves string
		want        bool
	}{
		{"cmd_air(night, {device:unit})", "night_mode", true},
		{"cmd_air(heat_on, {device:unit})", "heater_on", true},
		{"cmd_air(off, {device:unit})", "night_mode", false}, // CONTROL: another verb of the predicate
		{"cmd_air(night, {device:unit})", "heater_on", false},
		{"cmd_air(on, {device:unit})", "refused", true}, // the rule over a variable takes it
		{"cmd_air(on, {device:unit})", "done", false},   // CONTROL: no rule takes on to done
		{"cmd_play({music:option})", "active", true},    // a predicate of its own, as before
		{"cmd_play({music:option})", "night_mode", false},
	} {
		if got := leadsTo(src, c.cmd, c.leaves); got != c.want {
			t.Errorf("leadsTo(%s, %s) = %v, want %v", c.cmd, c.leaves, got, c.want)
		}
	}
}
