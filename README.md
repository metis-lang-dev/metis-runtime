# metis-runtime

The Metis rules runtime in Go: a certified Metis image loaded over the runtime's C ABI, driven beat by beat, with its
hosts and the home's rule engine as a library. It is what an application embeds to let Metis decide.

| package | what |
| --- | --- |
| `pkg/metishome` | the composition host as a library: a composition's members, their cards (tools) and hosts, the director, on the world a domain registers |
| `pkg/hostkit` | the host API for a domain the runtime does not hold: a product writes its domain's hosts and world against it and registers them (Nina's home: [nina-home](https://github.com/nina-ai-dev/nina-home)) |
| `pkg/ontolink` | the ontology director gate, and a plugin's rules installed as their own image beside the host's |
| `pkg/portlink` | the link between separately certified images in one process |
| `pkg/dagent` | the per-domain rule driver: beats, firing, outcomes |
| `pkg/catalog` | reads metis-catalog's domain packages |
| `pkg/repltools` | an artifact's tools table |
| `internal/rt` | the runtime over cgo (metis-lang's `libmetis_rt`, `runtime/c/metis_rt.h`; `docs/RUNTIME-BINDING.md`) |
| `internal/host` | the catalog domains' hosts in Go |

Split out of [metis-agent](https://github.com/metis-lang-dev/metis-agent) on 2026-12-04, with its history
(`metis-agent docs/PLAN-SPLIT.md`). metis-agent keeps the small-model agent (llama.cpp, its narrator and console) and
depends on this module. The language and its compiler are [metis-lang](https://github.com/metis-lang-dev/metis-lang).

## Build and test

cgo needs metis-lang's runtime: clone it beside this repository and build it, then

    M=../metis-lang
    export CGO_CFLAGS="-I$M/runtime/c" CGO_LDFLAGS="-L<dir of libmetis_rt> -Wl,-rpath,<same>" METISC=$M/src/metisc
    go test ./...

Some tests read sibling checkouts (metis-catalog, metispy, metis-worlds, metis-agent's `py/`) and skip or fail
without them.
