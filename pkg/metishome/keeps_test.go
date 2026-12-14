package metishome

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func declaring(keeps string) func(root string) {
	return func(root string) {
		if err := os.WriteFile(filepath.Join(root, "domains", "director", "keeps.yaml"), []byte(keeps), 0o644); err != nil {
			panic(err)
		}
	}
}

var (
	everyAtom = func(string) bool { return true }
	noAtom    = func(string) bool { return false }
)

func holds(s *Service, atom string) bool {
	for _, x := range s.DirectorHolds() {
		if x == atom {
			return true
		}
	}
	return false
}

// What a question keeps is what its director's keeps.yaml declares: go(begin,airing), a conclusion of the owner's
// question, stays in the director across the next question, which the asker's own keep would have taken away.
// CONTROL: the same questions without the file keep nothing (the asker keeps nothing here).
func TestAQuestionKeepsWhatItsDirectorDeclares(t *testing.T) {
	for _, how := range []string{"declared", "none", "switch off"} {
		// switch off: the file is there and its host has not turned it on (Options.Keeps): as with none
		declared := how == "declared"
		var prep func(string)
		if how != "none" {
			prep = declaring("keeps: [go]\n")
		}
		s, _ := openedWith(t, Options{Composed: true, Packages: herPackages, Keeps: how != "switch off"}, "air", prep)
		if got := s.DirectorKeeps(); declared != (len(got) == 1 && got[0] == "go") {
			t.Fatalf("declared %v: DirectorKeeps %v", declared, got)
		}
		left, err := s.Question(everyAtom, noAtom, "asker(owner)", "asked(begin,airing)")
		if err != nil || !contains(left, "go(begin,airing)") {
			t.Fatalf("the owner asks to begin airing: %v, err %v", left, err)
		}
		if _, err := s.Question(everyAtom, noAtom, "asker(guest)", "asked(open,lock)"); err != nil {
			t.Fatal(err)
		}
		if got := holds(s, "go(begin,airing)"); got != declared {
			t.Errorf("declared %v: the director holds go(begin,airing) after the next question: %v", declared, got)
		}
		kept, key, err := s.DirectorKept(everyAtom, noAtom)
		if err != nil {
			t.Fatal(err)
		}
		if want := map[string]int{"go(begin,airing)": 1}; declared && !reflect.DeepEqual(kept, want) {
			t.Errorf("kept %v, want %v", kept, want)
		} else if !declared && len(kept) != 0 {
			t.Errorf("CONTROL: nothing declared and the asker keeps nothing, yet kept %v", kept)
		}
		if declared == strings.HasSuffix(key, "/asker") {
			t.Errorf("declared %v: key %s", declared, key)
		}
	}
}

// A kept memory written by DirectorKept goes back into a fresh director as it was, and the same seeded question then
// answers the same as it did on it. Another key (another image, another declaration) is refused, and so is an atom that
// is no memory of the asker's. CONTROL: the fresh director holds nothing of it before the restore.
func TestAKeptMemoryIsRestoredUnderItsKey(t *testing.T) {
	var seed uint64
	o := Options{Composed: true, Packages: herPackages, Keeps: true, QuestionSeed: func() uint64 { return seed }}
	s, _ := openedWith(t, o, "air", declaring("keeps: [go]\n"))
	if _, err := s.Question(everyAtom, noAtom, "asker(owner)", "asked(begin,airing)"); err != nil {
		t.Fatal(err)
	}
	kept, key, err := s.DirectorKept(everyAtom, noAtom)
	if err != nil || len(kept) == 0 {
		t.Fatalf("kept %v, err %v", kept, err)
	}
	seed = 7
	ask := []string{"asker(guest)", "asked(open,lock)"}
	first, err := s.Question(everyAtom, noAtom, ask...)
	if err != nil {
		t.Fatal(err)
	}
	after, _, _ := s.DirectorKept(everyAtom, noAtom)

	seed = 0
	r, _ := openedWith(t, o, "air", declaring("keeps: [go]\n"))
	if holds(r, "go(begin,airing)") {
		t.Fatal("CONTROL: a fresh director already holds go(begin,airing)")
	}
	if err := r.DirectorRestore(kept, key+"x", everyAtom, noAtom); !errors.Is(err, ErrKeptRefused) {
		t.Errorf("another key: %v, want ErrKeptRefused", err)
	}
	if err := r.DirectorRestore(map[string]int{"asker(owner)": 1}, key, everyAtom, noAtom); err == nil {
		t.Error("an atom that is no memory was restored")
	}
	for _, bad := range []string{"go(begin,airing", "go(begin,,airing)", "go()", "go(begin, airing)", " go(begin,airing)", "go(f(x))"} {
		if err := r.DirectorRestore(map[string]int{bad: 1}, key, everyAtom, noAtom); err == nil {
			t.Errorf("%q, which is no atom, was restored", bad)
		}
		if _, err := r.Question(everyAtom, noAtom, bad); err == nil {
			t.Errorf("%q, which is no atom, was put in", bad)
		}
	}
	if err := r.DirectorRestore(kept, key, everyAtom, noAtom); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := r.DirectorKept(everyAtom, noAtom); !reflect.DeepEqual(got, kept) {
		t.Fatalf("restored %v, holds %v", kept, got)
	}
	seed = 7
	again, err := r.Question(everyAtom, noAtom, ask...)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again, first) {
		t.Errorf("the same seeded question on the restored memory: %v, first %v", again, first)
	}
	if got, _, _ := r.DirectorKept(everyAtom, noAtom); !reflect.DeepEqual(got, after) {
		t.Errorf("kept after it: %v, first %v", got, after)
	}
}

