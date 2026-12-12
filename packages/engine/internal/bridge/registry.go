package bridge

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"sort"
)

// Handler answers one call with the raw JSON params. Errors that are
// *Error keep their JSON-RPC code; any other error is CodeInternal.
type Handler func(ctx context.Context, params json.RawMessage) (any, error)

// Method is one Hub API method: `namespace.method`, its handler, and what
// the golden contract file needs to describe it.
type Method struct {
	Name string
	// Read marks methods without side effects. The e2e smoke test calls
	// every read method; write methods are left alone.
	Read bool
	// Example is the method's example params, recorded in the golden
	// contract file. It is nil for methods without params.
	Example any
	Handle  Handler
}

// Registry maps method names to handlers. Adding a method to it is all a
// new HubService method needs on this side; the smoke test and the golden
// contract pick it up from here.
type Registry struct {
	methods map[string]Method
}

// NewRegistry returns an empty Registry.
func NewRegistry() *Registry {
	return &Registry{methods: map[string]Method{}}
}

// Add registers one method, replacing any method of the same name.
func (r *Registry) Add(m Method) {
	if r.methods == nil {
		r.methods = map[string]Method{}
	}
	r.methods[m.Name] = m
}

// Lookup finds a method by name.
func (r *Registry) Lookup(name string) (Method, bool) {
	m, ok := r.methods[name]
	return m, ok
}

// Methods returns every registered method, sorted by name.
func (r *Registry) Methods() []Method {
	out := make([]Method, 0, len(r.methods))
	for _, m := range r.methods {
		out = append(out, m)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

// Declare registers a method whose params decode into P and whose result
// encodes from R. example is recorded as the golden contract file's
// params. Params that are not valid JSON of P are refused as CodeParams.
func Declare[P, R any](r *Registry, name string, read bool, example P, call func(context.Context, P) (R, error)) {
	r.Add(Method{
		Name:    name,
		Read:    read,
		Example: example,
		Handle: func(ctx context.Context, params json.RawMessage) (any, error) {
			var p P
			if err := decode(params, &p); err != nil {
				return nil, &Error{Code: CodeParams, Message: fmt.Sprintf("%s: %v", name, err)}
			}
			return call(ctx, p)
		},
	})
}

// DeclareVoid registers a method without params. Anything but absent,
// null or empty-object params is refused as CodeParams.
func DeclareVoid[R any](r *Registry, name string, read bool, call func(context.Context) (R, error)) {
	r.Add(Method{
		Name: name,
		Read: read,
		Handle: func(ctx context.Context, params json.RawMessage) (any, error) {
			var p struct{}
			if err := decode(params, &p); err != nil {
				return nil, &Error{Code: CodeParams, Message: fmt.Sprintf("%s: %v", name, err)}
			}
			return call(ctx)
		},
	})
}

// decode unmarshals params into dst, refusing unknown fields. Absent,
// null params leave the zero value: the Hub's no-param methods send none.
func decode(params json.RawMessage, dst any) error {
	if len(params) == 0 || string(params) == "null" {
		return nil
	}
	dec := json.NewDecoder(bytes.NewReader(params))
	dec.DisallowUnknownFields()
	return dec.Decode(dst)
}
