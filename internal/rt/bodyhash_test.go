package rt

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"testing"
)

// the key as ProgramKey computed it before BodyHash: the whole text, hashed at once
func programKeyWhole(body, stage string, counts map[string]int) string {
	var b strings.Builder
	b.WriteString(body)
	fmt.Fprintf(&b, "init-stage %s\n", stage)
	var lines []string
	for a, n := range counts {
		if n > 0 {
			lines = append(lines, fmt.Sprintf("i %s:%d", a, n))
		}
	}
	sort.Strings(lines)
	for _, l := range lines {
		b.WriteString(l + "\n")
	}
	h := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(h[:])
}

func TestBodyHashIsProgramKey(t *testing.T) {
	for _, body := range []string{"", "metis-canonical 1\nstage act\n", strings.Repeat("c a:1 ; b:1 ; - ; w 1\n", 5000)} {
		bh := NewBodyHash(body)
		for _, c := range []map[string]int{nil, {"a": 1}, {"z": 2, "a": 1, "m": 0}} {
			want := programKeyWhole(body, "act", c)
			if got := bh.Key("act", c); got != want {
				t.Fatalf("BodyHash.Key %s, want %s", got, want)
			}
			if got := ProgramKey(body, "act", c); got != want {
				t.Fatalf("ProgramKey %s, want %s", got, want)
			}
			if got := bh.Key("act", c); got != want { // the state is reused, not consumed
				t.Fatalf("second Key %s, want %s", got, want)
			}
		}
	}
	if (BodyHash{}).Key("act", nil) != programKeyWhole("", "act", nil) {
		t.Fatal("the zero BodyHash is the empty body's")
	}
}
