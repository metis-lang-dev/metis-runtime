package metishome

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"

	"github.com/metis-lang-dev/metis-runtime/pkg/dagent"
)

// radioHost plays what it is told; reader reads conclusions, plain the rule's name.
type radioHost struct {
	pend   []string
	events []string
}

func (h *radioHost) Tick(map[string]int) []string { p := h.pend; h.pend = nil; return p }
func (h *radioHost) OnEvent(name string, args []string, _ map[string]any) {
	h.events = append(h.events, name)
}

type readerHost struct {
	radioHost
	effects [][]string
}

func (h *readerHost) OnConcluded(name string, effects []string, _ map[string]any) {
	e := slices.Clone(effects)
	slices.Sort(e)
	h.events, h.effects = append(h.events, name), append(h.effects, e)
}

// A constant a rule concludes (why this station: liked) reaches a host that reads conclusions, with the event's own
// binding beside it, whether its package has a card (its host takes payloads) or none; no host needs the rule's name for it. CONTROL: a host without the face gets the event as before.
func TestAConstantInAConclusionReachesTheHost(t *testing.T) {
	t.Run("no card", func(t *testing.T) { concluded(t, "") })
	t.Run("a card", func(t *testing.T) {
		concluded(t, "persona: \"a radio\"\nverbs: [{verb: PLAY, meaning: play}]\nslots: {genre: string}\nexamples: [[\"jazz\", {\"intent\":\"PLAY\",\"genre\":\"jazz\"}]]\n"+
			"map: [{verb: PLAY, atom: \"want({genre:offer})\", act: music}]\noutcomes: {ok: done}\nhandles: {offer: {jazz: {description: [jazz]}, rock: {description: [rock]}}}\n")
	})
}

func concluded(t *testing.T, card string) {
	t.Helper()
	metisc := os.Getenv("METISC")
	if metisc == "" {
		t.Skip("set METISC to the compiler")
	}
	root := t.TempDir()
	for name, content := range map[string]string{
		"composition.yaml":  "name: radiofixture\ncapacity: capacity.llp\ndirect: boss\nspecialists: [radio]\n",
		"capacity.llp":      "catalog radio_capacity 1.\ntype domain {radio}.\n",
		"boss/domain.yaml":  "program: boss.llp\n",
		"boss/boss.llp":     "catalog radio_boss 1.\nlayers (dyn).\nstages (act).\ninclude \"../capacity.llp\".\nbwd specialist(domain).\nspecialist(radio).\n",
		"radio/domain.yaml": "program: radio.llp\nhost: test.host:radio\n",
		"radio/radio.llp": `catalog radio_card 1.
layers (dyn).
stages (serve).
include "../capacity.llp".
type offer {jazz rock}.
type why {asked liked}.
namespace radio produce (dyn).
pred want(offer) : radio.
pred favourite(offer) : radio.
pred something : radio.
pred engage(offer, why) : radio.
pred ok : radio.
stage serve {
  %% I put on {O}.
  play [dyn] : want(O) -o engage(O, asked) * ok.
  %% Something you like: {O}.
  like [dyn] : something * $favourite(O) -o engage(O, liked).
}
`} {
		path := filepath.Join(root, "domains", name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if card != "" {
		if err := os.WriteFile(filepath.Join(root, "domains", "radio", "intent.yaml"), []byte(card), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command(metisc, "build", ".")
	cmd.Dir = filepath.Join(root, "domains")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fixture: %v\n%s", err, out)
	}
	serve := func(h Host, pend *[]string) {
		s, err := Open(Options{Root: root, Metisc: metisc, Composed: true, Packages: []string{"radio"}, Session: "fixture", Records: "off",
			Hosts: map[string]HostSpec{"radio": {New: func() Host { return h }, Outcomes: []string{"ok"}}}})
		if err != nil {
			t.Fatal(err)
		}
		defer s.srv.(*dagent.Domains).Close()
		for _, lines := range [][]string{{"+favourite(jazz)", "+something"}, {"+want(rock)"}} {
			*pend = lines
			s.Beat()
			s.Beat()
		}
	}
	names := []string{"like[O=jazz]", "play[O=rock]"}
	r := &readerHost{}
	serve(r, &r.pend)
	if !slices.Equal(r.events, names) {
		t.Fatalf("events %q, want %q", r.events, names)
	}
	for i, want := range []string{"engage(jazz,liked)", "engage(rock,asked)"} {
		if !slices.Contains(r.effects[i], want) {
			t.Errorf("%s concluded %q, want %s among them", names[i], r.effects[i], want)
		}
	}
	p := &radioHost{}
	serve(p, &p.pend)
	if !slices.Equal(p.events, names) {
		t.Fatalf("CONTROL: events %q, want %q", p.events, names)
	}
}
