package ontolink

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/metis-lang-dev/metis-runtime/internal/rt"
	"github.com/metis-lang-dev/metis-runtime/pkg/portlink"
)

// ONTOLINK_NARRATIVES names a nina-narratives checkout with ontology/, devices/ and plugins/kitchen; METISC the
// compiler. The home's image is built from a copy: its director is the one that includes the ontology.
type rig struct {
	*Link
	t        *testing.T
	src      string
	dir      *portlink.Member
	kitchen  *portlink.Member
	step     string
	laid     bool
	carried  []Proposal
	said     []Said
	readings []string // the world's, for every question
	family   []string // the world's family going_on | still in its home (nina-narratives influence), for every question
}

var built struct {
	sync.Once
	src, home, kitchen string
	err                string
}

func images(t *testing.T) (src, home, kitchen string) {
	n, metisc := os.Getenv("ONTOLINK_NARRATIVES"), os.Getenv("METISC")
	if n == "" || metisc == "" {
		t.Skip("ONTOLINK_NARRATIVES (a nina-narratives checkout with ontology/) and METISC are not set")
	}
	built.Do(func() {
		tmp, _ := os.MkdirTemp("", "ontolink")
		for _, d := range []string{"devices", "ontology", "plugins"} {
			if out, err := exec.Command("cp", "-rL", filepath.Join(n, d), filepath.Join(tmp, d)).CombinedOutput(); err != nil {
				built.err = string(out)
				return
			}
		}
		build := func(dir string, args ...string) string {
			c := exec.Command(metisc, args...)
			c.Dir, c.Env = dir, append(os.Environ(), "METIS_HOME="+tmp)
			out, _ := c.CombinedOutput()
			m := regexp.MustCompile(`(?m)^wrote (\S+)`).FindSubmatch(out)
			if m == nil {
				built.err = dir + ": no image:\n" + string(out)
				return ""
			}
			var members string
			filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
				if err == nil && fi.IsDir() && fi.Name() == "members" && filepath.Base(filepath.Dir(p)) == string(m[1]) {
					members = p
				}
				return nil
			})
			return members
		}
		built.src = tmp
		built.home = build(filepath.Join(tmp, "devices"), "build", ".")
		built.kitchen = build(filepath.Join(tmp, "plugins"), "--link", "kitchen")
	})
	if built.err != "" {
		t.Fatal(built.err)
	}
	return built.src, built.home, built.kitchen
}

func open(t *testing.T, name, members string) *portlink.Member {
	t.Helper()
	m, err := portlink.Open(name, filepath.Join(members, name))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	weights, err := m.P.Ports("weight")
	if err != nil {
		t.Fatal(err)
	}
	for _, port := range weights { // a choice of hers (the remedy offered): no way likelier here
		if err := m.P.BindWeight(port, func([]string, rt.Counts) float64 { return 1 }); err != nil {
			t.Fatal(err)
		}
	}
	return m
}

// ruleNames: the names of the director's events that the tables are read from, as metishome's GateOf gives them.
func (r *rig) ruleNames() (out []string) {
	for e := range r.dir.P.Every(ofOntology) {
		out = append(out, e.Name)
	}
	return out
}

func newRig(t *testing.T) *rig {
	t.Helper()
	src, home, kitchen := images(t)
	r := &rig{t: t, src: src, dir: open(t, "director", home), kitchen: open(t, "kitchen", kitchen), laid: true, step: "work"}
	tb, err := ReadTables(r.dir, filepath.Join(src, "ontology"))
	if err != nil {
		t.Fatal(err)
	}
	r.Link = &Link{D: MemberDirector{r.dir}, T: tb, Plugins: map[string]*Plugin{}}
	// the rig's home has a window opener, an air conditioner, a heater and a dehumidifier, none of them on: each class
	// a device keeps there is still (nina-narratives activity: kept; her own begin of one waits for it)
	r.family = []string{"still(airing,here)", "still(cooling,here)", "still(heating,here)", "still(dehumidifying,here)"}
	r.World = func(Frame) []string { return append(slices.Clone(r.readings), r.family...) }
	r.Carry = func(p Proposal) { r.carried = append(r.carried, p) }
	r.Say = func(s Said) { r.said = append(r.said, s) }
	b, why, err := ReadDomain(tb, "kitchen", filepath.Join(src, "plugins", "kitchen"))
	if err != nil || len(why) > 0 {
		t.Fatalf("the kitchen's port: %v %v", err, why)
	}
	r.Plugins["kitchen"] = &Plugin{Bridge: b, M: r.kitchen, Report: func(string) Frame { return Frame{"minutes": "20"} },
		Readings: func(verb string, f Frame) []string {
			out := []string{"step_is(" + r.step + ")"}
			if verb != "COOK" {
				return out
			}
			if r.laid {
				return append(out, "laid_out", "supplies")
			}
			return append(out, "lacking_some")
		}}
	skills, why, err := ReadDomains(tb, filepath.Join(src, "devices"))
	if err != nil || len(why) > 0 {
		t.Fatalf("her skills: %v %v", err, why)
	}
	for name, b := range skills {
		r.Plugins[name] = &Plugin{Bridge: b}
	}
	return r
}

func (r *rig) phase() string {
	st, _ := r.kitchen.Counts()
	for _, p := range []string{"potential", "under_way", "waiting", "paused"} { // the kitchen's phase(P)
		if st["phase("+p+")"] > 0 {
			return p
		}
	}
	return "?"
}

func (r *rig) going(class string) int { st, _ := r.dir.Counts(); return st["going("+class+")"] }

func (r *rig) person(role, plugin, verb string) Outcome {
	r.t.Helper()
	o, err := r.Person(role, plugin, verb, Frame{})
	if err != nil {
		r.t.Fatal(err)
	}
	return o
}

func (r *rig) control(what string, ok bool) {
	r.t.Helper()
	if !ok {
		r.t.Fatalf("CONTROL failed, the test says nothing: %s", what)
	}
}

func (r *rig) proposed(deed, class string) *Proposal {
	for i := range r.carried {
		if r.carried[i].Ticket.Deed == deed && r.carried[i].Ticket.Class == class {
			return &r.carried[i]
		}
	}
	return nil
}

