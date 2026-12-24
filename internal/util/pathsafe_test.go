package util

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestIsSHA256Digest(t *testing.T) {
	hex64 := strings.Repeat("0a", 32)
	for digest, want := range map[string]bool{
		"sha256:" + hex64:                  true,
		"sha256:" + strings.ToUpper(hex64): false,
		"sha256:" + hex64 + "\n":           false,
		"sha256:" + hex64[:63]:             false,
		"sha512:" + hex64:                  false,
		"sha256:aaaa/../../victim":         false,
		"":                                 false,
	} {
		if got := IsSHA256Digest(digest); got != want {
			t.Errorf("IsSHA256Digest(%q) = %v, want %v", digest, got, want)
		}
	}
}

func TestDockerBlobPathStaysInBlobDir(t *testing.T) {
	cacheDir := t.TempDir()
	blobDir := filepath.Join(cacheDir, "docker-blobs")
	for _, digest := range []string{"..", "../../victim", "sha256:aaaa/../../../../../../victim", "sha256:../../x", "sha256:....", ""} {
		for _, got := range []string{DockerBlobPath(cacheDir, digest), DockerBlobPathWithFallback(cacheDir, digest)} {
			rel, err := filepath.Rel(blobDir, got)
			if err != nil || rel == "." || !filepath.IsLocal(rel) {
				t.Errorf("path for %q leaves the blob directory: %s", digest, got)
			}
		}
	}
}
