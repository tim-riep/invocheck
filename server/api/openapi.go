package api

import (
	_ "embed"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"

	"gopkg.in/yaml.v3"
)

// OpenAPI is the OpenAPI 3.1 description of the API (openapi.yaml). The
// paths in it are below the tenant's prefix, as the patterns of Routes.
//
//go:embed openapi.yaml
var OpenAPI []byte

// SpecPath is where the server serves OpenAPI, on every host and outside
// any tenant (no slug contains a dot, so it cannot collide with one).
const SpecPath = "/openapi.yaml"

// SpecHandler serves OpenAPI as YAML, without authentication: the
// description holds nothing of a tenant.
func SpecHandler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		h := w.Header()
		h.Set("Content-Type", "application/yaml; charset=utf-8")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Cache-Control", "public, max-age=3600")
		h.Set("Access-Control-Allow-Origin", "*")
		w.WriteHeader(http.StatusOK)
		if r.Method == http.MethodGet {
			w.Write(OpenAPI)
		}
	})
}

// Reference is OpenAPI digested for a page of people: the operations in
// the order of the description, with the references resolved.
type Reference struct {
	Title       string
	Version     string
	Description string
	Servers     []Server
	Operations  []Operation
	// Security names the ways to send the API key.
	Security []Field
}

// Server is a base URL of the API.
type Server struct {
	URL, Description string
}

// Operation is one method on one path.
type Operation struct {
	ID          string
	Method      string // GET, POST, ...
	Path        string
	Summary     string
	Description string
	Parameters  []Field
	// Body lists the media types of the request body, with its
	// description first if it has one.
	Body      []string
	Responses []Field
	// Callbacks are the requests the server sends back.
	Callbacks []Operation
}

// Field is a named item with a description: a parameter (Name, In,
// Required), a response (Name is the status) or a security scheme.
type Field struct {
	Name        string
	In          string
	Required    bool
	Description string
}

var (
	refOnce sync.Once
	ref     *Reference
	refErr  error
)

// LoadReference returns the Reference of OpenAPI; it is parsed once.
func LoadReference() (*Reference, error) {
	refOnce.Do(func() { ref, refErr = parseReference(OpenAPI) })
	return ref, refErr
}

// methods are the operations of a path item, in the order of a page.
var methods = []string{"get", "post", "put", "patch", "delete", "head", "options", "trace"}

type specDoc struct {
	Info struct {
		Title       string `yaml:"title"`
		Version     string `yaml:"version"`
		Description string `yaml:"description"`
	} `yaml:"info"`
	Servers []struct {
		URL         string `yaml:"url"`
		Description string `yaml:"description"`
	} `yaml:"servers"`
	Security   []map[string][]string `yaml:"security"`
	Paths      yaml.Node             `yaml:"paths"`
	Components struct {
		SecuritySchemes map[string]struct {
			Type        string `yaml:"type"`
			Scheme      string `yaml:"scheme"`
			Name        string `yaml:"name"`
			In          string `yaml:"in"`
			Description string `yaml:"description"`
		} `yaml:"securitySchemes"`
	} `yaml:"components"`
	root map[string]any
}

func parseReference(b []byte) (*Reference, error) {
	var d specDoc
	if err := yaml.Unmarshal(b, &d); err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(b, &d.root); err != nil {
		return nil, err
	}
	r := &Reference{Title: d.Info.Title, Version: d.Info.Version, Description: d.Info.Description}
	for _, s := range d.Servers {
		r.Servers = append(r.Servers, Server{URL: s.URL, Description: s.Description})
	}
	// The schemes in the order of the document's security, which the
	// description lists the preferred first in.
	for _, alt := range d.Security {
		var n string
		for n = range alt {
		}
		s, ok := d.Components.SecuritySchemes[n]
		if !ok {
			return nil, fmt.Errorf("openapi: unknown security scheme %q", n)
		}
		f := Field{Name: n, In: s.In, Description: s.Description}
		if s.Type == "http" {
			f.Name, f.In = "Authorization: "+strings.ToUpper(s.Scheme[:1])+s.Scheme[1:], "header"
		} else if s.Name != "" {
			f.Name = s.Name
		}
		r.Security = append(r.Security, f)
	}
	// The paths node keeps the order of the file.
	if d.Paths.Kind != yaml.MappingNode {
		return nil, fmt.Errorf("openapi: no paths")
	}
	paths, _ := d.root["paths"].(map[string]any)
	for i := 0; i < len(d.Paths.Content); i += 2 {
		p := d.Paths.Content[i].Value
		ops, err := d.operations(p, paths[p])
		if err != nil {
			return nil, err
		}
		r.Operations = append(r.Operations, ops...)
	}
	return r, nil
}

