package host

// The home read through the semantic world (metis-worlds libs/semantic-world/go, DESIGN.md §7):
// Home Assistant's states are folded into one world of beliefs (metis-home's websocket follow calls
// Ingest / FeedDown), the host's families are read from its likeliest state, a command is the REST call
// then the world's prediction (read back within the grace), and the packages that declare
// beliefs:/levels: read the world's quantised ports.

import sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"

// HomeSem is the home's backend over the semantic world (Sem): its families read from the world, its commands
// predicted in the world and carried to the devices through HA.
type HomeSem struct {
	*Sem
	M  *HomeMap
	HA Device
	S  *HomeState
}

// NewHomeSem is the backend on world w, commanding through ha.
func NewHomeSem(m *HomeMap, w SemWorld, ha Device) *HomeSem {
	return &HomeSem{Sem: NewSem(w), M: m, HA: ha, S: newHomeState(m)}
}

func (h *HomeSem) Name() string { return "semworld" }

// Read reads the families' state from the world: settled first by the reader, as before, unless the runtime
// keeps the world's own clock (OwnClock: the last settle's state).
func (h *HomeSem) Read() *HomeState {
	if !h.OwnClock {
		h.Settle()
	}
	fw, ok := h.W.(FamilyWorld)
	if !ok { // a world without a home's families: they stay as they are
		return h.S
	}
	st := fw.Families()
	s := h.S
	for k, l := range st.Lights {
		s.Lights[k] = &homeLight{lit: l.Lit, ok: l.OK}
	}
	for k, u := range st.Units {
		s.Units[k] = &homeUnit{running: u.Running, preset: u.Preset, heater: u.Heater, winter: u.Winter,
			ok: u.OK, outside: u.Outside}
	}
	for k, t := range st.TVs {
		s.TVs[k] = &homeTV{on: t.On, ok: t.OK}
	}
	for k, p := range st.Presence {
		s.Presence[k] = p
	}
	for k := range s.Climate {
		s.Climate[k] = nil
	}
	for k, c := range st.Climate {
		if c != nil {
			s.Climate[k] = &homeClimate{c: c.C, rh: c.RH}
		}
	}
	s.SunUp = st.SunUp
	s.IRReady = st.IRReady
	return s
}

// Do is the world's prediction of what the command changes, then the REST call. The prediction comes
// first: Home Assistant's state_changed can arrive on the websocket before the REST call returns, and a
// prediction written after it would wait for a read-back that already came. A device not in Home
// Assistant gets no prediction (the REST call refuses it).
func (h *HomeSem) Do(kind, role, op string, value any) bool {
	name, val := "", ""
	switch {
	case op == "on" || op == "off":
		name, val = "power", op
	case kind == "unit" && op == "preset":
		name = "preset"
		val, _ = value.(string)
	case kind == "unit" && (op == "heater" || op == "winter"):
		name, val = op, "off"
		if on, _ := value.(bool); on {
			val = "on"
		}
	}
	h.W.World().Lock()
	e := h.W.World().Entries[role]
	absent := e == nil || e.Attrs["absent"] != ""
	h.W.World().Unlock()
	predicted := name != "" && val != "" && !absent
	if predicted {
		h.Put(sw.Event{At: h.Now(), Kind: "command", ID: role, Var: name, Value: val})
	}
	ok := h.HA.Do(kind, role, op, value)
	if !ok && predicted { // its provider did not take it: nothing happened (Pascal, 2026-12-12: Tuya's cloud refused)
		h.Refused(role, name)
	}
	return ok
}

func (h *HomeSem) IR(_, _ string) bool { return false } // not yet wired

// A unit's reading as the families see it (for the service's tests and pages).
func (u *homeUnit) Running() bool     { return u.running }
func (u *homeUnit) OK() bool          { return u.ok }
func (u *homeUnit) Outside() *float64 { return u.outside }

// conclude writes the home's mode or mood into the semantic world (an event set: a Metis conclusion, never a
// reading); a world that is not the semantic one (the simulated) keeps none.
func (w *HomeWorld) conclude(name, value, rule string) {
	if sem, ok := w.Back.(*HomeSem); ok {
		sem.Put(sw.Event{At: sem.Now(), Kind: "set", ID: "home", Var: name, Value: value, Member: "scenes", Rule: rule})
	}
}