type owning map[string]bool

func (o owning) Owns(atom string) bool { n, _, _ := strings.Cut(atom, "("); return o[n] }

// A declaration is checked at load: a name that is no predicate of the director's program is Open's error, and with a
// gate that says what it owns, a predicate it does not own is refused too. CONTROL: one it owns passes.
func TestAKeptDeclarationIsCheckedAtLoad(t *testing.T) {
	s, _ := openedWith(t, Options{Composed: true, Packages: herPackages}, "air", nil)
	s.o.Root = filepath.Join(t.TempDir(), "home")
	os.MkdirAll(filepath.Join(s.o.Root, "domains", "director"), 0o755)
	declaring("keeps: [no_such_predicate]\n")(s.o.Root)
	if err := s.readKeeps("director"); err == nil || !strings.Contains(err.Error(), "no predicate of the director") {
		t.Errorf("an unknown name: %v", err)
	}
	declaring("keeps: [go]\nkept: [go]\n")(s.o.Root)
	if err := s.readKeeps("director"); err == nil {
		t.Error("an unknown key was taken")
	}
	declaring("keeps: [go]\n")(s.o.Root)
	if err := s.readKeeps("director"); err != nil {
		t.Fatal(err)
	}
	if err := s.checkKeeps(struct {
		DirectorGate
		owning
	}{nil, owning{"asked": true}}); err == nil {
		t.Error("a predicate the gate does not own was taken")
	}
	if err := s.checkKeeps(struct {
		DirectorGate
		owning
	}{nil, owning{"go": true}}); err != nil {
		t.Errorf("CONTROL: one it owns: %v", err)
	}
}

// herPackages: packages of her catalog's composition (nina-live catalog/domains has no "lights" any more).
var herPackages = []string{"devices", "air", "comfort"}

// A director built anew (rules-run-on step 1, nina-controller: a replay that fails at a start must not keep her from
// starting): its memory is empty, its questions answer again, and once the home has beaten it is not built anew (its
// loop's own state would no longer be the start's). CONTROL: before it, the director holds what a question kept.
func TestADirectorIsBuiltAnew(t *testing.T) {
	o := Options{Composed: true, Packages: herPackages, Keeps: true}
	s, _ := openedWith(t, o, "air", declaring("keeps: [go]\n"))
	ask := []string{"asker(owner)", "asked(begin,airing)"}
	if _, err := s.Question(everyAtom, noAtom, ask...); err != nil {
		t.Fatal(err)
	}
	first, _, _ := s.DirectorKept(everyAtom, noAtom)
	if len(first) == 0 {
		t.Fatal("CONTROL: the question kept nothing")
	}
	if err := s.DirectorAnew(); err != nil {
		t.Fatal(err)
	}
	if got, _, _ := s.DirectorKept(everyAtom, noAtom); len(got) != 0 {
		t.Errorf("built anew, it still holds %v", got)
	}
	if _, err := s.Question(everyAtom, noAtom, ask...); err != nil {
		t.Fatalf("built anew, it does not answer: %v", err)
	}
	if got, _, _ := s.DirectorKept(everyAtom, noAtom); !reflect.DeepEqual(got, first) {
		t.Errorf("built anew, the same question keeps %v, first %v", got, first)
	}
	s.Beat()
	if err := s.DirectorAnew(); err == nil {
		t.Error("built anew after the home beat")
	}
}