// ── the tables and the bridges come from the image ──

func TestTheTablesAreTheImages(t *testing.T) {
	r := newRig(t)
	for _, c := range []struct {
		dk                  [2]string
		applies, mild, last bool
	}{{[2]string{"begin", "cooking"}, true, false, true}, {[2]string{"pause", "cooking"}, true, true, false}, {[2]string{"open", "door"}, true, false, true},
		{[2]string{"open", "window"}, true, true, false}, {[2]string{"begin", "rain"}, false, false, false}, {[2]string{"begin", "bathing"}, true, false, false}} {
		if r.T.Applying[c.dk] != c.applies || r.T.Mild[c.dk] != c.mild || r.T.Lasting[c.dk] != c.last {
			t.Errorf("%v: applies %v mild %v lasting %v", c.dk, r.T.Applying[c.dk], r.T.Mild[c.dk], r.T.Lasting[c.dk])
		}
	}
	if !r.T.Allowed[[3]string{"guest", "raise", "music"}] || r.T.Allowed[[3]string{"guest", "remove", "entry"}] {
		t.Errorf("a guest's deeds: %v %v", r.T.Allowed[[3]string{"guest", "raise", "music"}], r.T.Allowed[[3]string{"guest", "remove", "entry"}])
	}
	if !r.T.Binds["broad"] || !r.T.Hints["related"] || !r.T.within("cooking", "procedure") || r.T.within("door", "opening") {
		t.Errorf("matches and the tree: %v %v", r.T.Binds, r.T.Hints)
	}
	// her units' preds, wherever a unit stands (the root, or a group: behavior/pursuit, policy/security)
	if !r.T.Preds["pursuing"] || !r.T.Preds["ask_person"] {
		t.Errorf("her units' preds: pursuing %v ask_person %v", r.T.Preds["pursuing"], r.T.Preds["ask_person"])
	}
}

func TestHerSkillsAreDeedsOnClasses(t *testing.T) {
	r := newRig(t)
	for name, p := range r.Plugins {
		if p.M == nil && len(p.Bridge.Offers)+len(p.Bridge.Own) == 0 && p.Bridge.Kind != "replays" {
			t.Errorf("%s says nothing", name)
		}
	}
	// ON and OFF on a light: begin and end lighting (the card's one class, or its light's kind's deed when its verbs
	// are over kinds of device)
	o := r.Plugins["devices"].Bridge.Offers
	on, _ := o["ON"].For("ha_light", nil)
	off, _ := o["OFF"].For("ha_light", nil)
	if on.Deed != "begin" || off.Deed != "end" || on.Class != "lighting" || off.Class != "lighting" {
		t.Errorf("the devices' ON and OFF on a light: %+v %+v", on, off)
	}
	if r.Plugins["habits"].Bridge.Kind != "replays" || r.Plugins["comfort"].Bridge.Own["QUERY"].Effects != "state" {
		t.Errorf("habits %q, comfort %+v", r.Plugins["habits"].Bridge.Kind, r.Plugins["comfort"].Bridge)
	}
}

// The compiler refused all of these where the plugin was built (nina-narratives ontology/port). Here they are refused
// again, by the tables of the director that is running: it may have another ontology than the plugin was built against.
func TestAPortIsRefusedWithItsReason(t *testing.T) {
	r := newRig(t)
	dir := filepath.Join(r.src, "plugins", "kitchen")
	orig, _ := os.ReadFile(filepath.Join(dir, "port.rows"))
	defer os.WriteFile(filepath.Join(dir, "port.rows"), orig, 0o644)
	for _, c := range [][3]string{
		{"h cooking exact cooking", "h cooking exact baking", "not one of her classes"},
		{"h cooking exact cooking", "h cooking close cooking", "none of its concepts is that class"},
		{"h cook begin cooking", "h cook begin rain", "does not apply"},
		{"h cook begin cooking", "h cook begin bathing", "not marked"},
		{"h pause pause cooking\n", "", "it is no deed of hers"},
		{"h *own\nh next\n", "h *own\n", "it is no deed of hers"},
		{"h lacking coming cooking", "h lacking arriving cooking", "not an atom of her ontology"},
		{"h wait_begun begin timer", "h wait_begun begin rain", "not a deed that applies"},
		{"H measures", "H senses", "another port.llp"},
	} {
		if !strings.Contains(string(orig), c[0]) {
			t.Fatalf("CONTROL: %q is not in the port", c[0])
		}
		os.WriteFile(filepath.Join(dir, "port.rows"), []byte(strings.Replace(string(orig), c[0], c[1], 1)), 0o644)
		_, why, err := ReadDomain(r.T, "kitchen", dir)
		if err != nil || !strings.Contains(strings.Join(why, "; "), c[2]) {
			t.Errorf("%q: wanted a refusal saying %q, got %v %v", c[1], c[2], why, err)
		}
	}
}

// ── the director decides ──

func TestAMildDeedGoesAheadALastingOneIsWeighed(t *testing.T) {
	r := newRig(t)
	tk, o, err := r.Ask("owner", "kitchen", "COOK", Frame{"recipe": "pancakes"})
	if err != nil || o.Status != "admitted" || !tk.Held || tk.Proc == "" || r.Beats["kitchen"] != 0 {
		t.Fatalf("begin cooking, lasting, nothing against it: %+v %+v %v; the kitchen's beats %d", tk, o, err, r.Beats["kitchen"])
	}
	if o, err := r.Go(tk); err != nil || o.Status != "confirmed" || r.phase() != "under_way" || r.going("cooking") != 1 {
		t.Fatalf("carried out: %+v %v, %s, going %d", o, err, r.phase(), r.going("cooking"))
	}
	if tk, o, _ := r.Ask("owner", "kitchen", "PAUSE", nil); o.Status != "admitted" || tk.Held {
		t.Errorf("pause cooking, mild: %+v %+v", tk, o)
	}
}

