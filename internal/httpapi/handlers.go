// Package httpapi exposes the shortener over HTTP.
package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	httpSwagger "github.com/swaggo/http-swagger/v2"

	_ "github.com/davidgturner/url-shortener/docs" // registers generated OpenAPI spec
	"github.com/davidgturner/url-shortener/internal/shortener"
)

const (
	maxBodyBytes = 8 << 10
	dbTimeout    = 3 * time.Second
)

// API holds handler dependencies.
type API struct {
	svc            *shortener.Service
	baseURL        *url.URL
	redirectStatus int
	log            *slog.Logger
}

// New returns the service's http.Handler with all routes and middleware.
func New(svc *shortener.Service, baseURL *url.URL, redirectStatus int, log *slog.Logger) http.Handler {
	a := &API{svc: svc, baseURL: baseURL, redirectStatus: redirectStatus, log: log}

	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/v1/shorten", a.shorten)
	mux.HandleFunc("GET /healthz", a.healthz)
	mux.HandleFunc("GET /readyz", a.readyz)
	mux.Handle("GET /swagger/", httpSwagger.Handler(httpSwagger.URL("/swagger/doc.json")))
	mux.HandleFunc("GET /{$}", a.index)
	mux.HandleFunc("GET /{code}", a.redirect)

	return recoverer(log, requestLogger(log, mux))
}

// ShortenRequest is the body of POST /api/v1/shorten.
type ShortenRequest struct {
	TargetURL string `json:"target_url" example:"https://go.dev/doc/"`
}

// ShortenResponse is returned on success.
type ShortenResponse struct {
	Code      string `json:"code" example:"aB3dE9x"`
	ShortURL  string `json:"short_url" example:"https://example.fly.dev/aB3dE9x"`
	TargetURL string `json:"target_url" example:"https://go.dev/doc/"`
}

// ErrorResponse is the body of every error response.
type ErrorResponse struct {
	Error string `json:"error" example:"invalid url: target_url must use http or https"`
}

// shorten godoc
//
//	@Summary		Shorten a URL
//	@Description	Returns a short code for target_url. Shortening the same URL again returns the same code.
//	@Tags			urls
//	@Accept			json
//	@Produce		json
//	@Param			body	body		ShortenRequest	true	"URL to shorten"
//	@Success		200		{object}	ShortenResponse
//	@Failure		400		{object}	ErrorResponse
//	@Failure		413		{object}	ErrorResponse
//	@Failure		500		{object}	ErrorResponse
//	@Router			/api/v1/shorten [post]
func (a *API) shorten(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()

	var req ShortenRequest
	if err := dec.Decode(&req); err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			writeError(w, http.StatusRequestEntityTooLarge, "request body too large")
			return
		}
		writeError(w, http.StatusBadRequest, "request body must be JSON like {\"target_url\": \"https://...\"}")
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
	defer cancel()

	code, normalized, err := a.svc.Shorten(ctx, req.TargetURL)
	var invalid *shortener.InvalidURLError
	switch {
	case errors.As(err, &invalid):
		writeError(w, http.StatusBadRequest, invalid.Error())
		return
	case err != nil:
		a.log.ErrorContext(r.Context(), "shorten failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}

	writeJSON(w, http.StatusOK, ShortenResponse{
		Code:      code,
		ShortURL:  a.baseURL.JoinPath(code).String(), //nolint:gosec // code is generated base62, no path characters
		TargetURL: normalized,
	})
}

// redirect godoc
//
//	@Summary	Follow a short URL
//	@Tags		urls
//	@Param		code	path	string	true	"Short code"
//	@Success	302		"Redirect to target URL (Location header)"
//	@Failure	404		{object}	ErrorResponse
//	@Failure	500		{object}	ErrorResponse
//	@Router		/{code} [get]
func (a *API) redirect(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
	defer cancel()

	target, err := a.svc.Resolve(ctx, r.PathValue("code"))
	switch {
	case errors.Is(err, shortener.ErrNotFound):
		writeError(w, http.StatusNotFound, "short url not found")
		return
	case err != nil:
		a.log.ErrorContext(r.Context(), "resolve failed", "err", err)
		writeError(w, http.StatusInternalServerError, "internal error")
		return
	}
	// Redirecting to stored targets is the product; targets are validated
	// (http/https only, no credentials) by shortener.NormalizeURL on write.
	http.Redirect(w, r, target, a.redirectStatus) //nolint:gosec // G710: intended redirect, see above
}

// healthz godoc
//
//	@Summary	Liveness probe
//	@Tags		health
//	@Success	200	{object}	map[string]string
//	@Router		/healthz [get]
func (a *API) healthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

// readyz godoc
//
//	@Summary	Readiness probe (checks the database)
//	@Tags		health
//	@Success	200	{object}	map[string]string
//	@Failure	503	{object}	ErrorResponse
//	@Router		/readyz [get]
func (a *API) readyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), dbTimeout)
	defer cancel()
	if err := a.svc.Ready(ctx); err != nil {
		a.log.WarnContext(r.Context(), "readiness check failed", "err", err)
		writeError(w, http.StatusServiceUnavailable, "database unavailable")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
}

func (a *API) index(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"service": "url-shortener",
		"docs":    a.baseURL.JoinPath("swagger", "index.html").String(),
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, ErrorResponse{Error: msg})
}
