package server

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"testing"
)

// A CI job may push only to its own repository. The digests in the manifest it
// pushes must not let it overwrite another repository's files.
func TestManifestDigestCannotOverwriteAnotherRepo(t *testing.T) {
	e := newTestEnv(t)
	owner, attacker := e.token(t, ciMain()), e.token(t, ciForeign())
	const file = "/files/delphos-labs/widget/deploy.sh"
	content := []byte("#!/bin/sh\n")
	if resp := e.do(t, http.MethodPut, file, owner, content, nil); resp.StatusCode != http.StatusCreated {
		t.Fatalf("owner PUT = %d", resp.StatusCode)
	}

	const mediaType = "application/vnd.oci.image.manifest.v1+json"
	manifest := fmt.Sprintf(`{"schemaVersion":2,"mediaType":%q,"config":{"digest":"sha256:%064d"},"layers":[{"digest":"sha256:aaaa/../../../..%s"}]}`,
		mediaType, 0, file)
	resp := e.do(t, http.MethodPut, "/v2/delphos-labs/other/x/manifests/t", attacker, []byte(manifest),
		map[string]string{"Content-Type": mediaType})
	if resp.StatusCode != http.StatusBadRequest {
		t.Errorf("attacker PUT = %d, want 400", resp.StatusCode)
	}

	got, err := io.ReadAll(e.do(t, http.MethodGet, file, owner, nil, nil).Body)
	if err != nil || !bytes.Equal(got, content) {
		t.Errorf("owner's file = %q, %v; want %q", got, err, content)
	}
}
