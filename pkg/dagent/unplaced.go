package dagent

import (
	"fmt"
	"regexp"
	"strings"
)

// Unplaced is why the mapper could not place an intent's argument on its card, as data: a host makes its
// question or its refusal from it, not from the reason's words.
//
// The reason still travels as text (an error reply's "mapper: ..."), byte for byte as py's twin writes it: Text
// writes it and ParseUnplaced reads it back, both here, so the words and the data cannot part.
type Unplaced struct {
	// Why: NotGiven (no word for the slot), NotAValue (the word is none of the type's values here), NoneThere
	// (a word the card takes, with no handle of the type for it: a room that has none of the card's things).
	Why  string `json:"why"`
	Slot string `json:"slot"`           // the intent's argument: room
	Type string `json:"type,omitempty"` // the card's type of it; empty for NotGiven (the reason does not name it)
	Word string `json:"word,omitempty"` // what the person said for it, as the mapper read it; empty for NotGiven

	said any // the argument's value as it came (a number is written as py writes one, not as a word)
}

const (
	NotGiven  = "not_given"
	NotAValue = "not_a_value"
	NoneThere = "none_there"
)

// Text is the mapper's reason, as py's mapper words it.
func (u Unplaced) Text() string {
	switch u.Why {
	case NotGiven:
		return "no " + u.Slot + " given"
	case NotAValue:
		var v any = u.Word
		if u.said != nil {
			v = u.said
		}
		return fmt.Sprintf("%s %s is not a %s here", u.Slot, pyRepr(v), u.Type)
	default:
		return fmt.Sprintf("no %s for %s %s", u.Type, u.Slot, pyRepr(u.Word))
	}
}

var (
	unGiven = regexp.MustCompile(`^no (\S+) given$`)
	unValue = regexp.MustCompile(`^(\S+) (.+) is not a (\S+) here$`)
	unThere = regexp.MustCompile(`^no (\S+) for (\S+) (.+)$`)
)

// ParseUnplaced reads a mapper's reason back (with or without the error's "mapper: "), nil when the text is not
// one about an argument ("no row for verb ...", any other error).
func ParseUnplaced(text string) *Unplaced {
	t := strings.TrimPrefix(text, "mapper: ")
	if m := unGiven.FindStringSubmatch(t); m != nil {
		return &Unplaced{Why: NotGiven, Slot: m[1]}
	}
	if m := unValue.FindStringSubmatch(t); m != nil {
		if w, ok := pyUnrepr(m[2]); ok {
			return &Unplaced{Why: NotAValue, Slot: m[1], Type: m[3], Word: w}
		}
	}
	if m := unThere.FindStringSubmatch(t); m != nil && m[1] != "row" {
		if w, ok := pyUnrepr(m[3]); ok {
			return &Unplaced{Why: NoneThere, Slot: m[2], Type: m[1], Word: w}
		}
	}
	return nil
}

// pyUnrepr undoes pyRepr for a string (a quoted one); a number or a word without quotes is given back as it is.
func pyUnrepr(s string) (string, bool) {
	if len(s) < 2 || (s[0] != '\'' && s[0] != '"') {
		return s, !strings.ContainsAny(s, `'"`)
	}
	q := s[0]
	if s[len(s)-1] != q {
		return "", false
	}
	var b strings.Builder
	in := s[1 : len(s)-1]
	for i := 0; i < len(in); i++ {
		c := in[i]
		if c == q {
			return "", false // an unescaped quote of its own kind: not one repr
		}
		if c != '\\' {
			b.WriteByte(c)
			continue
		}
		if i++; i == len(in) {
			return "", false
		}
		switch in[i] {
		case 'n':
			b.WriteByte('\n')
		case 't':
			b.WriteByte('\t')
		default:
			b.WriteByte(in[i])
		}
	}
	return b.String(), true
}