func TestWhoMayAsk(t *testing.T) {
	r := newRig(t)
	for _, c := range []struct{ role, plugin, verb, status, reason string }{
		{"guest", "music", "LOUDER", "admitted", ""}, {"guest", "agenda", "TODO", "declined", "not_allowed"}, {"guest", "scenes", "NIGHT", "declined", "not_allowed"},
		{"owner", "scenes", "NIGHT", "admitted", ""}, {"", "music", "PLAY", "declined", "not_allowed"}, {"owner", "habits", "AGAIN", "declined", "cannot"},
		{"owner", "nobody", "X", "declined", "no_plugin"}, {"owner", "music", "DANCE", "declined", "cannot"}} {
		tk, o, err := r.Ask(c.role, c.plugin, c.verb, nil)
		if err != nil || o.Status != c.status || o.Reason != c.reason {
			t.Errorf("%+v: %+v %v", c, o, err)
		}
		r.Done(tk, Outcome{Status: "declined"})
	}
	if tk, o, _ := r.Ask("owner", "comfort", "QUERY", nil); o.Status != "admitted" || !tk.Read {
		t.Errorf("a question: %+v %+v", tk, o)
	}
	if tk, o, _ := r.Ask("owner", "kitchen", "NEXT", nil); o.Status != "admitted" || !tk.Read {
		t.Errorf("one of the kitchen's own verbs: %+v %+v", tk, o)
	}
}

// A lasting deed with something against it: a person hears why and may say yes, to that request only, and in time.
func TestADoubtedDeedWaitsForAPersonsYes(t *testing.T) {
	r := newRig(t)
	r.Plugins["laundry"] = &Plugin{Bridge: &Bridge{Plugin: "laundry", Domain: "laundry", Offers: map[string]Offer{"WASH": {Deed: "begin", Class: "washing"}}}}
	now := time.Unix(1000, 0)
	r.Now = func() time.Time { return now }
	r.readings = []string{"part(day)"}
	c, o, _ := r.Ask("owner", "laundry", "WASH", nil)
	r.control("by day nothing speaks against it", o.Status == "admitted" && c.Held)
	r.Done(c, Outcome{Status: "declined"})
	r.readings = []string{"part(night)"}
	tk, o, err := r.Ask("owner", "laundry", "WASH", nil)
	if err != nil || o.Status != "doubted" || len(o.Because) != 1 || o.Because[0] != "because(washing,noise,high)" || !tk.Doubted {
		t.Fatalf("at night: %+v %+v %v", tk, o, err)
	}
	// what the person is asked is the sentence of the rule that doubted it, bound (influence's object), not a fixed text
	if o.Said == "" || !strings.Contains(o.Said, "wash") || strings.Contains(o.Said, "{") {
		t.Errorf("the doubt's own sentence: %q", o.Said)
	}
	if err := r.Done(tk, Outcome{Status: "confirmed"}); err != nil || r.going("washing") != 0 {
		t.Errorf("a doubted request cannot be done: going %d", r.going("washing"))
	}
	if _, o, _ := r.Ask("nina", "laundry", "WASH", nil); o.Status != "declined" || o.Reason != "doubted" {
		t.Errorf("a request that is not a person's and is doubted: %+v", o)
	}
	if _, o, _ := r.Confirm(Ticket{ID: tk.ID + 50}, "owner"); o.Status != "declined" {
		t.Errorf("a yes to another request: %+v", o)
	}
	if _, o, _ := r.Confirm(tk, "service"); o.Status != "declined" {
		t.Errorf("a yes that is not a person's: %+v", o)
	}
	yes, o, _ := r.Confirm(tk, "owner")
	if o.Status != "admitted" || yes.Proc == "" {
		t.Fatalf("the owner's yes: %+v %+v", yes, o)
	}
	if _, o, _ := r.Confirm(tk, "owner"); o.Status != "declined" {
		t.Errorf("a second yes: %+v", o)
	}
	if err := r.Done(yes, Outcome{Status: "confirmed"}); err != nil || r.going("washing") != 1 {
		t.Errorf("done after the yes: %v, going %d", err, r.going("washing"))
	}
	late, _, _ := r.Ask("owner", "laundry", "WASH", nil)
	now = now.Add(3 * time.Minute)
	if _, o, _ := r.Confirm(late, "owner"); o.Status != "expired" {
		t.Errorf("a yes after three minutes: %+v", o)
	}
}

// A director that FAILS fails every act, the mild too: its own outcome, and nothing is run.
func TestADirectorThatFailsFailsEveryAct(t *testing.T) {
	r := newRig(t)
	r.dir.Close()
	for _, verb := range []string{"COOK", "PAUSE"} {
		o, err := r.Person("owner", "kitchen", verb, Frame{})
		if err != nil || o.Status != "failed" || o.Reason != "director_failed" || o.Deed == "" {
			t.Errorf("%s: %+v %v", verb, o, err)
		}
		if _, _, err := r.Ask("owner", "kitchen", verb, nil); !errors.Is(err, ErrDirectorFailed) {
			t.Errorf("%s, Ask: %v", verb, err)
		}
	}
	if r.Beats["kitchen"] != 0 {
		t.Errorf("the director failed, and the kitchen ran %d beats", r.Beats["kitchen"])
	}
}

// ── done, sent, confirmed ──

func TestSentIsNotDone(t *testing.T) {
	r := newRig(t)
	tk, o, _ := r.Ask("owner", "air", "ON", nil)
	r.control("begin airing is admitted", o.Status == "admitted")
	if err := r.Done(tk, Outcome{Status: "sent"}); err != nil || r.going("airing") != 0 {
		t.Fatalf("sent to the device: %v; she takes airing to be going on (%d) with no reading", err, r.going("airing"))
	}
	if err := r.Confirmed(tk); err != nil || r.going("airing") != 1 {
		t.Errorf("a reading confirms it: %v, going %d", err, r.going("airing"))
	}
	r.Confirmed(tk)
	r.Done(tk, Outcome{Status: "confirmed"})
	if r.going("airing") != 1 {
		t.Errorf("confirmed again and done again: going %d", r.going("airing"))
	}
	never, _, _ := r.Ask("owner", "lights", "ON", nil)
	r.Done(never, Outcome{Status: "sent"})
	r.Done(never, Outcome{Status: "expired"})
	r.Confirmed(never)
	if r.going("lighting") != 0 {
		t.Errorf("a device that never answered: going %d", r.going("lighting"))
	}
	r.Confirmed(Ticket{ID: 999})
}

