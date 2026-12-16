package dagent

import "testing"

// A DO-LINE'S ATOM IS READ AS ONE, WITH OR WITHOUT SPACES BETWEEN ITS ARGUMENTS: '+cmd_air(night, u1)' is the
// atom cmd_air(night,u1), as the counts spell it, and a count after it is still its count. CONTROLS: a count that is
// not a number is refused; a space in a quoted argument is kept; an atom without arguments reads as before.
func TestADoLinesAtomIsOneWithOrWithoutSpaces(t *testing.T) {
	for _, c := range []struct {
		line string
		sign byte
		atom string
		n    int
	}{
		{"+cmd_air(night, u1)", '+', "cmd_air(night,u1)", 1},
		{"-cmd_air( heat_on ,u2 ) 2", '-', "cmd_air(heat_on,u2)", 2},
		{"do +mode(u1, boost) 1", '+', "mode(u1,boost)", 1},
		{"+cmd_air(night,u1) 3", '+', "cmd_air(night,u1)", 3},
		{`+said("a b", u1)`, '+', `said("a b",u1)`, 1}, // CONTROL: a quoted space is the argument's own
		{"+idle 2", '+', "idle", 2},                    // CONTROL: no arguments, as before
	} {
		sign, atom, n, err := parseDo(c.line)
		if err != nil || sign != c.sign || atom != c.atom || n != c.n {
			t.Errorf("parseDo(%q) = %c %q %d %v, want %c %q %d", c.line, sign, atom, n, err, c.sign, c.atom, c.n)
		}
	}
	for _, bad := range []string{"+cmd_air(night, u1) many", "+cmd_air(night, u1) 1 2", "cmd_air(night)"} {
		if _, _, _, err := parseDo(bad); err == nil { // CONTROL: what is not a do-line is still refused
			t.Errorf("parseDo(%q) read it", bad)
		}
	}
}
