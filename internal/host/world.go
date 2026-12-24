package host

import (
	"errors"
	"sync"
)

// World is the process's one world as the composition host sees it, whatever its domain (nina-split step 8b,
// 2026-12-22: the runtime knows no domain; a home's world is nina-home's). The domain's hosts read it their own way;
// the composition host only beats it, says what backs it, and reaches its semantic world.
type World interface {
	// Backend names what the world is read through (the semantic world, a domain's own polling, a simulation)
	Backend() string
	// NextBeat: the service's next beat (the hosts read the world once a beat)
	NextBeat()
	// SetComposed: the packages run as one composition under the director, which routes a scene's wishes
	SetComposed(bool)
	// Sem is the world's semantic world (nil: it is not read through one)
	Sem() *Sem
}

// WorldKind is how a domain makes its world and what the composition host needs of it before any host is built.
type WorldKind struct {
	// Name: the domain (for messages)
	Name string
	// Open makes the process's world from the shared state (its Root, Sem, Apply, Device, Now)
	Open func(*Shared) (World, error)
	// Files are the world's own files under the catalog root (a change to one is a change to the composition)
	Files func(root string) []string
	// Handles: the world's words for its handles, by kind (order: the handles of a kind in the world's order;
	// words: a handle's words, the first its name), for the tools' cards. ok false: the world has none at root.
	Handles func(root string) (kinds []string, order, words map[string][]string, ok bool)
	// Packages are the domain's packages: what the composition host serves when the embedding names none
	Packages []string
	// Place: the world's word for the place it is, in the sentences a model reads of its tools ("Ask the home's rule
	// engine"). Empty: "home".
	Place string
}

var (
	kindMu sync.Mutex
	kind   WorldKind
)

// RegisterWorld makes K the process's kind of world. The last registration wins: a product's (in its init, behind a
// blank import) comes after the runtime's own.
func RegisterWorld(k WorldKind) {
	kindMu.Lock()
	defer kindMu.Unlock()
	kind = k
}

// Kind is the registered kind of world (the zero WorldKind: none).
func Kind() WorldKind {
	kindMu.Lock()
	defer kindMu.Unlock()
	return kind
}

// PlaceWord is the registered world's word for its place; "home" when it says none, or when none is registered.
func PlaceWord() string {
	if p := Kind().Place; p != "" {
		return p
	}
	return "home"
}

// ErrNoWorld: no kind of world is registered; the packages run on their own hosts.
var ErrNoWorld = errors.New("no world: no domain registered its world (host.RegisterWorld)")

// World is the process's one world, made on first use by the registered kind.
func (s *Shared) World() (World, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.world != nil {
		return s.world, nil
	}
	k := Kind()
	if k.Open == nil {
		return nil, ErrNoWorld
	}
	s.mu.Unlock()
	w, err := k.Open(s)
	s.mu.Lock()
	if err != nil {
		return nil, err
	}
	if s.world == nil {
		s.world = w
	}
	return s.world, nil
}
