package dagent

import (
	"testing"

	"github.com/metis-lang-dev/metis-runtime/internal/rt"
)

// A director that carries the ontology declares w_remedy; its pass host binds the base (flat), so it loads.
func TestTheDirectorsPassHostPricesTheOntologysPort(t *testing.T) {
	var h rt.Host = &PassHost{W: DirectorWeights}
	w, ok := h.(rt.Weighted)
	if !ok {
		t.Fatal("the pass host prices no ports")
	}
	f := w.Weights()["w_remedy"]
	if f == nil || f([]string{"begin", "cleaning"}, nil) != 1 {
		t.Fatal("w_remedy: want the flat base")
	}
}