func TestABeginThatIsNotDoneIsUndone(t *testing.T) {
	r := newRig(t)
	r.control("the first cooking", r.person("owner", "kitchen", "COOK").Status == "confirmed" && r.phase() == "under_way")
	if o := r.person("owner", "kitchen", "COOK"); o.Status != "declined" || o.Reason != "refused" {
		t.Fatalf("a second start: %+v", o)
	}
	stop, o, _ := r.Ask("owner", "kitchen", "STOP", nil)
	if o.Status != "admitted" || stop.Proc != "p1" {
		t.Errorf("after the refused start, the stop is for %q: %+v", stop.Proc, o)
	}
	if o, err := r.Go(stop); err != nil || o.Status != "confirmed" || r.going("cooking") != 0 || r.phase() != "potential" {
		t.Errorf("stopped: %+v %v, going %d, %s", o, err, r.going("cooking"), r.phase())
	}
}

// ── her own ideas ──

func TestAnEveningWithTheKitchen(t *testing.T) {
	r := newRig(t)
	r.laid = false
	if o := r.person("owner", "kitchen", "COOK"); o.Status != "declined" || r.proposed("add", "entry") == nil || r.going("cooking") != 0 {
		t.Fatalf("an ingredient is missing: %+v; she proposes %+v", o, r.carried)
	}
	r.laid = true
	r.control("it begins", r.person("owner", "kitchen", "COOK").Status == "confirmed" && r.going("cooking") == 1)
	r.control("a step", r.person("owner", "kitchen", "NEXT").Status == "confirmed")
	r.step = "wait"
	r.control("a step that waits", r.person("owner", "kitchen", "NEXT").Status == "confirmed" && r.phase() == "waiting")
	timer := r.proposed("begin", "timer")
	if timer == nil || timer.Ticket.Plugin != "timers" || timer.Frame["for"] != "p2" || timer.Frame["wait"] != "w1" || timer.Frame["minutes"] != "20" {
		t.Fatalf("she proposes a timer for this wait: %+v", r.carried)
	}
	r.Done(timer.Ticket, Outcome{Status: "confirmed"})
	// everybody leaves: she proposes to pause, the kitchen refuses (it waits), and a person is alerted
	r.readings = []string{"at(cooking,here)"}
	if _, err := r.Tell(Frame{}, "became(presence,here,low)"); err != nil {
		t.Fatal(err)
	}
	alerted := false
	for _, s := range r.said {
		alerted = alerted || s.Kind == "alert"
	}
	if !alerted || r.phase() != "waiting" {
		t.Errorf("unattended: alerted %v, the kitchen %s", alerted, r.phase())
	}
	// it gets hot from the cooking: cooling has nobody
	r.readings = []string{"at(cooking,here)"}
	n := len(r.carried)
	out, _ := r.Tell(Frame{}, "became(temperature,here,high)")
	if !has(out, "propose(begin,cooling)") || len(r.carried) != n || len(r.Notes) != 0 {
		t.Errorf("hot, from the cooking: %v; carried %d more; notes %d", out, len(r.carried)-n, len(r.Notes))
	}
	r.readings = nil
	if err := r.WaitOver("p2", "w1"); err != nil || r.phase() != "under_way" {
		t.Fatalf("the wait is over: %v, %s", err, r.phase())
	}
	r.step = "last"
	if o := r.person("owner", "kitchen", "NEXT"); o.Status != "confirmed" || r.phase() != "potential" || r.going("cooking") != 0 {
		t.Errorf("the last step: %+v, %s, she takes cooking to be going on %d", o, r.phase(), r.going("cooking"))
	}
	t.Logf("beats: %v; crossings journaled: %d", r.Beats, len(r.Journal))
}

// A wait's identity is the host's: a ring for a wait that is over, or for another cooking, tells her nothing.
func TestARingForAWaitThatIsOverTellsNothing(t *testing.T) {
	r := newRig(t)
	r.person("owner", "kitchen", "COOK")
	r.step = "wait"
	r.person("owner", "kitchen", "NEXT")
	r.control("it waits", r.phase() == "waiting")
	r.control("a person goes on before the timer", r.person("owner", "kitchen", "RESUME").Status == "confirmed" && r.phase() == "under_way")
	beats := r.Beats["director"]
	if err := r.WaitOver("p1", "w1"); err != nil || r.Beats["director"] != beats {
		t.Errorf("the first wait's ring reached the director: %v", err)
	}
	r.person("owner", "kitchen", "NEXT")
	r.control("the second wait", r.phase() == "waiting")
	r.WaitOver("p1", "w1")
	if r.phase() != "waiting" {
		t.Errorf("the first wait's ring ended the second wait: %s", r.phase())
	}
	r.control("stopped", r.person("owner", "kitchen", "STOP").Status == "confirmed")
	r.step = "work"
	r.person("owner", "kitchen", "COOK")
	r.WaitOver("p1", "w2")
	r.WaitOver("p2", "w2")
	if r.phase() != "under_way" || r.Beats["director"] == 0 {
		t.Errorf("an old ring touched the next cooking: %s", r.phase())
	}
}

func TestHerProposalForASkillGoesToItsHost(t *testing.T) {
	r := newRig(t)
	r.readings = []string{"at(cooking,here)"}
	if _, err := r.Tell(Frame{"room": "kitchen"}, "became(freshness,here,low)"); err != nil {
		t.Fatal(err)
	}
	p := r.proposed("begin", "airing")
	if p == nil || p.Ticket.Plugin != "air" || p.Ticket.Role != "nina" || p.Frame["room"] != "kitchen" {
		t.Fatalf("she proposes airing to the air skill: %+v", r.carried)
	}
	r.Done(p.Ticket, Outcome{Status: "sent"})
	if r.going("airing") != 0 {
		t.Errorf("sent is not going on")
	}
	r.Confirmed(p.Ticket)
	if r.going("airing") != 1 {
		t.Errorf("confirmed: going %d", r.going("airing"))
	}
	// a door, and nobody here to open it: said, not done, whether it is hers to do or only to suggest
	r.readings = nil
	n := len(r.carried)
	r.Tell(nil, "idea(open,door)")
	if len(r.carried) != n || len(r.said) == 0 || r.said[len(r.said)-1].Deed != "open" {
		t.Errorf("her idea to open a door: carried %d more, said %+v", len(r.carried)-n, r.said)
	}
}

