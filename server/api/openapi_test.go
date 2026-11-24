package api

import (
	"net/http"
	"net/http/httptest"
	"regexp"
	"sort"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/tim-riep/invocheck/server/jobs"
)

func specRoot(t *testing.T) map[string]any {
	t.Helper()
	var root map[string]any
	if err := yaml.Unmarshal(OpenAPI, &root); err != nil {
		t.Fatalf("openapi.yaml: %v", err)
	}
	return root
}

// TestOpenAPIRoutes checks that every route of the API's router is
// described in openapi.yaml, and that the description has no route the
// router does not serve.
func TestOpenAPIRoutes(t *testing.T) {
	root := specRoot(t)
	if v := root["openapi"]; v != "3.1.0" {
		t.Errorf("openapi: %v", v)
	}
	paths, _ := root["paths"].(map[string]any)
	described := map[string]bool{}
	for p, item := range paths {
		m, _ := item.(map[string]any)
		for _, meth := range methods {
			if _, ok := m[meth]; ok {
				described[strings.ToUpper(meth)+" "+p] = true
			}
		}
	}
	// The full router: with jobs (and so callbacks) on.
	served := map[string]bool{}
	for _, rt := range Routes(Options{Jobs: &jobs.Manager{}}) {
		served[rt] = true
	}
	if len(served) < 7 {
		t.Fatalf("only %d routes: %v", len(served), served)
	}
	for rt := range served {
		if !described[rt] {
			t.Errorf("route %s is not in openapi.yaml", rt)
		}
	}
	for rt := range described {
		if !served[rt] {
			t.Errorf("openapi.yaml describes %s, which the router does not serve", rt)
		}
	}
}

// TestOpenAPIWellFormed checks what a generator of clients relies on:
// every reference resolves, operation ids are unique, every operation
// has a summary and responses, and every path parameter is declared.
func TestOpenAPIWellFormed(t *testing.T) {
	root := specRoot(t)
	var walk func(path string, v any)
	walk = func(path string, v any) {
		switch x := v.(type) {
		case map[string]any:
			if _, ok := x["$ref"]; ok {
				if _, err := Resolve(root, x); err != nil {
					t.Errorf("%s: %v", path, err)
				}
			}
			for k, c := range x {
				walk(path+"/"+k, c)
			}
		case []any:
			for _, c := range x {
				walk(path+"[]", c)
			}
		}
	}
	walk("#", root)

	ids := map[string]string{}
	wild := regexp.MustCompile(`\{([a-z_]+)\}`)
	paths, _ := root["paths"].(map[string]any)
	for p, item := range paths {
		m, _ := item.(map[string]any)
		for _, meth := range methods {
			o, ok := m[meth].(map[string]any)
			if !ok {
				continue
			}
			where := strings.ToUpper(meth) + " " + p
			id := str(o["operationId"])
			if id == "" {
				t.Errorf("%s: no operationId", where)
			} else if prev, dup := ids[id]; dup {
				t.Errorf("%s: operationId %s also on %s", where, id, prev)
			}
			ids[id] = where
			if str(o["summary"]) == "" {
				t.Errorf("%s: no summary", where)
			}
			resps, _ := o["responses"].(map[string]any)
			ok2xx := false
			for code := range resps {
				ok2xx = ok2xx || strings.HasPrefix(code, "2")
			}
			if !ok2xx {
				t.Errorf("%s: no 2xx response", where)
			}
			if _, ok := resps["401"]; !ok {
				t.Errorf("%s: no 401 response", where)
			}
			declared := map[string]bool{}
			for _, ps := range []any{m["parameters"], o["parameters"]} {
				l, _ := ps.([]any)
				for _, x := range l {
					pm, err := Resolve(root, x)
					if err != nil {
						continue // reported by the walk
					}
					if pm["in"] == "path" {
						declared[str(pm["name"])] = true
						if pm["required"] != true {
							t.Errorf("%s: path parameter %s not required", where, pm["name"])
						}
					}
				}
			}
			for _, w := range wild.FindAllStringSubmatch(p, -1) {
				if !declared[w[1]] {
					t.Errorf("%s: path parameter %s is not declared", where, w[1])
				}
			}
		}
	}
}

func TestReference(t *testing.T) {
	r, err := LoadReference()
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	var cb *Operation
	for i, op := range r.Operations {
		got = append(got, op.Method+" "+op.Path)
		if len(op.Responses) == 0 || op.Summary == "" {
			t.Errorf("%s %s: %+v", op.Method, op.Path, op)
		}
		if op.ID == "createJob" && len(op.Callbacks) == 1 {
			cb = &r.Operations[i].Callbacks[0]
		}
	}
	want := Routes(Options{Jobs: &jobs.Manager{}})
	sort.Strings(got)
	sort.Strings(want)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("operations:\n%v\nwant\n%v", got, want)
	}
	if cb == nil {
		t.Fatal("createJob has no callback")
	}
	var sig bool
	for _, p := range cb.Parameters {
		sig = sig || (p.Name == "X-Invocheck-Signature" && p.In == "header" && p.Required)
	}
	if !sig || !strings.Contains(cb.Description, "HMAC-SHA256") {
		t.Errorf("callback: %+v", cb)
	}
	// The parameters of a reference are resolved.
	for _, op := range r.Operations {
		for _, p := range op.Parameters {
			if p.Name == "" || p.In == "" {
				t.Errorf("%s %s: parameter %+v", op.Method, op.Path, p)
			}
		}
	}
	if len(r.Security) != 2 || len(r.Servers) != 3 {
		t.Errorf("security %+v, servers %+v", r.Security, r.Servers)
	}
}

func TestSpecHandler(t *testing.T) {
	h := SpecHandler()
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, SpecPath, nil))
	if rec.Code != http.StatusOK || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/yaml") ||
		rec.Body.String() != string(OpenAPI) {
		t.Errorf("GET: %d %v", rec.Code, rec.Header())
	}
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, SpecPath, nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST: %d", rec.Code)
	}
}
