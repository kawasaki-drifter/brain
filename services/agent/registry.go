// Package agent is the thin agent loop (L3.1) and its tool registry (L3.2) —
// docs/02-DELIVERABLES.md §D-L3. It talks only to the L1 capability API (the Model interface) and
// owns nothing above it (docs/01 §4). Go, no framework (docs/02 L3.1).
//
// Implemented to gates/L3/CONTRACT.md, which was written without reading this file.
//
// The registry here is D0.5's registration primitive one layer up: a Tool carries a typed schema
// (name + description) a capability.Handler does not, so it is its own type — but the invariant is
// the same and load-bearing (docs/04 #3): a name enters the map ONLY with a handler behind it, and
// Names() derives from that one map. v1's SeedTools was a second list and shipped seven names with
// no handlers (query_corpus, list_tracks, bearing_range, get_correlations, run_analysis,
// snapshot_to_library, run_repair_playbook); every one of those is unconstructable here.
package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
)

// ToolHandler does the work. There is no tool without one.
type ToolHandler func(ctx context.Context, args []byte) (result []byte, err error)

// Tool has ONLY unexported fields, so a struct literal from another package cannot set a handler —
// NewTool is the only door (same shape as capability.Capability). Narrow, not absent: Go cannot make
// a nil func a compile error, so the constructor and Register both refuse a handler-less tool.
type Tool struct {
	name        string
	description string
	handler     ToolHandler
}

// NewTool is the only constructor. h is positional and required — NewTool("x","desc") is a compile
// error (docs/04 #3, gate G-L3.2a) — and a nil handler is refused HERE, at construction: a tool with
// no handler is a name pointing at nothing.
func NewTool(name, description string, h ToolHandler) (Tool, error) {
	if name == "" {
		return Tool{}, fmt.Errorf("agent: empty tool name")
	}
	if h == nil {
		return Tool{}, fmt.Errorf("agent: tool %q: nil handler — a tool without a handler is a name "+
			"pointing at nothing (docs/04 #3)", name)
	}
	return Tool{name: name, description: description, handler: h}, nil
}

// Name is the typed metadata a schema is keyed on.
func (t Tool) Name() string { return t.name }

// Description is the typed metadata a schema is built from.
func (t Tool) Description() string { return t.description }

// ToolSchema is a tool's JSON-schema `parameters` object -- raw JSON, never re-marshalled through a
// typed struct this package would have to keep in lock-step with every tool's own, differently-shaped
// args.
type ToolSchema = json.RawMessage

// ToolRegistry holds the registered tools. There is no name-only path in.
type ToolRegistry struct {
	mu      sync.Mutex
	tools   map[string]Tool
	schemas map[string]ToolSchema
}

// NewToolRegistry returns an empty registry.
func NewToolRegistry() *ToolRegistry {
	return &ToolRegistry{tools: map[string]Tool{}, schemas: map[string]ToolSchema{}}
}

// Register takes a Tool — never a name. The zero value (nil handler) is refused: unexported fields
// make NewTool the only door, and a registerable zero value would be a second entrance around it. A
// duplicate name is refused — a live name silently rebinding to a new handler is the drift the single
// map exists to prevent.
func (r *ToolRegistry) Register(t Tool) error {
	if t.handler == nil {
		return fmt.Errorf("agent: refusing a tool with no handler — construct it with NewTool")
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, dup := r.tools[t.name]; dup {
		return fmt.Errorf("agent: tool %q already registered", t.name)
	}
	r.tools[t.name] = t
	return nil
}

// RegisterWithSchema registers t exactly as Register does (the same duplicate-name and nil-handler
// refusals), and additionally records schema, keyed by t.Name(). schema must be non-empty,
// well-formed JSON -- narrow, not absent, the same door NewTool's own nil-handler refusal already
// uses: a tool registered through THIS door always has a real schema to export, never a universal
// placeholder. Register (unchanged) stays the door for a caller that has no schema to give.
func (r *ToolRegistry) RegisterWithSchema(t Tool, schema ToolSchema) error {
	if len(schema) == 0 {
		return fmt.Errorf("agent: tool %q: empty schema -- a tool registered through RegisterWithSchema "+
			"must carry a real JSON-schema parameters object", t.name)
	}
	if !json.Valid(schema) {
		return fmt.Errorf("agent: tool %q: schema is not well-formed JSON", t.name)
	}
	if err := r.Register(t); err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.schemas[t.name] = schema
	return nil
}

// Schema returns the JSON-schema `parameters` object recorded for name via RegisterWithSchema, and
// whether one was recorded -- false for a name registered through plain Register, or never
// registered at all. The caller decides what a missing schema means; this registry only reports
// presence.
func (r *ToolRegistry) Schema(name string) (schema ToolSchema, ok bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	schema, ok = r.schemas[name]
	return schema, ok
}

// Names is DERIVED from the registration map — there is no second list to drift from it. Every name
// it returns resolves to an invokable handler (Register is the only way a name enters the map, and it
// refuses a handler-less tool), so no name here is a phantom (docs/04 #3, #11, #12).
func (r *ToolRegistry) Names() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]string, 0, len(r.tools))
	for n := range r.tools {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Lookup reports whether a name is registered and returns its Tool.
func (r *ToolRegistry) Lookup(name string) (Tool, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.tools[name]
	return t, ok
}

// Invoke runs a registered tool. An unregistered name is an error — never a silent no-op that lets a
// phantom "succeed": a tool the operator never built must announce its absence, not run to success.
func (r *ToolRegistry) Invoke(ctx context.Context, name string, args []byte) ([]byte, error) {
	r.mu.Lock()
	t, ok := r.tools[name]
	r.mu.Unlock()
	if !ok {
		return nil, fmt.Errorf("agent: tool %q not registered", name)
	}
	return t.handler(ctx, args)
}