// Considered, an edge's conclusions are returned and her own proposals are her host's to say: none is carried out,
// each is journaled as such; told late (the director busy), they go to Considered. CONTROL: Tell carries the same
// proposal out.
func TestAnEdgeConsideredCarriesNothingOut(t *testing.T) {
	r := newRig(t)
	r.readings = []string{"at(cooking,here)"}
	out, err := r.Consider(Frame{"room": "kitchen"}, "became(freshness,here,low)")
	if err != nil || !has(out, "propose(begin,airing)") {
		t.Fatalf("considered: %v %v", out, err)
	}
	if len(r.carried) != 0 || r.going("airing") != 0 {
		t.Fatalf("carried out: %+v", r.carried)
	}
	said := false
	for _, c := range r.Journal {
		said = said || c.To == "host" && c.What == "not carried out: its host says it: propose(begin,airing)"
		if c.To == "air" || strings.HasPrefix(c.What, "her own") {
			t.Errorf("a crossing of her own: %+v", c)
		}
	}
	if !said {
		t.Errorf("not journaled as her host's: %+v", r.Journal)
	}
	// told late: the director busy, it is owed; at the next flush what it concluded goes to Considered, not carried
	d := &busyDirector{Director: r.D, n: 1}
	r.D = d
	var late []string
	r.Considered = func(_ Frame, _ string, out []string) { late = out }
	if out, err := r.Consider(Frame{"room": "kitchen"}, "became(freshness,here,low)"); err != nil || out != nil || r.Owed() != 1 {
		t.Fatalf("busy: %v %v, owed %d", out, err, r.Owed())
	}
	if err := r.Flush(); err != nil || !has(late, "propose(begin,airing)") || len(r.carried) != 0 {
		t.Fatalf("told late: %v %v, carried %+v", late, err, r.carried)
	}
	// CONTROL: told, the same edge's proposal is carried out
	if _, err := r.Tell(Frame{"room": "kitchen"}, "became(freshness,here,low)"); err != nil || r.proposed("begin", "airing") == nil {
		t.Errorf("CONTROL: Tell carried nothing out: %v %+v", err, r.carried)
	}
}

// What nothing explains is the model's; its proposal is her idea, and the director decides what becomes of it. A
// person is not made to wait for the model.
// The model's turn is for a level nothing there pushes back (nina-narratives remedy's reading alone, nina-controller
// 2026-12-16): when the stale air is noticed this bedroom's airing is not there to offer, so it is the model's to think
// about; its idea is carried once the airing is there again.
func TestTheModelsTurn(t *testing.T) {
	r := newRig(t)
	family := r.family
	r.family = slices.DeleteFunc(slices.Clone(r.family), func(a string) bool { return a == "still(airing,here)" })
	r.Tell(Frame{"room": "bedroom"}, "became(freshness,here,low)")
	r.control("nothing explains it: a note", len(r.Notes) == 1 && r.Notes[0].Atom == "why(freshness,low)" && len(r.carried) == 0)
	r.family = family
	release, in := make(chan bool), make(chan bool, 1)
	r.Propose = func(n Note) (string, string, bool) { in <- true; <-release; return "begin", "airing", true }
	done := make(chan error)
	go func() { done <- r.NextSlot() }()
	<-in
	asked := make(chan Outcome, 1)
	go func() { _, o, _ := r.Ask("owner", "music", "PLAY", nil); asked <- o }()
	select {
	case o := <-asked:
		if o.Status != "admitted" {
			t.Errorf("meanwhile: %+v", o)
		}
	case <-time.After(700 * time.Millisecond):
		t.Errorf("a person's request waited for the model")
	}
	close(release)
	if err := <-done; err != nil || r.proposed("begin", "airing") == nil || r.proposed("begin", "airing").Frame["room"] != "bedroom" {
		t.Errorf("the model's proposal, as hers: %v %+v", err, r.carried)
	}
	r.Tell(nil, "became(freshness,here,low)")
	r.Propose = func(Note) (string, string, bool) { return "begin", "rain", true }
	n := len(r.carried)
	if err := r.NextSlot(); err != nil || len(r.carried) != n {
		t.Errorf("a proposal that makes no sense: %v, carried %d more", err, len(r.carried)-n)
	}
}

// Her own notice of a level that is off, where a function there pushes it back and nothing known explains it, is her
// advice, for a person to decide (nina-narratives remedy's reading alone): a suggestion, nothing carried, and not the
// model's turn. CONTROL: the same room with no airing in it is the model's (TestTheModelsTurn).
func TestAReadingAloneIsAdvisedNotTheModels(t *testing.T) {
	r := newRig(t)
	r.Tell(Frame{"room": "bedroom"}, "became(freshness,here,low)")
	advised := false
	for _, s := range r.said {
		advised = advised || (s.Kind == "suggest" && s.Deed == "begin" && s.Class == "airing")
	}
	if !advised || len(r.carried) != 0 || len(r.Notes) != 0 {
		t.Errorf("stale air where airing is there: said %+v, carried %+v, notes %+v", r.said, r.carried, r.Notes)
	}
	r.said, r.Notes = nil, nil
	r.family = slices.DeleteFunc(slices.Clone(r.family), func(a string) bool { return a == "still(airing,here)" })
	r.Tell(Frame{"room": "bedroom"}, "became(freshness,here,low)")
	for _, s := range r.said {
		if s.Kind == "suggest" {
			t.Errorf("CONTROL: no airing there, and still advised: %+v", r.said)
		}
	}
}

