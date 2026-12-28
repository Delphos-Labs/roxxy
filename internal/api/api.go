package api

import (
	"log"
	"net/http"
	"os"

	"github.com/Delphos-Labs/roxxy/internal/cache"
)

// NewAPI creates a new API handler
func NewAPI(cacheDir string, statsTracker *cache.StatsTracker, indexDB interface{}) *API {
	var db IndexDBInterface
	if idx, ok := indexDB.(IndexDBInterface); ok {
		db = idx
	}
	return &API{
		cacheDir:     cacheDir,
		statsTracker: statsTracker,
		indexDB:      db,
	}
}

// SetCertsDir sets the certificates directory for the API
func (a *API) SetCertsDir(certsDir string) {
	a.certsDir = certsDir
	// Ensure the directory exists
	if certsDir != "" {
		if err := os.MkdirAll(certsDir, 0755); err != nil {
			log.Printf("Warning: Failed to create certs directory %s: %v", certsDir, err)
		}
	}
}

// RegisterRoutes registers API routes with the given mux
func (a *API) RegisterRoutes(mux *http.ServeMux) {
	a.registerNonPackageRoutes(mux)
	a.registerPackageRoutes(mux)
}

// RegisterRoutesExceptPackages registers API routes except package endpoints (for use with v2 API)
func (a *API) RegisterRoutesExceptPackages(mux *http.ServeMux) {
	a.registerNonPackageRoutes(mux)
}

// registerNonPackageRoutes registers all routes except package endpoints
func (a *API) registerNonPackageRoutes(mux *http.ServeMux) {
	// Stats endpoints
	mux.HandleFunc("/api/v1/stats/summary", a.sameOriginOnly(a.handleStatsSummary))
	mux.HandleFunc("/api/v1/stats/access", a.sameOriginOnly(a.handleAccessStats))

	// Build info endpoint
	mux.HandleFunc("/api/v1/buildinfo", a.sameOriginOnly(a.handleBuildInfo))

	// Docker registry endpoints
	mux.HandleFunc("/api/v1/docker/repositories", a.sameOriginOnly(a.handleDockerRepositories))
	mux.HandleFunc("/api/v1/docker/repositories/", a.sameOriginOnly(a.handleDockerRepositoryDetail))
	mux.HandleFunc("/api/v1/docker/bulk-delete", a.sameOriginOnly(a.handleDockerBulkDelete))

	// URL cache endpoints
	mux.HandleFunc("/api/v1/cache/url", a.sameOriginOnly(a.handleURLCache))
	mux.HandleFunc("/api/v1/cache/url/delete", a.sameOriginOnly(a.handleURLCacheDelete))

	// Management endpoints
	mux.HandleFunc("/api/v1/cache/flush", a.sameOriginOnly(a.handleFlushCache))
	mux.HandleFunc("/api/v1/index/parse", a.sameOriginOnly(a.handleParseIndexes))

	// Export endpoints (register more specific routes first)
	// Note: Export endpoints don't use CORS middleware because they stream large files
	// but we do add logging to track requests
	mux.HandleFunc("/api/v1/export/docker", a.loggingMiddleware(a.handleExportDocker))
	mux.HandleFunc("/api/v1/export/archive", a.loggingMiddleware(a.handleExportArchive))
	mux.HandleFunc("/api/v1/export/packages", a.loggingMiddleware(a.handleExportPackages))
	mux.HandleFunc("/api/v1/export/raw", a.loggingMiddleware(a.handleExportRaw))
	mux.HandleFunc("/api/v1/export", a.loggingMiddleware(a.handleExportFull))

	// Certificate endpoints
	mux.HandleFunc("/api/v1/certs/ca", a.sameOriginOnly(a.handleCACertificate))
	mux.HandleFunc("/api/v1/certs/test", a.sameOriginOnly(a.handleCertTest))

	// SBOM endpoints
	mux.HandleFunc("/api/v1/sbom/start", a.sameOriginOnly(a.handleSBOMStart))
	mux.HandleFunc("/api/v1/sbom/stop", a.sameOriginOnly(a.handleSBOMStop))
	mux.HandleFunc("/api/v1/sbom/output", a.sameOriginOnly(a.handleSBOMOutput))
	mux.HandleFunc("/api/v1/sbom/list", a.sameOriginOnly(a.handleSBOMList))
	mux.HandleFunc("/api/v1/sbom/rm", a.sameOriginOnly(a.handleSBOMRemove))
	log.Printf("API: Registered SBOM endpoints: /api/v1/sbom/start, /api/v1/sbom/stop, /api/v1/sbom/output, /api/v1/sbom/list, /api/v1/sbom/rm")

	// Image override endpoints
	mux.HandleFunc("/api/v1/overrides", a.sameOriginOnly(a.handleOverrides))
	mux.HandleFunc("/api/v1/overrides/", a.sameOriginOnly(a.handleOverrides))
}

// registerPackageRoutes registers package endpoints
func (a *API) registerPackageRoutes(mux *http.ServeMux) {
	// Package endpoints (register more specific routes first)
	mux.HandleFunc("/api/v1/packages/go/", a.sameOriginOnly(a.handleGoMetadata))
	mux.HandleFunc("/api/v1/packages/apk/", a.sameOriginOnly(a.handleAPKMetadata))
	mux.HandleFunc("/api/v1/packages/pypi/", a.sameOriginOnly(a.handlePyPIMetadata))
	mux.HandleFunc("/api/v1/packages/npm/", a.sameOriginOnly(a.handleNPMTarballMetadata))
	mux.HandleFunc("/api/v1/packages/groups", a.sameOriginOnly(a.handlePackageGroups))
	mux.HandleFunc("/api/v1/packages/bulk-delete", a.sameOriginOnly(a.handleBulkDeletePackages))
	mux.HandleFunc("/api/v1/packages", a.sameOriginOnly(a.handlePackages))
	mux.HandleFunc("/api/v1/packages/", a.sameOriginOnly(a.handlePackageDetail))
}

// sameOriginOnly rejects state-changing requests that a browser sends from
// another origin. The UI is served from this server, so it needs no CORS
// headers. Clients that are not browsers send no Origin header and are allowed.
func (a *API) sameOriginOnly(next http.HandlerFunc) http.HandlerFunc {
	return http.NewCrossOriginProtection().Handler(next).ServeHTTP
}

// loggingMiddleware logs API requests
func (a *API) loggingMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		log.Printf("API: %s %s from %s", r.Method, r.URL.Path, r.RemoteAddr)
		next(w, r)
	}
}
