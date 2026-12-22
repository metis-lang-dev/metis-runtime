// Package hostkit is the runtime's host API for a domain the runtime does not hold (nina-split step 8b, 2026-12-22:
// "we dont need nina logic in toolchain repo"). A product writes its domain's hosts and its world against it, in its
// own module, and registers them from an init behind a blank import: Register for each package's host,
// RegisterWorld for the process's one world. The composition host (pkg/metishome, pkg/dagent) then runs them as it
// runs the toolchain's own demo domains (the dog, the plant, the kitchen pair).
package hostkit

import (
	"github.com/metis-lang-dev/metis-runtime/internal/host"
	"github.com/metis-lang-dev/metis-runtime/internal/rt"
	"github.com/metis-lang-dev/metis-runtime/pkg/dagent"
)

type (
	// Host is a package's host: its TIME, OUTPUT and SENSOR faces and its JSON env.
	Host = rt.Host
	// WeightFunc prices a weight port's atom on the program's counts; Counts are those counts.
	WeightFunc = rt.WeightFunc
	Counts     = rt.Counts
	// Due is a do-line the world owes at a beat.
	Due = host.Due
	// Tables are a domain host's word tables (outcomes, pairs, words, keys, standing).
	Tables = host.Tables
	// MemEnv is the env a pair of hosts share (nil for a lone host); Shared is what the process's hosts share: the
	// catalog root, the semantic world and its writer, the devices, the clock, the one world.
	MemEnv = host.MemEnv
	Shared = host.Shared
	// Device carries a command to the devices.
	Device = host.Device
	// SemWorld is a semantic world a host reads its domain through; Sem is that world as a host reads and writes it.
	SemWorld = host.SemWorld
	Sem      = host.Sem
	// World is the process's one world as the composition host sees it; WorldKind is how a domain makes it.
	World     = host.World
	WorldKind = host.WorldKind
	// HostEntry is a package's host as the composition host builds it.
	HostEntry = dagent.HostEntry
)

// Now is the world's clock: Unix seconds.
func Now() float64 { return host.Now() }

// NewSem is a host's view of the semantic world w.
func NewSem(w SemWorld) *Sem { return host.NewSem(w) }

// Register puts a package's host under NAME. The last registration wins.
func Register(name string, e HostEntry) { dagent.Register(name, e) }

// RegisterWorld makes K the process's kind of world. The last registration wins.
func RegisterWorld(k WorldKind) { host.RegisterWorld(k) }

// ErrNoWorld: no kind of world is registered.
var ErrNoWorld = host.ErrNoWorld