func TestConcurrentRequests(t *testing.T) {
	r := newRig(t)
	var wg sync.WaitGroup
	for i := 0; i < 24; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			switch i % 3 {
			case 0:
				if tk, o, err := r.Ask("owner", "music", "PLAY", nil); err == nil && o.Status == "admitted" {
					r.Done(tk, Outcome{Status: "confirmed"})
				}
			case 1:
				r.Tell(nil, "became(freshness,here,low)")
			default:
				r.Person("owner", "kitchen", "NEXT", Frame{})
			}
		}(i)
	}
	wg.Wait()
	if r.going("music") != 8 {
		t.Errorf("8 musics begun at once: she counts %d", r.going("music"))
	}
}

// ── a busy director ──

// busyDirector is busy for its first n questions, and keeps what reached the real one.
type busyDirector struct {
	Director
	n     int
	asked []string
	fail  string // a question with this atom fails
}

func (d *busyDirector) Question(atoms ...string) ([]string, error) {
	if d.n > 0 {
		d.n--
		return nil, ErrDirectorBusy
	}
	for _, a := range atoms {
		if d.fail != "" && a == d.fail {
			return nil, errors.New("no answer")
		}
	}
	d.asked = append(d.asked, atoms[0])
	return d.Director.Question(atoms...)
}

func TestABusyDirectorIsAskedAgainAndIsNotAFailure(t *testing.T) {
	r := newRig(t)
	d := &busyDirector{Director: r.D, n: 1}
	r.D = d
	tk, o, err := r.Ask("owner", "music", "PLAY", nil)
	if !errors.Is(err, ErrDirectorBusy) || errors.Is(err, ErrDirectorFailed) || o.Status != "busy" || tk.ID != 0 {
		t.Fatalf("busy: %+v %+v %v", tk, o, err)
	}
	if len(d.asked) != 0 {
		t.Fatalf("a busy director was asked: %v", d.asked)
	}
	if _, o, err = r.Ask("owner", "music", "PLAY", nil); err != nil || o.Status != "admitted" {
		t.Fatalf("asked again: %+v %v", o, err)
	}
}

// What happened while she was busy is not lost: it is told, before anything else is asked.
func TestWhatHappenedWhileSheWasBusyIsToldFirst(t *testing.T) {
	r := newRig(t)
	tk, o, err := r.Ask("owner", "music", "PLAY", nil)
	r.control("music may begin", err == nil && o.Status == "admitted")
	d := &busyDirector{Director: r.D, n: 2}
	r.D = d
	if err := r.Done(tk, Outcome{Status: "confirmed"}); err != nil {
		t.Fatal(err)
	}
	if r.Owed() != 1 || r.going("music") != 0 {
		t.Fatalf("owed %d, going %d: want it owed and not told", r.Owed(), r.going("music"))
	}
	if _, o, err := r.Ask("owner", "music", "STOP", nil); !errors.Is(err, ErrDirectorBusy) || o.Status != "busy" {
		t.Fatalf("asked before she was told what happened: %+v %v", o, err)
	}
	if _, o, err := r.Ask("owner", "music", "STOP", nil); err != nil || o.Status != "admitted" {
		t.Fatalf("after: %+v %v", o, err)
	}
	if len(d.asked) != 2 || d.asked[0] != "noted(begin,music)" || !strings.HasPrefix(d.asked[1], "asked(end,music") {
		t.Fatalf("the order: %v", d.asked)
	}
	if r.Owed() != 0 || r.going("music") != 1 {
		t.Fatalf("owed %d, going %d: want it told once", r.Owed(), r.going("music"))
	}
}

// One that fails is an error, and does not keep the ones behind it from being told.
func TestAFailedOneDoesNotHoldUpWhatIsOwed(t *testing.T) {
	r := newRig(t)
	a, _, _ := r.Ask("owner", "music", "PLAY", nil)
	b, o, err := r.Ask("owner", "air", "ON", nil)
	if err != nil || o.Status != "admitted" {
		t.Fatalf("CONTROL: airing may begin: %+v %v", o, err)
	}
	d := &busyDirector{Director: r.D, n: 1, fail: "noted(begin,music)"}
	r.D = d
	if e1, e2 := r.Done(a, Outcome{Status: "confirmed"}), r.Done(b, Outcome{Status: "confirmed"}); e1 != nil || e2 != nil || r.Owed() != 2 {
		t.Fatalf("owed %d, %v %v: want both", r.Owed(), e1, e2)
	}
	if err := r.Flush(); !errors.Is(err, ErrDirectorFailed) {
		t.Errorf("the failed one: %v", err)
	}
	if r.Owed() != 0 || r.going(b.Class) != 1 || r.going("music") != 0 {
		t.Errorf("owed %d, %s %d, music %d", r.Owed(), b.Class, r.going(b.Class), r.going("music"))
	}
}

// keep: what she concludes about the situation stays in her context; a warning (threatened: a disruption spoils
// a journey to come or under way) as a forecast (foreseen) does, the deeds and the bookkeeping do not.
func TestKeepThreatened(t *testing.T) {
	l := &Link{}
	l.keep([]string{"threatened(journey,disruption)", "foreseen(rain,walk)", "noted(reserve,journey)"})
	if len(l.Context) != 2 || l.Context[0] != "threatened(journey,disruption)" {
		t.Errorf("kept %v", l.Context)
	}
}

