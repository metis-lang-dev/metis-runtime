package metishome

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/metis-lang-dev/metis-runtime/internal/host"
	"github.com/metis-lang-dev/metis-runtime/internal/rt"
	"github.com/metis-lang-dev/metis-runtime/pkg/dagent"
)

// The toolchain's own fixture for the gate, the why-cones, the director's questions and its keeps: no product's domain.
//
//   - widget: one device class (widget: w1, w2), one verb ON. ON a widget that is off: done, and its Go host carries
//     the command to the device (Options.Device). ON a widget already on: refused.
//   - director: the composition's director (its PassHost), with rules a question asks beside its routing: a request by
//     a member is granted, by a stranger denied, and a check of a request reads whether it was granted; a job marked begun runs, marked ended is finished, and a finished job
//     hints at the one that follows it (a conclusion that is the director's own, not the asker's); and a closed
//     category whose members a test can make "ported" (metis-lang spec 21 §11).
//
// Built into t.TempDir() with $METISC (skipped without it), as choiceFixture is.

// fixturePackage is the device package; fixtureDirector the composition's director.
const (
	fixturePackage  = "widget"
	fixtureDirector = "director"
)

var fixtureFiles = map[string]string{
	"composition.yaml": "name: fixture\ncapacity: capacity.llp\ndirect: director\nspecialists: [widget]\n",
	"capacity.llp":     "catalog fixture_capacity 1.\ntype domain {widget}.\n",

	"widget/domain.yaml": `display: the widgets
line: "the widgets: switch one on"
voice: line
program: widget.llp
intent: {spec: intent.yaml}
clock: {beats: 1, period: 1}
`,
	"widget/intent.yaml": `persona: |
  Map a request about a widget to one intent JSON.
verbs:
  - {verb: "ON", meaning: "switch a widget on"}
slots:
  device: string
guidance: |
  ` + "`device`" + ` is the widget in the person's words.
examples:
  - ["switch on the first widget", {"intent":"ON","device":"first widget"}]
map:
  - {verb: "ON", atom: "cmd_widget(on,{device:widget})", act: "on"}
outcomes: {done: done, refused: refused}
handles:
  widget:
    w1: {description: ["first widget", "the widget"]}
    w2: {description: ["second widget"]}
`,
	"widget/widget.llp": `% widget: one device class, one verb. A widget that is off is switched on (its host carries it to the device); one
% that is on already is refused.
catalog widget 1.
layers (dyn).
stages (serve).
include "../capacity.llp".
namespace w produce (dyn).
type widget {w1 w2}.
type widget_act {on}.
type widget_cmd {on}.
pred cmd_widget(widget_cmd, widget) : w.
pred off(widget) : w.
pred lit(widget) : w.
pred done(widget_act) : w.
pred refused(widget_act) : w.
stage serve {
  %% I switch {W} on.
  widget_on [dyn] : cmd_widget(on, W) * off(W) -o lit(W) * done(on).
  %% {W} is already on.
  on_already [dyn] : cmd_widget(on, W) * $lit(W) -o refused(on).
}
#init off(w1) 1
#init off(w2) 1
`,

	"director/domain.yaml": "display: the director\nline: \"the director\"\nvoice: line\nprogram: director.llp\nclock: {beats: 1}\n",
	"director/director.llp": `% director: the fixture's director. Beside its routing, rules a question asks: who may, what runs, what follows.
catalog fixture_director 1.
layers (dyn).
stages (act).
include "../capacity.llp".
bwd specialist(domain).
specialist(widget).
namespace dir produce (dyn).
type role {member stranger}.
type op {start stop}.
type job {alpha beta}.
type edge {began ended}.
type category {whole first second}.
bwd follows(job, job).
follows(alpha, beta). follows(beta, alpha).
bwd sub(category, category).
sub(first, whole). sub(second, whole).
pred by(role) : dir.
pred request(op, job) : dir.
pred granted(op, job) : dir.
pred denied(op, job) : dir.
pred mark(edge, job) : dir.
pred running(job) : dir.
pred finished(job) : dir.
pred hint(job) : dir.
pred spotted(category) : dir.
pred counted(category) : dir.
pred check(op, job) : dir.
pred confirmed(op, job) : dir.
pred ready : dir.
stage act {
  %% A member may {O} the {K}.
  grant [dyn] : $by(member) * request(O, K) -o granted(O, K).
  %% A stranger may not {O} the {K}.
  deny [dyn] : $by(stranger) * request(O, K) -o denied(O, K).
  %% To {O} the {K} was granted: it stands.
  confirm [dyn] : check(O, K) * $granted(O, K) -o confirmed(O, K).
  %% The {K} has begun.
  see_begin [dyn] : mark(began, K) -o running(K).
  %% The {K} is over.
  see_end [dyn] : mark(ended, K) * running(K) -o finished(K).
  %% The {K} is over; the {N} follows it.
  follow_on [dyn] : finished(K) * follows(K, N) -o hint(N).
  %% A {K} was spotted: it counts as a whole.
  count [dyn] : spotted(K) * sub(K, whole) -o counted(K).
}
#init ready 1
`,
}

