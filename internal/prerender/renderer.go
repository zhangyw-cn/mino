package prerender

// Renderer turns a source file into a sanitized HTML fragment.
type Renderer interface {
	ID() string
	CanHandle(rel string) bool
	Render(src []byte) (string, error)
}

// Registry selects a Renderer by relative path.
type Registry struct {
	renderers []Renderer
}

func NewRegistry(rs ...Renderer) *Registry {
	return &Registry{renderers: append([]Renderer(nil), rs...)}
}

// For returns the first renderer that can handle rel, or nil.
func (r *Registry) For(rel string) Renderer {
	for _, ren := range r.renderers {
		if ren.CanHandle(rel) {
			return ren
		}
	}
	return nil
}
