package host

import sw "github.com/metis-lang-dev/metis-worlds/libs/semantic-world/go/semworld"

// SemWorld is the semantic world a host reads its domain through (nina-split step 2b, 2026-12-22): a semworld
// domain that takes every event (Take) and says its checkpoint (Hash), with its world of beliefs and its board.
// The runtime names no domain: a home's world (metis-worlds home, through pkg/homeworld) is one, and a cabin's
// would be another.
type SemWorld interface {
	sw.Domain
	World() *sw.World
	Board() *sw.Board
}

// FamilyWorld is a SemWorld that has a home's families: what the home host's families read from (Read). A world
// without them leaves the host's families as they are.
type FamilyWorld interface {
	SemWorld
	Families() Families
}

// Families is a home's families as its world believes them: a device is ok when it is there, reachable and read.
type Families struct {
	Lights   map[string]FamilyLight
	Units    map[string]FamilyUnit
	TVs      map[string]FamilyTV
	IRReady  bool
	Presence map[string]string // "" unsensed | occupied | empty
	Climate  map[string]*FamilyClimate
	SunUp    bool
}

type FamilyLight struct{ Lit, OK bool }

type FamilyUnit struct {
	Running        bool
	Preset         string
	Heater, Winter bool
	OK             bool
	Outside        *float64
}

type FamilyTV struct{ On, OK bool }

type FamilyClimate struct {
	C  float64
	RH *float64
}
