// Package plugin is the pack seam (L4) — docs/02-DELIVERABLES.md §D-L4, docs/01 §4. It is the last
// tier and the boundary between the reusable core (L0–L3 + spine) and a domain pack. A pack ships a
// Manifest declaring its capabilities (from L1's closed vocabulary), its data scopes, and its tools;
// Load populates L3.2's tool registry FROM that manifest and returns the pack's Grant (L4.2).
//
// Implemented to gates/L4/CONTRACT.md, which was frozen without reading this file.
//
// The disease this unit invites (docs/04 #3): a manifest is declarative data, so "populate the
// registry from a manifest" re-creates SeedTools — v1's catalogue of seven tool NAMES shown to the
// operator with no handlers behind them. L3.2 made a handler-less agent.Tool unconstructable one
// layer down; this seam holds that door shut. AddTool takes an agent.Tool — never a name — and an
// agent.Tool cannot exist without a handler (agent.NewTool). There is no AddToolByName, no second
// catalogue: Tools() derives from what was actually added, and Load registers exactly those.
package plugin

import (
	"fmt"

	"brain/services/agent"
	"brain/services/router"
)

// DataScope — the stores a pack may touch, and how. docs/01 §7 · docs/02 L2.2: the corpus is
// read-mostly and the running system NEVER writes it; the record is append-only. The closed set
// below has CorpusRead but DELIBERATELY NO CorpusWrite — a pack that could be granted corpus-write is
// the L2.2 invariant defeated at the plugin layer, so the scope does not exist to be granted (docs/04
// shape: absence is the only honest representation of absence). See gate G-L4.2c.
type DataScope string

const (
	CorpusRead   DataScope = "corpus:read"
	RecordRead   DataScope = "record:read"
	RecordAppend DataScope = "record:append"
	// No CorpusWrite. Its absence is load-bearing — see G-L4.2c. validScopes below is the runtime
	// mirror: a DataScope built by a string cast off this set (the one escape hatch the missing const
	// cannot close) is refused at Load, so corpus-write cannot re-enter via plugin.DataScope("corpus:write").
)

// validScopes is the closed data-scope vocabulary — the exact three consts above and no more. It
// backs the fail-closed scope check in Load: the missing CorpusWrite const stops the pack API from
// NAMING corpus-write, and this set stops a raw string cast from smuggling it in anyway.
var validScopes = map[DataScope]bool{
	CorpusRead:   true,
	RecordRead:   true,
	RecordAppend: true,
}

// validCaps is the closed capability vocabulary — router's canonical six (docs/01 §2.2). router.
// Capability is a string type, so router.Capability("teleport") compiles; this set makes the runtime
// check real, not decorative (docs/04 #7/#10). It is the single source, keyed off the router consts
// so a change there is a change here.
var validCaps = map[router.Capability]bool{
	router.Reason: true,
	router.Code:   true,
	router.Embed:  true,
	router.Rerank: true,
	router.Guard:  true,
	router.ASR:    true,
}

// Manifest is a pack's declared contract. Its fields are unexported: NewManifest + AddTool are the
// only doors, so a struct literal from another package cannot forge one, and a tool cannot enter
// except as a constructed agent.Tool (docs/04 #3: SeedTools reborn as a manifest, made unconstructable).
type Manifest struct {
	pack   string
	caps   []router.Capability
	scopes []DataScope
	tools  []agent.Tool
}

// NewManifest names the pack and declares the capabilities and data scopes it is scoped to. The
// declaration is VALIDATED at Load, not here — Load is the one enforcement door, so the gate runs the
// shipped path rather than a fixture's (docs/04 #13). caps/scopes are copied so a later mutation of
// the caller's slice cannot re-scope a manifest after the fact.
func NewManifest(pack string, caps []router.Capability, scopes []DataScope) *Manifest {
	m := &Manifest{pack: pack}
	m.caps = append(m.caps, caps...)
	m.scopes = append(m.scopes, scopes...)
	return m
}

// AddTool appends a constructed tool and returns the manifest for chaining. It takes an agent.Tool —
// NEVER a name string, so AddTool("run_analysis") is a build error (G-L4.1b), the same door as
// agent.NewTool one layer down. A tool with no handler cannot be an agent.Tool, so it cannot be added.
func (m *Manifest) AddTool(t agent.Tool) *Manifest {
	m.tools = append(m.tools, t)
	return m
}

