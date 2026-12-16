package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/davidgturner/url-shortener/internal/shortener"
	"github.com/davidgturner/url-shortener/internal/store"
)

var base, _ = url.Parse("https://sho.rt")

func newTestServer(t *testing.T, s store.Store) *httptest.Server {
	t.Helper()
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	srv := httptest.NewServer(New(shortener.NewService(s, base.Host), base, http.StatusFound, log))
	t.Cleanup(srv.Close)
	return srv
}

func noRedirectClient() *http.Client {
	return &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

func post(t *testing.T, srv *httptest.Server, body string) (*http.Response, map[string]string) {
	t.Helper()
	resp, err := http.Post(srv.URL+"/api/v1/shorten", "application/json", strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	out := map[string]string{}
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp, out
}

func TestShortenAndRedirect(t *testing.T) {
	srv := newTestServer(t, store.NewMemory())

	resp, out := post(t, srv, `{"target_url":"https://go.dev/doc/"}`)
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, body = %v", resp.StatusCode, out)
	}
	code := out["code"]
	if out["short_url"] != "https://sho.rt/"+code {
		t.Errorf("short_url = %q", out["short_url"])
	}

	r, err := noRedirectClient().Get(srv.URL + "/" + code)
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusFound {
		t.Errorf("redirect status = %d, want 302", r.StatusCode)
	}
	if loc := r.Header.Get("Location"); loc != "https://go.dev/doc/" {
		t.Errorf("Location = %q", loc)
	}

	_, again := post(t, srv, `{"target_url":"https://go.dev/doc/"}`)
	if again["code"] != code {
		t.Errorf("duplicate URL got code %q, want %q", again["code"], code)
	}
}

func TestShortenBadRequests(t *testing.T) {
	srv := newTestServer(t, store.NewMemory())
	tests := map[string]struct {
		body   string
		status int
	}{
		"not json":       {`nope`, http.StatusBadRequest},
		"empty object":   {`{}`, http.StatusBadRequest},
		"unknown field":  {`{"target_url":"https://a.b","x":1}`, http.StatusBadRequest},
		"bad scheme":     {`{"target_url":"ftp://a.b"}`, http.StatusBadRequest},
		"self reference": {`{"target_url":"https://sho.rt/abc"}`, http.StatusBadRequest},
		"too large":      {`{"target_url":"https://a.b/` + strings.Repeat("a", maxBodyBytes) + `"}`, http.StatusRequestEntityTooLarge},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			resp, out := post(t, srv, tt.body)
			if resp.StatusCode != tt.status {
				t.Errorf("status = %d, want %d", resp.StatusCode, tt.status)
			}
			if out["error"] == "" {
				t.Error("missing error message")
			}
			if ct := resp.Header.Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type = %q", ct)
			}
		})
	}
}

func TestRedirectNotFound(t *testing.T) {
	srv := newTestServer(t, store.NewMemory())
	for _, path := range []string{"/missing", "/bad-code!"} {
		r, err := noRedirectClient().Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		r.Body.Close()
		if r.StatusCode != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, r.StatusCode)
		}
	}
}

type brokenStore struct{}

var errDown = errors.New("db down")

func (brokenStore) Create(context.Context, string, string, []byte) (string, error) {
	return "", errDown
}
func (brokenStore) Get(context.Context, string) (string, error) { return "", errDown }
func (brokenStore) Ping(context.Context) error                  { return errDown }

func TestStoreFailures(t *testing.T) {
	srv := newTestServer(t, brokenStore{})

	resp, out := post(t, srv, `{"target_url":"https://go.dev"}`)
	if resp.StatusCode != http.StatusInternalServerError {
		t.Errorf("shorten status = %d, want 500", resp.StatusCode)
	}
	if strings.Contains(out["error"], "db down") {
		t.Error("internal error leaked to client")
	}

	r, err := http.Get(srv.URL + "/abcdefg")
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusInternalServerError {
		t.Errorf("redirect status = %d, want 500 (not 404) when the store fails", r.StatusCode)
	}

	r, err = http.Get(srv.URL + "/readyz")
	if err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if r.StatusCode != http.StatusServiceUnavailable {
		t.Errorf("readyz = %d, want 503", r.StatusCode)
	}
}

func TestProbesAndDocs(t *testing.T) {
	srv := newTestServer(t, store.NewMemory())
	for path, want := range map[string]int{
		"/healthz":            http.StatusOK,
		"/readyz":             http.StatusOK,
		"/":                   http.StatusOK,
		"/swagger/doc.json":   http.StatusOK,
		"/swagger/index.html": http.StatusOK,
	} {
		r, err := http.Get(srv.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(r.Body)
		r.Body.Close()
		if r.StatusCode != want {
			t.Errorf("GET %s = %d, want %d", path, r.StatusCode, want)
		}
		if path == "/swagger/doc.json" && !strings.Contains(string(body), "/api/v1/shorten") {
			t.Error("swagger doc.json missing /api/v1/shorten")
		}
	}
}
