package host

import (
	semhome "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/home"
	sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"
)

// homeOf is a home's world as the host's, for this package's tests (pkg/homeworld is the products' and imports
// this package).
type homeOf struct{ *semhome.Home }

func (w homeOf) World() *sw.World { return w.Home.W }
func (w homeOf) Board() *sw.Board { return w.Home.B }

func applyOf(apply func(semhome.Event) (semhome.Out, error)) func(sw.Event) (sw.Out, error) {
	return func(n sw.Event) (sw.Out, error) {
		ev, err := semhome.Lift(n)
		if err != nil {
			return sw.Out{}, err
		}
		out, err := apply(ev)
		return out.Neutral(), err
	}
}
