package host

import sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"

// SemWorld is the semantic world a host reads its domain through (nina-split step 2b, 2026-12-22): a semworld
// domain that takes every event (Take) and says its checkpoint (Hash), with its world of beliefs and its board.
// The runtime names no domain: a domain registers its world (pkg/hostkit), a home's in nina-home, a cabin's in its
// own repository.
type SemWorld interface {
	sw.Domain
	World() *sw.World
	Board() *sw.Board
}
