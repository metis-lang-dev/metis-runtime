// Package homeworld is metis-worlds' home as the runtime's semantic world (nina-split step 2b, 2026-12-22): the
// composition host (pkg/metishome, internal/host) names no domain and reads the world through semworld's events and
// a few faces (host.SemWorld); a home's world gives them here, with the families the home host reads. The products
// that have a home use it (nina-live, metis-home); a common core and a car never import it.
package homeworld

import (
	"github.com/metis-lang-dev/metis-runtime/internal/host"
	semhome "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/home"
	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// World is a home's world as the host's: Take and Hash are the home's own (semworld's Domain).
type World struct{ *semhome.Home }

var _ host.FamilyWorld = World{}

// Of is H as the host's world.
func Of(h *semhome.Home) World { return World{h} }

func (w World) World() *sw.World { return w.Home.W }
func (w World) Board() *sw.Board { return w.Home.B }

// Families are the home's families as its world believes them now.
func (w World) Families() host.Families {
	st := w.Home.State()
	f := host.Families{Lights: map[string]host.FamilyLight{}, Units: map[string]host.FamilyUnit{},
		TVs: map[string]host.FamilyTV{}, Presence: map[string]string{}, Climate: map[string]*host.FamilyClimate{},
		IRReady: st.IRReady, SunUp: st.SunUp}
	for k, l := range st.Lights {
		f.Lights[k] = host.FamilyLight{Lit: l.Lit, OK: l.OK}
	}
	for k, u := range st.Units {
		f.Units[k] = host.FamilyUnit{Running: u.Running, Preset: u.Preset, Heater: u.Heater, Winter: u.Winter, OK: u.OK,
			Outside: u.Outside}
	}
	for k, t := range st.TVs {
		f.TVs[k] = host.FamilyTV{On: t.On, OK: t.OK}
	}
	for k, p := range st.Presence {
		f.Presence[k] = p
	}
	for k, c := range st.Climate {
		if c != nil {
			f.Climate[k] = &host.FamilyClimate{C: c.C, RH: c.RH}
		} else {
			f.Climate[k] = nil
		}
	}
	return f
}

// ApplyOf is an embedding's way of applying the home's events (its log first, then the world) as semworld's.
func ApplyOf(apply func(semhome.Event) (semhome.Out, error)) func(sw.Event) (sw.Out, error) {
	if apply == nil { // none: the host applies to the world itself
		return nil
	}
	return func(n sw.Event) (sw.Out, error) {
		ev, err := semhome.Lift(n)
		if err != nil {
			return sw.Out{}, err
		}
		out, err := apply(ev)
		return out.Neutral(), err
	}
}
