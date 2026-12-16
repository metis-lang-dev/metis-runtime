package metishome

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/metis-lang-dev/metis-runtime/pkg/dagent"
)

// ErrDirectorBusy: the director is routing: ask again at a later beat. ErrDirectorFailed: it did not answer (never a
// "no", never silence); after a failed clean-up every later question fails too, until the composition is loaded again.
var (
	ErrDirectorBusy   = dagent.ErrDirectorBusy
	ErrDirectorFailed = dagent.ErrDirectorFailed
)

// Question asks the composition's own director one question of the rules it includes beside its routing, as one beat
// (dagent Tick.Question). owns: the asker's atoms, the only ones it puts in, reads or takes away; keep: those of them
// that are the rules' memory, unless the director's keeps.yaml declares it (keeps.go). → what they concluded, already
// taken away again.
func (s *Service) Question(owns, keep func(atom string) bool, atoms ...string) ([]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.question(owns, keep, atoms...)
}

// question: Question, under s.mu (a DirectorGate's Asker).
func (s *Service) question(owns, keep func(atom string) bool, atoms ...string) ([]string, error) {
	if s.tick == nil {
		return nil, ErrDirectorFailed
	}
	return s.tick.Question(atoms, dagent.Asked{Owns: owns, Keep: s.keepOf(keep), Seed: s.seed()})
}

// seed: the next question's seed (0: none).
func (s *Service) seed() uint64 {
	if s.o.QuestionSeed == nil {
		return 0
	}
	return s.o.QuestionSeed()
}

// questionFired: question, the rules it fired told to fired (a FiredAttacher's FiredAsker).
func (s *Service) questionFired(owns, keep func(atom string) bool, fired func([]dagent.TraceRow), atoms ...string) ([]string, error) {
	if s.tick == nil {
		return nil, ErrDirectorFailed
	}
	return s.tick.Question(atoms, dagent.Asked{Owns: owns, Keep: s.keepOf(keep), Fired: fired, Seed: s.seed()})
}

// sentence: the running director's sentence of a rule, by its name or a ground name ("" none).
func (s *Service) sentence(rule string) string {
	if s.tick == nil || s.tick.Dir == nil {
		return ""
	}
	return s.tick.D.Agents[s.tick.Dir.Name].Sentence(rule)
}

// directorRules are the running director's ground rules, by name.
// Pruner: a gate that takes the classes the director's image dropped (metis-lang spec 21 §11, its sidecar's "pruned"):
// they are not hers in this home, and no request is judged as a class above one. Open gives them before any call.
type Pruner interface {
	Prune(classes []string)
}

// directorPruned: the classes the director's image dropped, from its bundle's sidecar (none when it lists none).
func (s *Service) directorPruned() ([]string, error) {
	if s.tick == nil || s.tick.Dir == nil {
		return nil, nil
	}
	a := s.tick.D.Agents[s.tick.Dir.Name]
	if a == nil || a.D.Bundle == "" {
		return nil, nil
	}
	raw, err := os.ReadFile(filepath.Join(a.D.Bundle, "sidecar.json"))
	if os.IsNotExist(err) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var sc struct {
		Pruned []string `json:"pruned"`
	}
	if err := json.Unmarshal(raw, &sc); err != nil {
		return nil, fmt.Errorf("the director's sidecar: %w", err)
	}
	return sc.Pruned, nil
}

// DirectorImage is what GateOf is given of the composition's director: its ground rules' names, and its image's
// folder (its sidecar: the predicates it declares, the classes it pruned).
type DirectorImage struct {
	Rules []string
	Dir   string
}

// directorDir: the director's image folder ("" none).
func (s *Service) directorDir() string {
	if s.tick == nil || s.tick.Dir == nil {
		return ""
	}
	if a := s.tick.D.Agents[s.tick.Dir.Name]; a != nil {
		return a.D.Bundle
	}
	return ""
}

func (s *Service) directorRules() ([]string, error) {
	if s.tick == nil || s.tick.Dir == nil {
		return nil, fmt.Errorf("the home has no director (it is not a composition)")
	}
	a := s.tick.D.Agents[s.tick.Dir.Name]
	if a == nil {
		return nil, fmt.Errorf("the director %s has no ground rules", s.tick.Dir.Name)
	}
	var names []string
	if !a.Sh.P.Matched() {
		names = a.Sh.P.Names()
	} else { // worked out from its rules: nothing of it is kept
		rules, err := a.Sh.P.Rules()
		if err != nil {
			return nil, err
		}
		for _, r := range rules {
			ns, err := a.Sh.P.Instances(r.Name, nil, 0)
			if err != nil {
				return nil, err
			}
			names = append(names, ns...)
		}
	}
	if len(names) == 0 {
		return nil, fmt.Errorf("the director %s has no ground rules", s.tick.Dir.Name)
	}
	return names, nil
}

// Hold runs f with the home held, as a request of its own is: no beat and no other request runs meanwhile. A
// DirectorGate's Asker may be used only in a beat, in a request, or here (a plugin's request that is not the
// composition's). f must not call the Service, and must not wait for anything.
func (s *Service) Hold(f func()) {
	s.mu.Lock()
	defer s.mu.Unlock()
	f()
}

// DirectorHolds are the atoms the composition's director holds now (each once, sorted): what its rules have concluded
// and been told, for a reader that changes nothing (the planner's world: pkg/plan Ask keeps those its sandbox knows).
// nil: no director.
// DirectorTerms are the director's holds as terms (dagent.ParseTerm), with its preds as its image declares them
// (each one's argument types and marks): read an atom by its declared types, never by its own parse.
func (s *Service) DirectorTerms() ([]dagent.Term, map[string]dagent.Pred) {
	var out []dagent.Term
	for _, a := range s.DirectorHolds() {
		if t, ok := dagent.ParseTerm(a); ok {
			out = append(out, t)
		}
	}
	return out, s.DirectorPreds()
}

// DirectorStatics is the director's static part as its image states it (dagent.Statics: its type tree, and the rows
// of each static predicate its rules read), read from its rules.wire. An error: no director loaded, or one carried as
// its events.
func (s *Service) DirectorStatics() (*dagent.Statics, error) {
	s.mu.Lock()
	var dir string
	if s.tick != nil && s.tick.Dir != nil {
		if a := s.tick.D.Agents[s.tick.Dir.Name]; a != nil && a.P != nil {
			dir = a.P.Dir
		}
	}
	s.mu.Unlock()
	if dir == "" {
		return nil, fmt.Errorf("no director loaded")
	}
	return dagent.ReadStaticsDir(dir)
}

// DirectorPreds are the director's preds as its image declares them (nil: no director loaded).
func (s *Service) DirectorPreds() map[string]dagent.Pred {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tick == nil || s.tick.Dir == nil {
		return nil
	}
	return s.tick.D.Agents[s.tick.Dir.Name].Preds()
}

func (s *Service) DirectorHolds() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.tick == nil || s.tick.Dir == nil {
		return nil
	}
	a := s.tick.D.Agents[s.tick.Dir.Name]
	if a == nil {
		return nil
	}
	var out []string
	for atom, n := range a.Sh.Counts.Map() {
		if n > 0 {
			out = append(out, atom)
		}
	}
	sort.Strings(out)
	return out
}