// Pack is the pack name as declared.
func (m *Manifest) Pack() string { return m.pack }

// Tools returns the tools actually added — the ONE source. There is no separate name catalogue to
// drift from it (docs/04 #3). The slice is a copy so a caller cannot mutate the manifest's backing.
func (m *Manifest) Tools() []agent.Tool {
	out := make([]agent.Tool, len(m.tools))
	copy(out, m.tools)
	return out
}

// Load populates the registry FROM the manifest and returns the pack's Grant (L4.2). It refuses, and
// on ANY refusal registers NOTHING — validate-then-register, all-or-nothing (docs/04 #14: a partial
// population reported by a returned error is silent loss). The refusals:
//
//   - a manifest with ZERO tools — an all-declaration, no-tool pack is a capability surface with
//     nothing behind it (docs/04 #6: verifying/loading an empty set must fail, never pass);
//   - a declared capability outside router's closed vocabulary (docs/04 #7/#10);
//   - a declared data scope outside the closed vocabulary — including a corpus-write built by a raw
//     string cast (docs/04 #4 / L2.2: the const's absence, defended at the door);
//   - a tool whose name collides with one already registered, or with another tool in the SAME
//     manifest — inheriting agent.Register's duplicate refusal at the pack boundary.
//
// The collision check runs over the WHOLE manifest before any Register, so a manifest that adds a
// fresh tool and then a colliding one leaves the registry exactly as it was — the fresh tool does not
// leak in (G-L4.1d). On success every tool the pack advertised is invokable through r, and r.Names()
// derives from the handler map (L3.2), never from the manifest text.
func Load(m *Manifest, r *agent.ToolRegistry) (*Grant, error) {
	if m == nil {
		return nil, fmt.Errorf("plugin: nil manifest")
	}
	if r == nil {
		return nil, fmt.Errorf("plugin: nil registry")
	}

	// docs/04 #6 — an empty pack is a name pointing at nothing.
	if len(m.tools) == 0 {
		return nil, fmt.Errorf("plugin: pack %q declares no tools — an all-declaration, no-tool pack is an "+
			"empty set reported as loaded (docs/04 #6)", m.pack)
	}

	// docs/04 #7/#10 — a capability off router's closed set is the stringly-typed hole. Fail closed.
	for _, c := range m.caps {
		if !validCaps[c] {
			return nil, fmt.Errorf("plugin: pack %q declares capability %q, which is outside router's closed "+
				"vocabulary (docs/04 #7/#10; docs/01 §4 [MEASURED])", m.pack, c)
		}
	}

	// docs/04 #4 / L2.2 — a scope off the closed set (corpus-write via a string cast is the case that
	// matters) is refused at the door, so the missing const cannot be routed around.
	for _, s := range m.scopes {
		if !validScopes[s] {
			return nil, fmt.Errorf("plugin: pack %q declares data scope %q, which is outside the closed scope "+
				"vocabulary — the corpus is never writable by the running system (docs/02 L2.2)", m.pack, s)
		}
	}

	// Validate the WHOLE tool set against the registry AND itself before touching the registry, so a
	// failure leaves it unchanged (docs/04 #14). agent.Register is the only mutation and it runs only
	// after every name has cleared.
	seen := map[string]bool{}
	for _, t := range m.tools {
		name := t.Name()
		if seen[name] {
			return nil, fmt.Errorf("plugin: pack %q declares tool %q twice — the manifest itself carries a "+
				"duplicate; registering nothing (docs/04 #14)", m.pack, name)
		}
		seen[name] = true
		if _, dup := r.Lookup(name); dup {
			return nil, fmt.Errorf("plugin: pack %q tool %q collides with an already-registered tool — the "+
				"manifest boundary inherits Register's duplicate refusal; registering nothing (docs/04 #14)",
				m.pack, name)
		}
	}

	// Every name cleared — now register. A Register error here would be a concurrent racer beating the
	// pre-check; surface it rather than swallow it, and it is still all-or-nothing per tool.
	for _, t := range m.tools {
		if err := r.Register(t); err != nil {
			return nil, fmt.Errorf("plugin: pack %q: registering tool %q: %w", m.pack, t.Name(), err)
		}
	}

	return newGrant(m), nil
}
