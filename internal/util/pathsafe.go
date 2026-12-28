package util

import (
	"crypto/sha256"
	"encoding/hex"
	"regexp"
	"strings"
)

var sha256DigestRegex = regexp.MustCompile(`^sha256:[0-9a-f]{64}$`)

// IsSHA256Digest reports whether digest is a canonical "sha256:<64 lowercase
// hex>" digest. Check untrusted digests with it before using them.
func IsSHA256Digest(digest string) bool {
	return sha256DigestRegex.MatchString(digest)
}

// IsPathSegment reports whether s names exactly one entry inside a directory:
// it is not empty, "." or "..", and holds no separator or NUL. A backslash is
// refused on every platform because it is a separator on Windows.
func IsPathSegment(s string) bool {
	return s != "" && s != "." && s != ".." && !strings.ContainsAny(s, "/\\\x00")
}

// PathSegment returns s when it is a single path segment. Otherwise it returns
// a stable name derived from s that is one, so a path built from the result
// cannot leave its parent directory.
func PathSegment(s string) string {
	if IsPathSegment(s) {
		return s
	}
	return derivedSegment(s)
}

// HashSegment is PathSegment for a hash whose characters 0-1 and 2-3 also name
// two parent directories. The result has at least four characters, and neither
// pair is "..".
func HashSegment(hash string) string {
	if len(hash) < 4 || !IsPathSegment(hash) || hash[0:2] == ".." || hash[2:4] == ".." {
		return derivedSegment(hash)
	}
	return hash
}

func derivedSegment(s string) string {
	sum := sha256.Sum256([]byte(s))
	return "invalid-" + hex.EncodeToString(sum[:])
}