// "Set a timer" was done; "no timer needed" is a withdrawal, and the interpreter names the deed that ends it. Said
// after the deed, a withdrawal takes it back: the director says what undoes a begin (activity), and that being the
// deed named, the call is a request for it (the live gate, 2026-12-10: she left the timer, said "withdrawn", and
// it rang). CONTROLS: with nothing done, the same call changes nothing; a withdrawal naming the deed that was done
// (not what takes it back) changes nothing; a question about ending it changes nothing; her own deed is nobody's
// request to withdraw; and taken back once, it is not taken back again.
func TestAWithdrawalAfterTheDeedTakesItBack(t *testing.T) {
	r := newRig(t)
	end := Frame{"number": "1", "force": "withdrawal"}
	if _, o, _ := r.Ask("owner", "timers", "CANCEL", end); o.Status != "declined" || o.Reason != "left" {
		t.Fatalf("CONTROL: nothing was done, and a withdrawal ended a timer: %+v", o)
	}
	set, o, err := r.Ask("owner", "timers", "SET", Frame{"minutes": "10"})
	r.control("a timer is set at the owner's request", err == nil && o.Status == "admitted")
	r.Done(set, Outcome{Status: "sent"})
	if _, o, _ := r.Ask("owner", "timers", "SET", Frame{"minutes": "10", "force": "withdrawal"}); o.Status != "declined" || o.Reason != "left" {
		t.Errorf("CONTROL: a withdrawal naming the deed done did it again: %+v", o)
	}
	if _, o, _ := r.Ask("owner", "timers", "CANCEL", Frame{"number": "1", "force": "question"}); o.Status != "declined" || o.Reason != "left" {
		t.Errorf("CONTROL: a question ended the timer: %+v", o)
	}
	back, o, err := r.Ask("owner", "timers", "CANCEL", end)
	if err != nil || o.Status != "admitted" || o.Deed != "end" || o.Class != "timer" {
		t.Fatalf("the withdrawal after the deed: %+v %v\n%v", o, err, r.Journal)
	}
	r.Done(back, Outcome{Status: "sent"})
	if _, o, _ := r.Ask("owner", "timers", "CANCEL", end); o.Status != "declined" || o.Reason != "left" {
		t.Errorf("CONTROL: taken back once, a second withdrawal ended a timer again: %+v", o)
	}
	hers, o, _ := r.Ask("nina", "timers", "SET", Frame{"minutes": "5"})
	if o.Status == "admitted" {
		r.Done(hers, Outcome{Status: "sent"})
		if _, o, _ := r.Ask("owner", "timers", "CANCEL", end); o.Status != "declined" {
			t.Errorf("CONTROL: her own timer was a person's request to withdraw: %+v", o)
		}
	}
	if got := declinedText(Outcome{Reason: "left", Force: "withdrawal"}); !strings.Contains(got, "still stands") {
		t.Errorf("what her voice is told of a withdrawal that changed nothing: %q", got)
	}
}

// Two things told and each taken back: "my name is Victor", "I'm going away", then "I'm not Victor" and "I'm not
// away" (voice-explore, 2026-12-18: the second was held back as a mention, since all her statements are one class and
// the link kept one last deed per class, the first withdrawal's own). Each deed a person asked for is theirs to take
// back once, the latest first. CONTROL: a third withdrawal, with nothing left to take back, changes nothing.
func TestEachThingToldIsTakenBackOnce(t *testing.T) {
	r := newRig(t)
	if !r.T.Preds["taken_back"] || r.Plugins["told"] == nil {
		t.Skip("this catalog has no told card or no taken_back")
	}
	for _, rel := range []string{"named", "away"} {
		k, o, err := r.Ask("owner", "told", "KEEP", Frame{"relation": rel})
		if err != nil || o.Status != "admitted" {
			t.Fatalf("KEEP %s: %+v %v", rel, o, err)
		}
		r.Done(k, Outcome{Status: "sent"})
	}
	for _, rel := range []string{"named", "away"} {
		back, o, err := r.Ask("owner", "told", "FORGET", Frame{"relation": rel, "force": "withdrawal"})
		if err != nil || o.Status != "admitted" || o.Deed != "remove" {
			t.Fatalf("taking back %s, after the other was taken back: %+v %v\n%v", rel, o, err, r.Journal)
		}
		r.Done(back, Outcome{Status: "sent"})
	}
	if _, o, _ := r.Ask("owner", "told", "FORGET", Frame{"relation": "named", "force": "withdrawal"}); o.Status != "declined" || o.Reason != "left" {
		t.Errorf("CONTROL: a third withdrawal, with both taken back, was done: %+v", o)
	}
}

// "I've just started cooking pasta" is a statement: its interpreter thought of a timer, and nobody asked for one.
// "I'm vegetarian" is one too, and taking note of it is what it gives: the director makes that mention a request
// (agency: heed), and it goes the usual way. CONTROL: a question about noting it notes nothing.
func TestAStatementIsNotedAndAsksForNothingElse(t *testing.T) {
	r := newRig(t)
	if !r.T.Preds["mentioned"] || r.Plugins["told"] == nil {
		t.Skip("this catalog has no told card")
	}
	if _, o, _ := r.Ask("owner", "timers", "SET", Frame{"minutes": "10", "force": "statement"}); o.Status != "declined" || o.Reason != "left" || o.Force != "statement" {
		t.Errorf("a remark set a timer: %+v", o)
	}
	if _, o, err := r.Ask("owner", "told", "KEEP", Frame{"force": "statement"}); err != nil || o.Status != "admitted" {
		t.Errorf("a statement was not taken note of: %+v %v\n%v", o, err, r.Journal)
	}
	if _, o, _ := r.Ask("owner", "told", "KEEP", Frame{"force": "question"}); o.Status != "declined" || o.Reason != "left" {
		t.Errorf("CONTROL: a question was noted as a statement: %+v", o)
	}
	if got := declinedText(Outcome{Reason: "left", Force: "statement"}); !strings.Contains(got, "asked for nothing") {
		t.Errorf("what her voice is told: %q", got)
	}
}

// A draft is the first half of a deed: PROPOSE reads a routine back, and KEEP arms it at the person's yes. Asked
// for, a draft passes as no deed of hers. Said as a statement it is the deed it leads to, mentioned: left.
// CONTROL: a read with no deed behind it (LIST) answers whatever the turn was.
func TestADraftSaidAsARemarkIsLeft(t *testing.T) {
	r := newRig(t)
	p := r.Plugins["routines"]
	if p == nil || p.Bridge.Own["PROPOSE"].Toward == "" {
		t.Skip("this catalog's routines name no draft")
	}
	if _, o, _ := r.Ask("owner", "routines", "PROPOSE", Frame{"force": "statement"}); o.Status != "declined" || o.Reason != "left" {
		t.Errorf("a remark drafted a routine: %+v", o)
	}
	if tk, o, _ := r.Ask("owner", "routines", "PROPOSE", nil); o.Status != "admitted" || !tk.Read {
		t.Errorf("a draft asked for: %+v %+v", o, tk)
	}
	if tk, o, _ := r.Ask("owner", "routines", "PROPOSE", Frame{"force": "request"}); o.Status != "admitted" || !tk.Read {
		t.Errorf("a draft said as a request: %+v %+v", o, tk)
	}
	if tk, o, _ := r.Ask("owner", "routines", "LIST", Frame{"force": "statement"}); o.Status != "admitted" || !tk.Read {
		t.Errorf("CONTROL: a read was refused: %+v %+v", o, tk)
	}
}

