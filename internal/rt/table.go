package rt

/*
#include <stdlib.h>
#include <metis_rt.h>
*/
import "C"

import (
	"fmt"
	"iter"
	"sort"
	"unsafe"
)

// The program itself, as the runtime loaded it (ABI 4): its event table, atoms, stages, init, ports and key. The
// runtime keeps the only copy; these read it in place and copy out what they return, so a caller holds nothing of
// the runtime's across a reload.

// Def is one ground event of the loaded program (metis_rt_event_def): what it takes, leaves and keeps, with no
// firing.
type Def struct {
	Index, Canon int // wire index, normative index
	Stage, Post  int // its stage; a link's destination, -1 for a clause
	Weight       float64
	Name         string  // "rule[V=val,...]"
	Consume      []Count // each sorted by atom name
	Produce      []Count
	Persist      []Count
}

// Kind is "link" or "clause".
func (d Def) Kind() string {
	if d.Post >= 0 {
		return "link"
	}
	return "clause"
}

// atoms is the handle's copy of the atom names it has read, by id (ids are never reused, so it only grows); reset
// when the handle loads.
type atoms []string

func (r *Runtime) resetAtoms() { r.atoms = nil }

// AtomName is the atom's name.
func (r *Runtime) AtomName(id uint32) (string, error) {
	if int(id) < len(r.atoms) && r.atoms[id] != "" {
		return r.atoms[id], nil
	}
	var p *C.char
	if err := r.check(C.metis_rt_atom_name(r.p, C.uint32_t(id), &p)); err != nil {
		return "", err
	}
	if int(id) >= len(r.atoms) {
		var n C.size_t
		if err := r.check(C.metis_rt_n_atoms(r.p, &n)); err != nil {
			return "", err
		}
		grown := make(atoms, max(int(n), int(id)+1))
		copy(grown, r.atoms)
		r.atoms = grown
	}
	r.atoms[id] = C.GoString(p)
	return r.atoms[id], nil
}

// AtomID is the program's id of the atom, false when it has none.
func (r *Runtime) AtomID(name string) (uint32, bool, error) {
	cn := C.CString(name)
	defer C.free(unsafe.Pointer(cn))
	var id C.uint32_t
	var found C.int
	if err := r.check(C.metis_rt_atom_id(r.p, cn, &id, &found)); err != nil {
		return 0, false, err
	}
	return uint32(id), found != 0, nil
}

func (r *Runtime) atomCounts(p *C.metis_rt_atom_count, n C.size_t, dst []Count) ([]Count, error) {
	if n == 0 {
		return dst[:0:0], nil
	}
	src := unsafe.Slice(p, int(n))
	out := dst[:len(src):len(src)]
	for i, c := range src {
		a, err := r.AtomName(uint32(c.atom))
		if err != nil {
			return nil, err
		}
		out[i] = Count{a, int(c.n)}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Atom < out[j].Atom })
	return out, nil
}

// EventAt is the program's wire event i.
func (r *Runtime) EventAt(i int) (Def, error) {
	if i < 0 {
		return Def{}, fmt.Errorf("event_at: no event %d", i)
	}
	var d C.metis_rt_event_def
	if err := r.check(C.metis_rt_event_at(r.p, C.size_t(i), &d)); err != nil {
		return Def{}, err
	}
	buf := make([]Count, int(d.n_consume+d.n_produce+d.n_persist)) // one allocation for the three
	out := Def{Index: i, Canon: int(d.canon), Stage: int(d.stage), Post: int(d.post), Weight: float64(d.weight),
		Name: C.GoString(d.name)}
	var err error
	if out.Consume, err = r.atomCounts(d.consume, d.n_consume, buf); err != nil {
		return Def{}, err
	}
	buf = buf[len(out.Consume):]
	if out.Produce, err = r.atomCounts(d.produce, d.n_produce, buf); err != nil {
		return Def{}, err
	}
	buf = buf[len(out.Produce):]
	if out.Persist, err = r.atomCounts(d.persist, d.n_persist, buf); err != nil {
		return Def{}, err
	}
	return out, nil
}

