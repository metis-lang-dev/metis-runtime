package dagent

import (
	"encoding/json"
	"testing"
)

func TestOrderedWithKeepsOrderAndIsPersistent(t *testing.T) {
	base := Ordered{}.With("a", 1).With("b", 2)
	x := base.With("c", 3)
	y := base.With("a", 9) // set in place, order kept
	for _, c := range []struct {
		o    Ordered
		want string
	}{{base, `{"a":1,"b":2}`}, {x, `{"a":1,"b":2,"c":3}`}, {y, `{"a":9,"b":2}`}, {Ordered{}, `{}`},
		{Ordered{}.With("args", Ordered{}.With("k", "v")), `{"args":{"k":"v"}}`}} {
		b, err := json.Marshal(c.o)
		if err != nil || string(b) != c.want {
			t.Fatalf("got %s %v, want %s", b, err, c.want)
		}
	}
}
