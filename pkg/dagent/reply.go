package dagent

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// The generic reply (py reply.py, DESIGN v3 "In: the generic reply"): one
// shape for every domain and kind — {domain, kind, ref, text, voice} + the
// kind's own fields, in the table's order; a field that does not apply is
// left out, never null (a refusal's blocker excepted: null is information).

var replyBase = []string{"ref", "text", "voice"}

var replyKinds = map[string][]string{
	"result":     {"id", "status", "reason", "alternatives", "blocker"},
	"read":       {"tool", "output"},
	"event":      {"counts", "status", "reason"},        // status: a not-done outcome no request asked for
	"quiescence": {"goal_pending", "over", "unsettled"}, // unsettled: the beat stopped at its step cap
	"surprise":   {"record", "difference", "cards"},
	"notice":     {"record", "card", "move"},
	"error":      {"id", "error"},
	"consult":    {"id", "answer_kind", "cause", "resource", "evidence", "calls"},
	"ports":      {"world", "pairs", "reports", "handles", "held", "host"},
	"trace":      {"beat", "fired", "more", "narrated", "consults", "reads", "world", "records"},
	"reloaded":   {"key"},
	"taken":      {"id", "n"}, // a live session took do-lines as one row (take)
	"added":      {"key"},
}

var replyStatus = map[string]bool{"accepted": true, "admitted": true, "admitted+notice": true,
	"applied": true, "done": true, "refused": true, "expired": true, "progress": true,
	"failed": true, "cancelled": true}

// notDone are the outcomes that say what was not done: an event that produces one, answering no request, carries it
// as its status (py reply.NOT_DONE).
var notDone = map[string]bool{"refused": true, "failed": true, "expired": true, "cancelled": true}

var answerKinds = map[string]bool{"explains": true, "missing": true, "noise": true,
	"unexplained": true, "answer": true}

// Reply is one generic reply: its fields in the table's order.
type Reply struct {
	Keys []string
	Vals map[string]any
}

// F is a reply's fields as given (nil values are left out).
type F map[string]any

// Absent marks a field given as python's None that must still be written
// (a refusal's blocker): use nil in F and BlockerNull.
const blockerKey = "blocker"

// NewReply is py's reply(): unknown kinds, fields or statuses panic (a bug
// in the agent, as py raises).
func NewReply(domain, kind string, f F) Reply {
	fields, ok := replyKinds[kind]
	if !ok {
		panic(fmt.Sprintf("reply: no kind %q", kind))
	}
	allowed := map[string]bool{}
	for _, k := range append(append([]string{}, replyBase...), fields...) {
		allowed[k] = true
	}
	for k := range f {
		if !allowed[k] {
			panic(fmt.Sprintf("reply: %s has no field %q", kind, k))
		}
	}
	if kind == "result" && !replyStatus[fmt.Sprint(f["status"])] {
		panic(fmt.Sprintf("reply: no status %v", f["status"]))
	}
	if st, ok := f["status"]; ok && kind == "event" && st != nil && !notDone[fmt.Sprint(st)] {
		panic(fmt.Sprintf("reply: an event's status is a not-done outcome, not %v", st))
	}
	if kind == "consult" && !answerKinds[fmt.Sprint(f["answer_kind"])] {
		panic(fmt.Sprintf("reply: no answer_kind %v", f["answer_kind"]))
	}
	r := Reply{Keys: []string{"domain", "kind"}, Vals: map[string]any{"domain": domain, "kind": kind}}
	for _, k := range append(append([]string{}, replyBase...), fields...) {
		v, given := f[k]
		if given && v != nil {
			r.Keys = append(r.Keys, k)
			r.Vals[k] = v
		} else if given && k == blockerKey && kind == "result" && f["status"] == "refused" {
			r.Keys = append(r.Keys, k)
			r.Vals[k] = nil
		}
	}
	return r
}

// Get is a field's value.
func (r Reply) Get(k string) any { return r.Vals[k] }

// Set sets a field (appended when new).
func (r *Reply) Set(k string, v any) {
	if _, ok := r.Vals[k]; !ok {
		r.Keys = append(r.Keys, k)
	}
	r.Vals[k] = v
}

// MarshalJSON writes the fields in order.
func (r Reply) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, k := range r.Keys {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		b.Write(kb)
		b.WriteByte(':')
		vb, err := json.Marshal(r.Vals[k])
		if err != nil {
			return nil, err
		}
		b.Write(vb)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}

// ref is the replies' {seq, beat, event, run} (event left out when ""; run, the shell's run id, when set: seq is a
// row number in that run only, so a reference to a row names its run).
func ref(seq, beat int, event string, run string) Ordered {
	o := Ordered{}.With("seq", seq).With("beat", beat)
	if event != "" {
		o = o.With("event", event)
	}
	if run != "" {
		o = o.With("run", run)
	}
	return o
}

// Ordered is a JSON object with its keys in insertion order (py dicts).
type Ordered struct {
	kvs []orderedKV // in insertion order; a few keys, so a scan beats a map
}

type orderedKV struct {
	k string
	v any
}

// With is o with k set (appended when new; in place when there). o itself is
// unchanged: one copy of its pairs, where a map was copied whole for each key.
func (o Ordered) With(k string, v any) Ordered {
	n := make([]orderedKV, len(o.kvs), len(o.kvs)+1)
	copy(n, o.kvs)
	for i := range n {
		if n[i].k == k {
			n[i].v = v
			return Ordered{n}
		}
	}
	return Ordered{append(n, orderedKV{k, v})}
}

func (o Ordered) MarshalJSON() ([]byte, error) {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, kv := range o.kvs {
		if i > 0 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(kv.k)
		b.Write(kb)
		b.WriteByte(':')
		vb, err := json.Marshal(kv.v)
		if err != nil {
			return nil, err
		}
		b.Write(vb)
	}
	b.WriteByte('}')
	return b.Bytes(), nil
}
