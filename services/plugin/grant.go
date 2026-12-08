package plugin

import "brain/services/router"

// Grant is what a loaded pack may do — the enforcement side of its manifest's declaration. It fails
// CLOSED (docs/04 #13): a capability or data scope the manifest did not declare is DENIED, including a
// valid-vocabulary capability the pack simply did not ask for (least privilege). The empty-declaration
// pack (nil caps, nil scopes) grants NOTHING — a predicate that cannot say "no" is not a predicate
// (docs/04 #8). All fields are unexported and the sets are built only by newGrant, so a Grant cannot
// be forged open from another package.
type Grant struct {
	pack   string
	caps   map[router.Capability]bool
	scopes map[DataScope]bool
}

// newGrant derives the grant from what the manifest declared — nothing wider. Called only by Load,
// after the manifest has been validated, so the sets contain only vocabulary-valid entries.
func newGrant(m *Manifest) *Grant {
	g := &Grant{
		pack:   m.pack,
		caps:   make(map[router.Capability]bool, len(m.caps)),
		scopes: make(map[DataScope]bool, len(m.scopes)),
	}
	for _, c := range m.caps {
		g.caps[c] = true
	}
	for _, s := range m.scopes {
		g.scopes[s] = true
	}
	return g
}

// Pack is the pack this grant belongs to.
func (g *Grant) Pack() string { return g.pack }

// Allows reports whether the pack may use capability c. Declared → true; anything else → false,
// INCLUDING a valid vocabulary capability the manifest did not declare (least privilege, docs/04 #13).
func (g *Grant) Allows(c router.Capability) bool { return g.caps[c] }

// MayTouch reports whether the pack may touch data scope s. Same fail-closed rule: an undeclared or
// unknown scope → false (docs/04 #8/#13).
func (g *Grant) MayTouch(s DataScope) bool { return g.scopes[s] }
