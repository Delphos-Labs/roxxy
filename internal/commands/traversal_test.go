package commands

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A registry chooses the digests in an index and the names in a tags list.
// Neither may make a command write outside the cache.
func TestRegistryNamesDoNotWriteOutsideCache(t *testing.T) {
	const (
		digest = "sha256:aaaa/../../../../../"
		tag    = "../../../../victim"
		stored = "sha256:0000000000000000000000000000000000000000000000000000000000000000"
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/tags/list") {
			_ = json.NewEncoder(w).Encode(map[string]any{"name": "a/x", "tags": []string{tag, "good"}})
			return
		}
		w.Header().Set("Docker-Content-Digest", stored)
		_, _ = w.Write([]byte("{}"))
	}))
	defer srv.Close()

	for name, run := range map[string]func(cacheDir string){
		"pull": func(cacheDir string) {
			if err := storeManifestInCache(cacheDir, "a/x", digest+"victim", []byte("{}"), "", srv.URL); err == nil {
				t.Error("storeManifestInCache accepted a digest with separators")
			}
		},
		"discover platform": func(cacheDir string) {
			// It skips a file that exists, so name one that does not.
			fetchPlatformManifestForDiscover(cacheDir, srv.URL, "a/x", digest+"new", "")
		},
		"discover tag": func(cacheDir string) {
			discoverTagsForDigest(cacheDir, srv.URL, "a/x", stored, []byte("{}"), "", nil)
			good := DockerManifestPath(cacheDir, NormalizeRegistryURLForPath(srv.URL), "a/x", "good")
			if _, err := os.Stat(good); err != nil {
				t.Errorf("the valid tag was not stored: %v", err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			root := t.TempDir()
			victim := filepath.Join(root, "victim")
			if err := os.WriteFile(victim, []byte("precious"), 0644); err != nil {
				t.Fatal(err)
			}
			run(filepath.Join(root, "cache"))
			if got, err := os.ReadFile(victim); err != nil || string(got) != "precious" {
				t.Errorf("file outside the cache changed: %q, %v", got, err)
			}
			if _, err := os.Stat(filepath.Join(root, "new")); !os.IsNotExist(err) {
				t.Errorf("created a file outside the cache: %v", err)
			}
		})
	}
}
