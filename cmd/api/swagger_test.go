package main

import (
	"encoding/json"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"

	"github.com/gin-gonic/gin"
)

func TestSwagger(t *testing.T) {
	r := gin.New()
	registerSwagger(r)
	get := func(path string) string {
		t.Helper()
		w := httptest.NewRecorder()
		r.ServeHTTP(w, httptest.NewRequest("GET", "/swagger/"+path, nil))
		if w.Code != 200 || w.Body.Len() == 0 {
			t.Fatalf("%s returned %d", path, w.Code)
		}
		return w.Body.String()
	}
	for _, asset := range []string{"", "index.html", "swagger-ui.css", "swagger-ui-bundle.js"} {
		get(asset)
	}
	var spec struct {
		Components struct {
			SecuritySchemes map[string]struct{ Type, Scheme string }
		}
		Security []map[string][]string
		Paths    map[string]map[string]json.RawMessage
	}
	if err := json.Unmarshal([]byte(get("openapi.json")), &spec); err != nil {
		t.Fatal(err)
	}
	schemes := spec.Components.SecuritySchemes
	if len(schemes) != 1 || schemes["Bearer"].Type != "http" || schemes["Bearer"].Scheme != "bearer" {
		t.Fatal("expected only HTTP Bearer authentication")
	}
	if len(spec.Security) != 1 || len(spec.Security[0]) != 1 || spec.Security[0]["Bearer"] == nil {
		t.Fatal("expected Bearer authentication by default")
	}

	api := gin.New()
	registerAPIRoutes(api, func(c *gin.Context) { c.AbortWithStatus(401) }, nil)
	param := regexp.MustCompile(`:([a-z_]+)`)
	for _, route := range api.Routes() {
		path := param.ReplaceAllString(route.Path, "{$1}")
		method := strings.ToLower(route.Method)
		var op struct {
			Security    []any
			RequestBody json.RawMessage
		}
		if err := json.Unmarshal(spec.Paths[path][method], &op); err != nil {
			t.Fatalf("missing %s %s", method, path)
		}
		if (path == "/healthz") != (op.Security != nil) {
			t.Errorf("unexpected security override for %s", path)
		}
		if (method == "post" || method == "patch" || method == "put") && len(op.RequestBody) == 0 {
			t.Errorf("missing request body for %s %s", method, path)
		}
		delete(spec.Paths[path], method)
	}
	for path, item := range spec.Paths {
		delete(item, "parameters")
		if len(item) > 0 {
			t.Errorf("undocumented route mismatch at %s", path)
		}
	}
}
