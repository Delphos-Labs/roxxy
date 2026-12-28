package registry

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const (
	validDigest = "sha256:0000000000000000000000000000000000000000000000000000000000000000"
	imageType   = "application/vnd.oci.image.manifest.v1+json"
	indexType   = "application/vnd.oci.image.index.v1+json"
)

// traversalDigests resolve to <root>/victim, next to the cache directory, from
// the blob refcount tree and from the deeper manifest refcount tree.
var traversalDigests = []string{
	"sha256:aaaa/../../../../../victim",
	"sha256:aaaa/../../../../../../victim",
}

func newVictimProxy(t *testing.T, upstream string) (proxy *DockerRegistryProxy, root, victim string) {
	t.Helper()
	root = t.TempDir()
	victim = filepath.Join(root, "victim")
	if err := os.WriteFile(victim, []byte("precious"), 0644); err != nil {
		t.Fatal(err)
	}
	proxy = NewDockerRegistryProxy(upstream, nil, nil, false, upstream == "", false, nil,
		filepath.Join(root, "cache"), nil, false)
	return proxy, root, victim
}

func serve(h http.Handler, method, target, contentType, body string) int {
	req := httptest.NewRequest(method, target, strings.NewReader(body))
	req.Header.Set("Content-Type", contentType)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec.Code
}

func requireIntact(t *testing.T, victim string) {
	t.Helper()
	if got, err := os.ReadFile(victim); err != nil || string(got) != "precious" {
		t.Errorf("file outside the cache changed: %q, %v", got, err)
	}
}

func TestPushRejectsManifestWithInvalidDigest(t *testing.T) {
	bodies := map[string]struct{ contentType, format string }{
		"config": {imageType, `{"mediaType":"` + imageType + `","config":{"digest":%q},"layers":[]}`},
		"layer":  {imageType, `{"mediaType":"` + imageType + `","config":{"digest":"` + validDigest + `"},"layers":[{"digest":%q}]}`},
		"index":  {indexType, `{"mediaType":"` + indexType + `","manifests":[{"digest":%q}]}`},
	}
	for name, body := range bodies {
		for _, digest := range append([]string{"sha256:abc", "sha256:", "x"}, traversalDigests...) {
			t.Run(name+"/"+digest, func(t *testing.T) {
				proxy, _, victim := newVictimProxy(t, "")
				code := serve(proxy, http.MethodPut, "/v2/a/x/manifests/t", body.contentType, fmt.Sprintf(body.format, digest))
				if code != http.StatusBadRequest {
					t.Errorf("PUT = %d, want 400", code)
				}
				requireIntact(t, victim)
				// Deleting an index tag cascades to the manifests it lists.
				serve(proxy, http.MethodDelete, "/v2/a/x/manifests/t", "", "")
				requireIntact(t, victim)
			})
		}
	}
}

func TestPullDoesNotCacheManifestWithInvalidDigest(t *testing.T) {
	for _, digest := range traversalDigests {
		upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", imageType)
			_, _ = io.WriteString(w, `{"mediaType":"`+imageType+`","config":{"digest":"`+validDigest+`"},"layers":[{"digest":"`+digest+`"}]}`)
		}))
		proxy, root, victim := newVictimProxy(t, upstream.URL)
		serve(proxy, http.MethodGet, "/v2/a/x/manifests/t", "", "")
		upstream.Close()
		requireIntact(t, victim)
		cached, err := filepath.Glob(filepath.Join(root, "cache", "docker-manifests", "*", "a_x", "*"))
		if err != nil || len(cached) != 0 {
			t.Errorf("cached a manifest with digest %q: %v, %v", digest, cached, err)
		}
	}
}

func TestBlobUploadRejectsInvalidDigest(t *testing.T) {
	proxy, root, _ := newVictimProxy(t, "")
	code := serve(proxy, http.MethodPut,
		"/v2/a/x/blobs/uploads/0123456789abcdef?digest=sha256:aaaa/../../../../../../newdir/f", "", "data")
	if code != http.StatusBadRequest {
		t.Errorf("PUT = %d, want 400", code)
	}
	if _, err := os.Stat(filepath.Join(root, "newdir")); !os.IsNotExist(err) {
		t.Errorf("upload created a directory outside the cache: %v", err)
	}
}

func TestBlobMountDoesNotRevealOtherFiles(t *testing.T) {
	proxy, _, _ := newVictimProxy(t, "")
	code := serve(proxy, http.MethodPost, "/v2/a/x/blobs/uploads/?from=b&mount=../../victim", "", "")
	if code != http.StatusAccepted {
		t.Errorf("mount of a path = %d, want 202 (a normal upload)", code)
	}
}

func TestRegistryRejectsInvalidPath(t *testing.T) {
	proxy, _, _ := newVictimProxy(t, "")
	for _, path := range []string{"/v2/../manifests/t", "/v2/a/../x/manifests/t", "/v2/a/x/manifests/..", "/v2/a/x/manifests/sha256:abc", "/v2/a/x/blobs/sha256:abc"} {
		if code := serve(proxy, http.MethodGet, path, "", ""); code != http.StatusBadRequest {
			t.Errorf("GET %s = %d, want 400", path, code)
		}
	}
}

func TestPushRejectsInvalidDigestBeforeRepeatedConfig(t *testing.T) {
	proxy, _, _ := newVictimProxy(t, "")
	body := `{"mediaType":"` + imageType + `","config":{"digest":"x"},"config":null,"layers":[]}`
	if code := serve(proxy, http.MethodPut, "/v2/a/x/manifests/t", imageType, body); code != http.StatusBadRequest {
		t.Errorf("PUT = %d, want 400", code)
	}
}

func TestRegistryRejectsBackslashInPath(t *testing.T) {
	proxy, _, _ := newVictimProxy(t, "")
	if code := serve(proxy, http.MethodGet, `/v2/..%5C..%5Cx/tags/list`, "", ""); code != http.StatusBadRequest {
		t.Errorf("GET = %d, want 400", code)
	}
}

func TestPushReplacesIndexTag(t *testing.T) {
	proxy, _, _ := newVictimProxy(t, "")
	for _, annotation := range []string{"first", "second"} {
		body := fmt.Sprintf(`{"mediaType":%q,"manifests":[],"annotations":{"a":%q}}`, indexType, annotation)
		if code := serve(proxy, http.MethodPut, "/v2/a/x/manifests/t", indexType, body); code != http.StatusCreated {
			t.Errorf("PUT %s index = %d, want 201", annotation, code)
		}
	}
}
