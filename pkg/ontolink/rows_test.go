package ontolink

import (
	"slices"
	"testing"
)

// her own port (nina-narratives ontology/port/her.llp, its rows her.rows): what her host reads of her words, as rows.
const herRows = `# metis rows
W 1
E spans guard again_after
E showing class shows_within nameless
T guard - closed alerts ideas
H again_after
h alerts ten_minutes
h ideas two_hours
H nameless
h unnamed_a
h unnamed_b
H shows_within
h airing freshness quarter
h airing humidity half_hour
h heating temperature hour
`

func TestReadRowsReadsAPortThatIsNoPlugins(t *testing.T) {
	r, err := ReadRows(herRows)
	if err != nil {
		t.Fatal(err)
	}
	if got := r.Row("again_after", "alerts"); len(got) != 1 || !slices.Equal(got[0], []string{"ten_minutes"}) {
		t.Errorf("again_after(alerts, _): %v", got)
	}
	if got := r.Row("shows_within", "airing"); len(got) != 2 || got[1][1] != "half_hour" {
		t.Errorf("shows_within(airing, _, _): %v", got)
	}
	if got := r.Row("nameless"); len(got) != 2 || got[0][0] != "unnamed_a" {
		t.Errorf("nameless: %v", got)
	}
	if r.Row("nameless", "airing") != nil || r.Row("told_by") != nil {
		t.Errorf("rows that are none")
	}
	// CONTROL: the same rows are no plugin's port: ReadPort asks for port.llp's and refuses them
	if _, err := ReadPort("her", herRows, nil); err == nil {
		t.Errorf("her rows read as a plugin's port")
	}
	for _, bad := range []string{"M 1\nH x\n", "W 1\nR 0 -1 1 r ; c a\n", ""} {
		if _, err := ReadRows(bad); err == nil {
			t.Errorf("%q read as rows", bad)
		}
	}
}
