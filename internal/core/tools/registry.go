package tools

// Registry is an ordered set of tools.
type Registry struct {
	m     map[string]Tool
	order []string
}

// New returns an empty registry.
func New() *Registry { return &Registry{m: make(map[string]Tool)} }

// Register adds a tool and panics on a duplicate name (a programming error).
func (r *Registry) Register(t Tool) {
	name := t.Name()
	if _, ok := r.m[name]; ok {
		panic("tools: duplicate tool " + name)
	}
	r.m[name] = t
	r.order = append(r.order, name)
}

// Get returns a tool by dotted name.
func (r *Registry) Get(name string) (Tool, bool) {
	t, ok := r.m[name]
	return t, ok
}

// Names returns tool names in registration order.
func (r *Registry) Names() []string {
	return append([]string(nil), r.order...)
}