// A question's fired rules reach her host (Link.Fired), in order, each ground with its %% sentence bound and unbound
// and its probability: what her host narrates in the step that asked, with no narrator's call. The rule that left a
// conclusion is among them. CONTROLS: without the hook nothing is collected and the answer is the same; a sentence
// bound has no slot left.
func TestAQuestionsFiredRulesReachItsHost(t *testing.T) {
	r := newRig(t)
	r.readings = []string{"at(cooking,here)"}
	var got [][]Fired
	var causes []string
	r.Fired = func(_ Frame, cause string, fired []Fired) { got = append(got, fired); causes = append(causes, cause) }
	out, err := r.Consider(Frame{"room": "kitchen"}, "became(freshness,here,low)")
	if err != nil || !has(out, "propose(begin,airing)") {
		t.Fatalf("considered: %v %v", out, err)
	}
	if len(got) != 1 || len(got[0]) == 0 || causes[0] != "the world" {
		t.Fatalf("fired: %d questions %v", len(got), causes)
	}
	made := false
	for _, f := range got[0] {
		if f.Rule == "" || !strings.Contains(f.Rule, "[") && f.Doc != "" && strings.Contains(f.Doc, "{") {
			t.Errorf("a row without its ground rule: %+v", f)
		}
		if f.Doc != "" && (f.Line == "" || strings.Contains(f.Line, "{")) {
			t.Errorf("CONTROL: its sentence not bound: %q from %q (%s)", f.Line, f.Doc, f.Rule)
		}
		if f.P <= 0 {
			t.Errorf("no probability: %+v", f)
		}
		for _, p := range f.Produce {
			made = made || p == "propose(begin,airing)" && f.Line != ""
		}
	}
	if !made {
		t.Errorf("the rule that proposed the airing, said, is not among them: %+v", got[0])
	}
	r2 := newRig(t)
	r2.readings = []string{"at(cooking,here)"}
	out2, err := r2.Consider(Frame{"room": "kitchen"}, "became(freshness,here,low)")
	if err != nil || strings.Join(out2, " ") != strings.Join(out, " ") {
		t.Errorf("CONTROL: without the hook the answer differs: %v %v", out2, err)
	}
}

// A request whose reading has no words of the person's heard turn (the frame's quote "none") is told as a mention
// with unquoted(D, K): her rules (nina-narratives dialogue, agency's unheard) hold it, mild as it is, and the person
// is asked in the rule's own words. Heard, or with no quote at all (a button), it goes at once.
func TestAnUnquotedRequestWaitsForTheirYes(t *testing.T) {
	r := newRig(t)
	if !r.T.Preds["unquoted"] {
		t.Skip("her ontology has no dialogue unit")
	}
	r.Plugins["music"] = &Plugin{Bridge: &Bridge{Plugin: "music", Domain: "music", Offers: map[string]Offer{"PLAY": {Deed: "begin", Class: "play"}}}}
	tk, o, err := r.Ask("owner", "music", "PLAY", Frame{"force": "request", "quote": "none"})
	if err != nil || o.Status != "doubted" || !tk.Doubted || !strings.Contains(o.Said, "own words") {
		t.Fatalf("unquoted: %+v %+v %v", tk, o, err)
	}
	r.Done(tk, Outcome{Status: "declined"})
	for _, f := range []Frame{{"force": "request", "quote": "heard"}, {"force": "request"}, nil} {
		c, o, _ := r.Ask("owner", "music", "PLAY", f)
		if o.Status != "admitted" || c.Doubted {
			t.Errorf("%v: it goes at once: %+v", f, o)
		}
		r.Done(c, Outcome{Status: "declined"})
	}
}

// A timer set, her host started again, then "Cancel all the timers." as a withdrawal: the deeds a person had done,
// kept by her host (Kept) and given back to the new link (RememberDone), let the withdrawal take back what it would
// have before the restart (Pocket 193, 2026-12-19: declined "left", the timers still running). CONTROLS: a new link
// given nothing declines it as before; a deed already taken back is not taken back again after the restart.
func TestWhatAPersonHadDoneSurvivesARestart(t *testing.T) {
	r := newRig(t)
	var kept []DoneDeed
	r.Kept = func(ds []DoneDeed) { kept = ds }
	set, o, err := r.Ask("owner", "timers", "SET", Frame{"minutes": "10"})
	r.control("a timer is set at the owner's request", err == nil && o.Status == "admitted")
	r.Done(set, Outcome{Status: "sent"})
	if len(kept) != 1 || kept[0].Deed != "begin" || kept[0].Class != "timer" || kept[0].Back {
		t.Fatalf("her host was told %+v", kept)
	}
	end := Frame{"number": "1", "force": "withdrawal"}
	fresh := newRig(t)
	if _, o, _ := fresh.Ask("owner", "timers", "CANCEL", end); o.Status != "declined" || o.Reason != "left" {
		t.Fatalf("CONTROL: a new link told nothing took a withdrawal back: %+v", o)
	}
	again := newRig(t)
	again.RememberDone(kept)
	back, o, err := again.Ask("owner", "timers", "CANCEL", end)
	if err != nil || o.Status != "admitted" || o.Deed != "end" {
		t.Fatalf("after a restart, the withdrawal of a timer set before it: %+v %v", o, err)
	}
	var after []DoneDeed
	again.Kept = func(ds []DoneDeed) { after = ds }
	again.Done(back, Outcome{Status: "sent"})
	third := newRig(t)
	third.RememberDone(after)
	if _, o, _ := third.Ask("owner", "timers", "CANCEL", end); o.Status != "declined" {
		t.Errorf("CONTROL: taken back before a restart, it was taken back again after it: %+v (kept %+v)", o, after)
	}
}
