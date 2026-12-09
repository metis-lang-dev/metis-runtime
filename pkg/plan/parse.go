package plan

import (
	"fmt"
	"regexp"
	"strconv"
	"strings"
)

var optRe = regexp.MustCompile(`^([a-z_][a-z0-9_]*)[:(]([a-z_][a-z0-9_]*)\)?$`)

// Parse reads the shell's words: GOAL [with D:K ...] [without D:K ...] [within N] [as ROLE] [alternatives M].
func Parse(arg string) (Request, error) {
	w := strings.Fields(arg)
	if len(w) == 0 {
		return Request{}, fmt.Errorf("no goal")
	}
	q, key := Request{Goal: w[0]}, ""
	for _, x := range w[1:] {
		switch x {
		case "with", "without", "within", "as", "alternatives":
			key = x
			continue
		}
		switch key {
		case "with", "without":
			m := optRe.FindStringSubmatch(strings.TrimSuffix(x, ","))
			if m == nil {
				return q, fmt.Errorf("an option is DEED:CLASS, not %s", x)
			}
			if key == "with" {
				q.With = append(q.With, Option{m[1], m[2]})
			} else {
				q.Without = append(q.Without, Option{m[1], m[2]})
			}
		case "within", "alternatives":
			n, err := strconv.Atoi(x)
			if err != nil {
				return q, err
			}
			if key == "within" {
				q.Within = n
			} else {
				q.Alternatives = n
			}
		case "as":
			q.As = x
		default:
			return q, fmt.Errorf("unexpected %s", x)
		}
	}
	return q, nil
}