// fixtureRoot writes the fixture under t.TempDir(), lets edit change its domains (nil: none), and builds the
// composition's image (metisc build . in domains/). → the root, and the compiler.
func fixtureRoot(t *testing.T, edit func(domains string)) (string, string) {
	t.Helper()
	metisc := os.Getenv("METISC")
	if metisc == "" {
		t.Skip("set METISC to the compiler")
	}
	root := t.TempDir()
	domains := filepath.Join(root, "domains")
	for name, content := range fixtureFiles {
		path := filepath.Join(domains, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if edit != nil {
		edit(domains)
	}
	cmd := exec.Command(metisc, "build", ".")
	cmd.Dir = domains
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build the fixture: %v\n%s", err, out)
	}
	return root, metisc
}

// editFile replaces old by new in a fixture file (or appends new when old is ""); a test that edits what is not there
// fails.
func editFile(t *testing.T, path, old, new string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s := string(b)
	if old == "" {
		s += new
	} else if !strings.Contains(s, old) {
		t.Fatalf("%s has no %q", path, old)
	} else {
		s = strings.Replace(s, old, new, 1)
	}
	if err := os.WriteFile(path, []byte(s), 0o644); err != nil {
		t.Fatal(err)
	}
}

// widgetHost is the widget package's Go host: it carries a switched widget to the process's device, and takes the
// outcome atoms away once told.
type widgetHost struct{ env *host.MemEnv }

func (h *widgetHost) Tick(counts map[string]int) []string {
	var out []string
	for a, n := range counts {
		if name, _, _ := strings.Cut(a, "("); n > 0 && (name == "done" || name == "refused") {
			out = append(out, "-"+a+" "+strconv.Itoa(n))
		}
	}
	return out
}

func (h *widgetHost) OnEvent(name string, args []string, _ map[string]any) {
	base, binds, _ := strings.Cut(name, "[")
	if base != "widget_on" || h.env == nil || h.env.Shared == nil || h.env.Shared.Device == nil {
		return
	}
	w := strings.TrimPrefix(strings.TrimSuffix(binds, "]"), "W=")
	if len(args) > 0 {
		w = args[0]
	}
	h.env.Shared.Device.Do(fixturePackage, w, "on", nil)
}

// withWidgetHost registers the widget package's host for the test (dagent.Register) and no kind of world: the
// packages run on their own hosts.
func withWidgetHost(t *testing.T) {
	t.Helper()
	prev, had := dagent.Hosts[fixturePackage]
	dagent.Register(fixturePackage, dagent.HostEntry{
		New: func(env *host.MemEnv) rt.Host {
			return &hosted{h: &widgetHost{env: env}, name: fixturePackage, env: env}
		},
		Tables: &host.Tables{Outcomes: []string{"done", "refused"}}, OwnDay: true,
	})
	t.Cleanup(func() {
		if had {
			dagent.Hosts[fixturePackage] = prev
		} else {
			delete(dagent.Hosts, fixturePackage)
		}
	})
	withKind(t, host.WorldKind{})
}

// openFixture opens the fixture with o (its Root, Records, Sem and Device set here): the widget package alone, or with
// o.Composed the composition under its director. edit changes the domains before the build, prep after it (a host
// binding file beside a member's domain.yaml); nil: none. Device reaches the hosts only with a semantic world
// (Options.Sem): a stub one, that no domain owns.
func openFixture(t *testing.T, o Options, edit, prep func(domains string)) (*Service, *fakeDevice) {
	t.Helper()
	root, metisc := fixtureRoot(t, edit)
	if prep != nil {
		prep(filepath.Join(root, "domains"))
	}
	withWidgetHost(t)
	dev := &fakeDevice{}
	o.Root, o.Metisc, o.Records, o.Sem, o.Device = root, metisc, "off", newStubSem(), dev
	if len(o.Packages) == 0 {
		o.Packages = []string{fixturePackage}
	}
	s, err := Open(o)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { // the test's beats are stopped by now
		s.mu.Lock()
		defer s.mu.Unlock()
		if d, ok := s.srv.(*dagent.Domains); ok {
			d.Close()
		} else if a, ok := s.srv.(*dagent.Agent); ok {
			a.Close()
		}
	})
	return s, dev
}

// fakeDevice counts the commands the hosts carry to the device.
type fakeDevice struct {
	mu   sync.Mutex
	done []string
}

func (f *fakeDevice) Do(kind, role, op string, value any) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.done = append(f.done, kind+" "+role+" "+op)
	return true
}

func (f *fakeDevice) count() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.done) }

// beating runs the rules' clock until the returned stop is called; stop returns once the last beat is over.
func beating(s *Service) (stop func()) {
	done, over := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(over)
		tk := time.NewTicker(40 * time.Millisecond)
		defer tk.Stop()
		for {
			select {
			case <-done:
				return
			case <-tk.C:
				s.Beat()
			}
		}
	}()
	return func() { close(done); <-over }
}

// switchOn: ON for the first widget, by role ("" none), waited for until wait.
func switchOn(s *Service, role string, wait time.Duration) Outcome {
	ctx, cancel := context.WithTimeout(context.Background(), wait)
	defer cancel()
	if role != "" {
		ctx = WithRole(ctx, role)
	}
	return s.Call(ctx, fixturePackage, map[string]any{"intent": "ON", "device": "first widget"})
}