// EventName is wire event i's name, without its counts.
func (r *Runtime) EventName(i int) (string, error) {
	if i < 0 {
		return "", fmt.Errorf("event_at: no event %d", i)
	}
	var d C.metis_rt_event_def
	if err := r.check(C.metis_rt_event_at(r.p, C.size_t(i), &d)); err != nil {
		return "", err
	}
	return C.GoString(d.name), nil
}

// Defs ranges over the program's events in wire order (none on a handle with no program; EventAt cannot fail
// for an index below NEvents).
func (r *Runtime) Defs() iter.Seq2[int, Def] {
	return func(yield func(int, Def) bool) {
		n, err := r.NEvents()
		if err != nil {
			return
		}
		for i := 0; i < n; i++ {
			d, err := r.EventAt(i)
			if err != nil || !yield(i, d) {
				return
			}
		}
	}
}

// StageNames are the stage names by index and the initial stage's index.
func (r *Runtime) StageNames() ([]string, int, error) {
	var p **C.char
	var n C.size_t
	var init C.int
	if err := r.check(C.metis_rt_stages(r.p, &p, &n, &init)); err != nil {
		return nil, 0, err
	}
	return goStrings(p, n), int(init), nil
}

// InitCounts is the program's initial counts (its I record), sorted by atom name.
func (r *Runtime) InitCounts() ([]Count, error) {
	var p *C.metis_rt_atom_count
	var n C.size_t
	if err := r.check(C.metis_rt_init(r.p, &p, &n)); err != nil {
		return nil, err
	}
	return r.atomCounts(p, n, make([]Count, int(n)))
}

// Ports are the program's ports of one kind (in, out, guard or weight): its B manifest.
func (r *Runtime) Ports(kind string) ([]string, error) {
	ck := C.CString(kind)
	defer C.free(unsafe.Pointer(ck))
	var p **C.char
	var n C.size_t
	if err := r.check(C.metis_rt_ports(r.p, ck, &p, &n)); err != nil {
		return nil, err
	}
	return goStrings(p, n), nil
}

// ProgramKey is metispy's program_key of the program grounded at (stage, counts). The runtime hashes the
// canonical body once per load and keeps only its digest.
func (r *Runtime) ProgramKey(stage string, counts map[string]int) (string, error) {
	cs := C.CString(stage)
	defer C.free(unsafe.Pointer(cs))
	n := len(counts)
	arr := (*C.metis_rt_count)(C.malloc(C.size_t(max(n, 1)) * C.size_t(unsafe.Sizeof(C.metis_rt_count{}))))
	defer C.free(unsafe.Pointer(arr))
	cc := unsafe.Slice(arr, max(n, 1))
	i := 0
	for a, c := range counts {
		cc[i] = C.metis_rt_count{atom: C.CString(a), n: C.int(c)}
		i++
	}
	defer func() {
		for _, c := range cc[:n] {
			C.free(unsafe.Pointer(c.atom))
		}
	}()
	var key [65]C.char
	if err := r.check(C.metis_rt_program_key(r.p, cs, arr, C.size_t(n), &key[0])); err != nil {
		return "", err
	}
	return C.GoString(&key[0]), nil
}

// BundleKey is the program's key at its #init: the bundle key a sidecar carries.
func (r *Runtime) BundleKey() (string, error) {
	var key [65]C.char
	if err := r.check(C.metis_rt_program_key(r.p, nil, nil, 0, &key[0])); err != nil {
		return "", err
	}
	return C.GoString(&key[0]), nil
}

func goStrings(p **C.char, n C.size_t) []string {
	if n == 0 {
		return nil
	}
	out := make([]string, int(n))
	for i, s := range unsafe.Slice(p, int(n)) {
		out[i] = C.GoString(s)
	}
	return out
}
