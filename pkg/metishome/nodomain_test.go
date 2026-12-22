package metishome

import (
	"os/exec"
	"strings"
	"testing"
)

const homeDomain = "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/home"

// deps are what PKG is built from (go list -deps), from the module's root.
func deps(t *testing.T, pkg string) map[string]bool {
	t.Helper()
	cmd := exec.Command("go", "list", "-deps", pkg)
	cmd.Dir = "../.."
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("go list -deps %s: %v", pkg, err)
	}
	m := map[string]bool{}
	for _, l := range strings.Fields(string(out)) {
		m[l] = true
	}
	return m
}

// The composition host names no domain (nina-split step 2b): a common core and a car build on it, and only a
// product with a home brings the home's world in (pkg/homeworld). CONTROL: pkg/homeworld does.
func TestTheHostIsBuiltWithoutTheHomeDomain(t *testing.T) {
	for _, p := range []string{"./pkg/metishome", "./internal/host"} {
		if deps(t, p)[homeDomain] {
			t.Errorf("%s is built from the home domain (%s): the host reads worlds through semworld (SemWorld)", p, homeDomain)
		}
	}
	if !deps(t, "./pkg/homeworld")[homeDomain] {
		t.Error("CONTROL: pkg/homeworld is not built from the home domain: the check proves nothing")
	}
}
