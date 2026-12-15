package dagent

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Statics is a program's static part as its rules.wire states it (metis-lang spec 21 §5): its type tree (the `T`
// records) and every answer of each static predicate some rule reads (`H`, `h`), computed at the build. A host reads
// her vocabulary here, never from her sources: the image is what runs.
type Statics struct {
	types  []TypeRow
	byName map[string]int
	rows   map[string][]Term
}

// TypeRow is one type of the tree: its parent ("" for a root), its kind (closed, open or base) and its own members in
// declared order.
type TypeRow struct {
	Name, Parent, Kind string
	Own                []string
}

// ReadStatics reads a rules.wire's type and row records; the rest of it (stages, rules, init) is the runtime's.
func ReadStatics(wire []byte) (*Statics, error) {
	s := &Statics{byName: map[string]int{}, rows: map[string][]Term{}}
	lines := strings.Split(string(wire), "\n")
	format, pred := "", ""
	for i, l := range lines {
		f := strings.Fields(l)
		if len(f) == 0 || strings.HasPrefix(f[0], "#") {
			continue
		}
		if format == "" {
			if f[0] != "M" || len(f) != 2 || (f[1] != "1" && f[1] != "2") {
				return nil, fmt.Errorf("no rule wire: its first record is %q, not `M 1` or `M 2` (metisc --rules)", l)
			}
			format = f[1]
			continue
		}
		switch f[0] {
		case "T":
			if len(f) < 4 {
				return nil, fmt.Errorf("line %d: a type record with %d fields", i+1, len(f))
			}
			t := TypeRow{Name: f[1], Kind: f[3], Own: slices.Clone(f[4:])}
			if f[2] != "-" {
				t.Parent = f[2]
			}
			if _, twice := s.byName[t.Name]; twice {
				return nil, fmt.Errorf("line %d: the type %s twice", i+1, t.Name)
			}
			s.byName[t.Name] = len(s.types)
			s.types = append(s.types, t)
			pred = ""
		case "H":
			if len(f) != 2 {
				return nil, fmt.Errorf("line %d: a static predicate's record with %d fields", i+1, len(f))
			}
			pred = f[1]
			s.rows[pred] = nil
		case "h":
			if pred == "" {
				return nil, fmt.Errorf("line %d: a row with no static predicate before it", i+1)
			}
			s.rows[pred] = append(s.rows[pred], Term{Pred: pred, Args: slices.Clone(f[1:])})
		default:
			pred = ""
		}
	}
	if format == "" {
		return nil, fmt.Errorf("no rule wire: it is empty")
	}
	return s, nil
}

// ReadStaticsDir reads an artifact directory's rules.wire. A program carried as its events has its statics folded
// into them: it is refused, with the reason.
func ReadStaticsDir(dir string) (*Statics, error) {
	b, err := os.ReadFile(filepath.Join(dir, "rules.wire"))
	if os.IsNotExist(err) {
		return nil, fmt.Errorf("%s is carried as its events (no rules.wire): its statics are folded into them", dir)
	}
	if err != nil {
		return nil, err
	}
	return ReadStatics(b)
}

// Type is a type of the tree.
func (s *Statics) Type(name string) (TypeRow, bool) {
	i, ok := s.byName[name]
	if !ok {
		return TypeRow{}, false
	}
	return s.types[i], true
}

// Members are a type's own members, then each type's under it, depth first in declaration order (a type's members
// are its subtypes' too, spec 21 §2). nil: no such type.
func (s *Statics) Members(name string) []string {
	if _, ok := s.byName[name]; !ok {
		return nil
	}
	var out []string
	var walk func(string, int)
	walk = func(n string, depth int) {
		if depth > len(s.types) {
			return
		}
		out = append(out, s.types[s.byName[n]].Own...)
		for _, t := range s.types {
			if t.Parent == n {
				walk(t.Name, depth+1)
			}
		}
	}
	walk(name, 0)
	return out
}

// Rows are a static predicate's rows as written: a cell `*t` (each run-time member of t) or `=i` (the member at
// position i) is kept as such. nil: no rule reads the predicate, so the wire states none of it.
func (s *Statics) Rows(pred string) []Term { return s.rows[pred] }

// Holds reports whether a ground atom is a row of its predicate, written with constants only.
func (s *Statics) Holds(t Term) bool {
	return slices.ContainsFunc(s.rows[t.Pred], func(r Term) bool { return slices.Equal(r.Args, t.Args) })
}
