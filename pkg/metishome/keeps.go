package metishome

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/metis-lang-dev/metis-runtime/internal/rt"
	"github.com/metis-lang-dev/metis-runtime/pkg/dagent"
	"gopkg.in/yaml.v3"
)

// What a question to the composition's director keeps is its host's contract, not the language's and not the unit's
// meaning (rules-run-on, step 1): a host binding file beside the director's domain.yaml, read at load as choices.yaml
// is, and not in the image.
//
//	domains/<director>/keeps.yaml:  keeps: [going]
//
// Each name is a predicate of the director's program, and its gate's (where the gate says what it owns). Without the
// file a question keeps what its asker says (ontolink: going). It is read only when its host says so (Options.Keeps):
// a file present on disk is not by itself a switch. The file is transitional: the end state is a director
// that keeps all it owns, where its rules take away what should go.
type keepsSpec struct {
	Keeps []string `yaml:"keeps"`
}

// Owner is a DirectorGate that says which atoms are its (ontolink's Gate): a declared kept predicate must be one.
type Owner interface {
	Owns(atom string) bool
}

// readKeeps reads the director's keeps.yaml, if there is one (under Open, before any question).
func (s *Service) readKeeps(director string) error {
	path := filepath.Join(s.o.Root, "domains", director, "keeps.yaml")
	data, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	var spec keepsSpec
	d := yaml.NewDecoder(bytes.NewReader(data))
	d.KnownFields(true)
	if err := d.Decode(&spec); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	if len(spec.Keeps) == 0 {
		return fmt.Errorf("%s: keeps names no predicate (leave the file out to keep what the asker says)", path)
	}
	preds := map[string]bool{}
	a := s.tick.D.Agents[s.tick.Dir.Name]
	if a == nil {
		return fmt.Errorf("%s: the director %s runs no program", path, director)
	}
	cs, err := a.Sh.P.Counts()
	if err != nil {
		return err
	}
	for _, c := range cs {
		n, _, _ := strings.Cut(c.Atom, "(")
		preds[n] = true
	}
	rules, err := a.Sh.P.Rules()
	if err != nil {
		return err
	}
	for _, r := range rules { // what its rules take and make, as written
		for _, atom := range append(slices.Clone(r.Consume), r.Produce...) {
			preds[rt.Pred(atom)] = true
		}
	}
	for _, d := range a.Sh.P.Defs() { // ... or as grounded
		for _, c := range append(slices.Clone(d.Consume), d.Produce...) {
			n, _, _ := strings.Cut(c.Atom, "(")
			preds[n] = true
		}
	}
	for _, n := range spec.Keeps {
		if !preds[n] {
			return fmt.Errorf("%s: %s is no predicate of the director's program", path, n)
		}
	}
	s.keeps = slices.Sorted(slices.Values(slices.Compact(slices.Sorted(slices.Values(spec.Keeps)))))
	return nil
}

// checkKeeps: each declared predicate is one the gate owns (Open, once the gate is made).
func (s *Service) checkKeeps(g DirectorGate) error {
	o, ok := g.(Owner)
	if s.keeps == nil || !ok {
		return nil
	}
	for _, n := range s.keeps {
		if !o.Owns(n + "(") {
			return fmt.Errorf("keeps.yaml: %s is no predicate its gate owns", n)
		}
	}
	return nil
}

// kept: the declared memory (nil: none declared, the asker's).
func (s *Service) kept(atom string) bool {
	n, _, _ := strings.Cut(atom, "(")
	_, found := slices.BinarySearch(s.keeps, n)
	return found
}

// keepOf: what a question keeps: the declaration's, or else the asker's.
func (s *Service) keepOf(keep func(string) bool) func(string) bool {
	if s.keeps != nil {
		return s.kept
	}
	return keep
}

// DirectorKeeps are the declared kept predicates (nil: none declared, a question keeps what its asker says).
func (s *Service) DirectorKeeps() []string { return slices.Clone(s.keeps) }

// keptKey: what a kept state belongs to: the image (its hash) and what is kept (the declaration's digest, or "asker"
// for none). A kept state of another is refused.
func (s *Service) keptKey() string {
	d := "asker"
	if s.keeps != nil {
		h := sha256.Sum256([]byte(strings.Join(s.keeps, "\n")))
		d = hex.EncodeToString(h[:6])
	}
	return s.tick.C.Hash + "/" + d
}

// DirectorKept is the director's memory now, for its host to write beside its own state (owns: the asker's atoms;
// keep: what the asker keeps, used where nothing is declared), and the key it is restored under. No director: an error.
func (s *Service) DirectorKept(owns, keep func(atom string) bool) (map[string]int, string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.HeldDirectorKept(owns, keep)
}

// HeldDirectorKept is DirectorKept where the home is held already: in a question (a DirectorGate's Asker's caller), a
// request or Hold, as a DirectorGate's Asker is used.
func (s *Service) HeldDirectorKept(owns, keep func(atom string) bool) (map[string]int, string, error) {
	if s.tick == nil || s.tick.Dir == nil {
		return nil, "", fmt.Errorf("the home has no director (it is not a composition)")
	}
	return s.tick.Kept(dagent.Asked{Owns: owns, Keep: s.keepOf(keep)}), s.keptKey(), nil
}

// DirectorRestore puts a memory written by DirectorKept back, before the director is asked anything. Another key is
// refused (another image, or another declaration): the director then starts empty, as without it. An error of the
// restore itself leaves the director failed, as a question's put back that failed does.
func (s *Service) DirectorRestore(kept map[string]int, key string, owns, keep func(atom string) bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tick == nil || s.tick.Dir == nil {
		return fmt.Errorf("the home has no director (it is not a composition)")
	}
	if want := s.keptKey(); key != want {
		return fmt.Errorf("%w: written under %s, this is %s", ErrKeptRefused, key, want)
	}
	return s.tick.Restore(kept, dagent.Asked{Owns: owns, Keep: s.keepOf(keep)})
}

// DirectorAnew builds the director again from its image, its memory empty: for a host whose kept memory could not be
// put back (a restore, or questions asked again, that failed), before anything beat. Its host then starts as for a
// refused key.
func (s *Service) DirectorAnew() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tick == nil || s.tick.Dir == nil {
		return fmt.Errorf("the home has no director (it is not a composition)")
	}
	return s.proc.DirectorAnew(s.tick, s.o.Seed, "live")
}

// ErrKeptRefused: a kept state of another image or another declaration.
var ErrKeptRefused = errors.New("the director's kept state is another's")
