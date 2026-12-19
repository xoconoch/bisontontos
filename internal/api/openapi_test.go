package api

import (
	"bufio"
	"net/http"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
)

func TestOpenAPICoversAllRoutes(t *testing.T) {
	srv := newTestServer(t, nil)
	mux, ok := srv.Routes().(*chi.Mux)
	if !ok {
		t.Fatal("Routes() no devolvió *chi.Mux")
	}
	registered := map[string]bool{}
	if err := chi.Walk(mux, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		registered[method+" "+route] = true
		return nil
	}); err != nil {
		t.Fatal(err)
	}

	f, err := os.Open("../../docs/openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	documented := map[string]bool{}
	pathRe := regexp.MustCompile(`^  (/api\S*):\s*$`)
	methodRe := regexp.MustCompile(`^    (get|post|put|patch|delete):\s*$`)
	currentPath := ""
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if m := pathRe.FindStringSubmatch(line); m != nil {
			currentPath = m[1]
			continue
		}
		if m := methodRe.FindStringSubmatch(line); m != nil && currentPath != "" {
			documented[strings.ToUpper(m[1])+" "+currentPath] = true
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}

	for route := range registered {
		if !documented[route] {
			t.Errorf("ruta registrada sin documentar en docs/openapi.yaml: %s", route)
		}
	}
	for route := range documented {
		if !registered[route] {
			t.Errorf("ruta documentada que no existe en el router: %s", route)
		}
	}
}
