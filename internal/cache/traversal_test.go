package cache

import (
	"os"
	"path/filepath"
	"testing"
)

// A hash can come from a manifest body, so no value may leave the cache or panic.
func TestCachePathsStayInTheirDirectory(t *testing.T) {
	cacheDir := t.TempDir()
	hash := PathHash("/x")
	for _, bad := range []string{"", ".", "..", "a", "....", "../../../../victim", "aaaa/../../../../victim", "/etc/passwd"} {
		for root, got := range map[string]string{
			"refcount":          GetRefcountPath(cacheDir, bad),
			"refcount/manifest": GetManifestRefcountPath(cacheDir, bad),
			"content":           GetContentPath(cacheDir, bad),
			"url":               GetURLPath(cacheDir, bad, hash),
		} {
			rel, err := filepath.Rel(filepath.Join(cacheDir, root), got)
			if err != nil || rel == "." || !filepath.IsLocal(rel) {
				t.Errorf("%s path for %q leaves its directory: %s", root, bad, got)
			}
		}
	}
}

func TestRefcountsDoNotTouchFilesOutsideCache(t *testing.T) {
	root := t.TempDir()
	cacheDir := filepath.Join(root, "cache")
	victim := filepath.Join(root, "victim")
	if err := os.WriteFile(victim, []byte("precious"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []string{"aaaa/../../../../../victim", "aaaa/../../../../../../victim"} {
		_ = IncrementRefcount(cacheDir, bad)
		_, _ = DecrementRefcount(cacheDir, bad)
		_ = IncrementManifestRefcount(cacheDir, bad)
		_, _ = DecrementManifestRefcount(cacheDir, bad)
	}
	if got, err := os.ReadFile(victim); err != nil || string(got) != "precious" {
		t.Fatalf("victim = %q, %v", got, err)
	}
}