// operations returns the operations of the path item item at path p.
func (d *specDoc) operations(p string, item any) ([]Operation, error) {
	m, ok := item.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("openapi: path %s is no object", p)
	}
	shared, err := d.params(m["parameters"])
	if err != nil {
		return nil, err
	}
	var ops []Operation
	for _, meth := range methods {
		o, ok := m[meth].(map[string]any)
		if !ok {
			continue
		}
		op := Operation{ID: str(o["operationId"]), Method: strings.ToUpper(meth), Path: p,
			Summary: str(o["summary"]), Description: str(o["description"])}
		own, err := d.params(o["parameters"])
		if err != nil {
			return nil, err
		}
		op.Parameters = append(append(op.Parameters, shared...), own...)
		if rb := o["requestBody"]; rb != nil {
			body, err := d.resolve(rb)
			if err != nil {
				return nil, err
			}
			if s := str(body["description"]); s != "" {
				op.Body = append(op.Body, s)
			}
			op.Body = append(op.Body, keys(body["content"])...)
		}
		resps, _ := o["responses"].(map[string]any)
		for _, code := range keys(resps) {
			x, err := d.resolve(resps[code])
			if err != nil {
				return nil, err
			}
			op.Responses = append(op.Responses, Field{Name: code, Description: str(x["description"])})
		}
		cbs, _ := o["callbacks"].(map[string]any)
		for _, name := range keys(cbs) {
			exprs, _ := cbs[name].(map[string]any)
			for _, expr := range keys(exprs) {
				sub, err := d.operations(expr, exprs[expr])
				if err != nil {
					return nil, err
				}
				op.Callbacks = append(op.Callbacks, sub...)
			}
		}
		ops = append(ops, op)
	}
	return ops, nil
}

func (d *specDoc) params(v any) ([]Field, error) {
	l, _ := v.([]any)
	var fs []Field
	for _, x := range l {
		p, err := d.resolve(x)
		if err != nil {
			return nil, err
		}
		req, _ := p["required"].(bool)
		fs = append(fs, Field{Name: str(p["name"]), In: str(p["in"]), Required: req, Description: str(p["description"])})
	}
	return fs, nil
}

// resolve returns the object v, or the one its $ref names (local
// references only, as in openapi.yaml).
func (d *specDoc) resolve(v any) (map[string]any, error) {
	return Resolve(d.root, v)
}

// Resolve returns v as an object, following a local $ref ("#/a/b") in
// the document root, also a chain of them.
func Resolve(root map[string]any, v any) (map[string]any, error) {
	for range 10 {
		m, ok := v.(map[string]any)
		if !ok {
			return nil, fmt.Errorf("openapi: %v is no object", v)
		}
		r, ok := m["$ref"].(string)
		if !ok {
			return m, nil
		}
		if !strings.HasPrefix(r, "#/") {
			return nil, fmt.Errorf("openapi: reference %s is not local", r)
		}
		var cur any = root
		for _, part := range strings.Split(r[2:], "/") {
			part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
			o, ok := cur.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("openapi: reference %s does not resolve", r)
			}
			if cur, ok = o[part]; !ok {
				return nil, fmt.Errorf("openapi: reference %s does not resolve", r)
			}
		}
		v = cur
	}
	return nil, fmt.Errorf("openapi: references nest too deep")
}

func str(v any) string {
	s, _ := v.(string)
	return strings.TrimSpace(s)
}

// keys returns the keys of an object, sorted.
func keys(v any) []string {
	m, _ := v.(map[string]any)
	ks := make([]string, 0, len(m))
	for k := range m {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}
