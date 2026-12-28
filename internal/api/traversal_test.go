package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Delphos-Labs/roxxy/internal/cache"
)

type apiEnv struct {
	srv      *httptest.Server
	cacheDir string
	victim   string // a file in a directory next to the cache
}

func newAPIEnv(t *testing.T) apiEnv {
	t.Helper()
	root := t.TempDir()
	e := apiEnv{cacheDir: filepath.Join(root, "cache"), victim: filepath.Join(root, "outside", "victim")}
	writeTestFile(t, e.victim)
	mux := http.NewServeMux()
	NewAPI(e.cacheDir, &cache.StatsTracker{}, nil).RegisterRoutes(mux)
	e.srv = httptest.NewServer(mux)
	t.Cleanup(e.srv.Close)
	return e
}

func writeTestFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("{}"), 0644); err != nil {
		t.Fatal(err)
	}
}

func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

func (e apiEnv) send(t *testing.T, method, path, origin string, body any) *http.Response {
	t.Helper()
	data, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	req, err := http.NewRequest(method, e.srv.URL+path, strings.NewReader(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = resp.Body.Close() })
	return resp
}

func TestAPIDoesNotDeleteOutsideCache(t *testing.T) {
	type object = map[string]any
	const up = "../../../../outside/victim"
	tests := map[string]struct {
		method, path string
		body         func(victim string) any
	}{
		"flush": {http.MethodPost, "/api/v1/cache/flush", func(string) any { return object{"type": "../../outside"} }},
		"docker bulk tag": {http.MethodPost, "/api/v1/docker/bulk-delete", func(string) any {
			return object{"items": []object{{"repo": "docker.io/x", "tag": up}}}
		}},
		"docker bulk registry": {http.MethodPost, "/api/v1/docker/bulk-delete", func(string) any {
			return object{"items": []object{{"repo": "../..", "tag": "outside/victim"}}}
		}},
		"docker tag":   {http.MethodDelete, "/api/v1/docker/repositories/docker.io%2Fx/tags/" + url.PathEscape(up), nil},
		"package":      {http.MethodDelete, "/api/v1/packages/{victim}", nil},
		"package bulk": {http.MethodPost, "/api/v1/packages/bulk-delete", func(v string) any { return object{"ids": []string{v}} }},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			e := newAPIEnv(t)
			var body any
			if tt.body != nil {
				body = tt.body(e.victim)
			}
			path := strings.Replace(tt.path, "{victim}", url.PathEscape(e.victim), 1)
			resp := e.send(t, tt.method, path, "", body)
			if resp.StatusCode == http.StatusNotFound {
				t.Fatal("route not found: the request did not reach the handler")
			}
			if !fileExists(e.victim) {
				t.Errorf("deleted a file outside the cache (status %d)", resp.StatusCode)
			}
		})
	}
}

func TestAPIStillDeletesCachedFiles(t *testing.T) {
	e := newAPIEnv(t)
	npm := filepath.Join(e.cacheDir, "packages", "npm", "aa", "bb", "one")
	apk := filepath.Join(e.cacheDir, "packages", "apk", "aa", "bb", "two")
	tag := filepath.Join(e.cacheDir, "docker-manifests", "docker.io", "library_alpine", "latest")
	for _, path := range []string{npm, apk, tag} {
		writeTestFile(t, path)
	}

	e.send(t, http.MethodPost, "/api/v1/cache/flush", "", map[string]string{"type": "npm"})
	if fileExists(npm) || !fileExists(apk) {
		t.Errorf("flush npm: npm exists = %v, apk exists = %v", fileExists(npm), fileExists(apk))
	}
	// The UI sends its own origin.
	resp := e.send(t, http.MethodDelete, "/api/v1/packages/"+url.PathEscape(apk), e.srv.URL, nil)
	if resp.StatusCode != http.StatusNoContent || fileExists(apk) {
		t.Errorf("package delete = %d, exists = %v", resp.StatusCode, fileExists(apk))
	}
	resp = e.send(t, http.MethodDelete, "/api/v1/docker/repositories/docker.io%2Flibrary%2Falpine/tags/latest", "", nil)
	if resp.StatusCode != http.StatusNoContent || fileExists(tag) {
		t.Errorf("tag delete = %d, exists = %v", resp.StatusCode, fileExists(tag))
	}
}

func TestAPIRejectsCrossOriginChanges(t *testing.T) {
	e := newAPIEnv(t)
	cached := filepath.Join(e.cacheDir, "packages", "npm", "aa", "bb", "one")
	writeTestFile(t, cached)

	resp := e.send(t, http.MethodPost, "/api/v1/cache/flush", "https://attacker.example", map[string]string{"type": "npm"})
	if resp.StatusCode != http.StatusForbidden || !fileExists(cached) {
		t.Errorf("cross-origin flush = %d, cached file exists = %v", resp.StatusCode, fileExists(cached))
	}
	if got := resp.Header.Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("Access-Control-Allow-Origin = %q, want none", got)
	}
}
