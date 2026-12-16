package shortener

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/davidgturner/url-shortener/internal/store"
)

func TestNormalizeURL(t *testing.T) {
	tests := []struct {
		name    string
		in      string
		want    string
		wantErr bool
	}{
		{"https", "https://go.dev/doc/", "https://go.dev/doc/", false},
		{"http with query", "http://example.com/a?b=c#d", "http://example.com/a?b=c#d", false},
		{"lowercases scheme and host", "HTTPS://Example.COM/Path", "https://example.com/Path", false},
		{"trims spaces", "  https://go.dev  ", "https://go.dev", false},
		{"empty", "", "", true},
		{"whitespace", "   ", "", true},
		{"no scheme", "go.dev/doc", "", true},
		{"ftp", "ftp://example.com/file", "", true},
		{"javascript", "javascript:alert(1)", "", true},
		{"no host", "https:///path", "", true},
		{"credentials", "https://user:pass@example.com", "", true},
		{"self host", "https://sho.rt/abc", "", true},
		{"self host case-insensitive", "https://SHO.RT/abc", "", true},
		{"too long", "https://example.com/" + strings.Repeat("a", MaxURLLength), "", true},
		{"unparseable", "http://[::1", "", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := NormalizeURL(tt.in, "sho.rt")
			if tt.wantErr {
				if !errors.Is(err, ErrInvalidURL) {
					t.Fatalf("NormalizeURL(%q) err = %v, want ErrInvalidURL", tt.in, err)
				}
				return
			}
			if err != nil {
				t.Fatalf("NormalizeURL(%q) unexpected err: %v", tt.in, err)
			}
			if got != tt.want {
				t.Errorf("NormalizeURL(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}

func TestNewCode(t *testing.T) {
	seen := map[string]bool{}
	for range 2000 {
		code, err := NewCode(CodeLength)
		if err != nil {
			t.Fatal(err)
		}
		if len(code) != CodeLength {
			t.Fatalf("len(%q) = %d, want %d", code, len(code), CodeLength)
		}
		if !ValidCode(code) {
			t.Fatalf("generated code %q is not valid", code)
		}
		if seen[code] {
			t.Fatalf("duplicate code %q in 2000 draws", code)
		}
		seen[code] = true
	}
}

func TestValidCode(t *testing.T) {
	for code, want := range map[string]bool{
		"aB3dE9x":               true,
		"":                      false,
		"abc-def":               false,
		"abc/def":               false,
		"swagger":               false,
		"healthz":               false,
		strings.Repeat("a", 17): false,
		strings.Repeat("a", 16): true,
		"ünï":                   false,
	} {
		if got := ValidCode(code); got != want {
			t.Errorf("ValidCode(%q) = %v, want %v", code, got, want)
		}
	}
}

func TestServiceShortenAndResolve(t *testing.T) {
	ctx := context.Background()
	svc := NewService(store.NewMemory(), "sho.rt")

	code, normalized, err := svc.Shorten(ctx, "HTTPS://Go.dev/doc/")
	if err != nil {
		t.Fatal(err)
	}
	if normalized != "https://go.dev/doc/" {
		t.Errorf("normalized = %q", normalized)
	}

	got, err := svc.Resolve(ctx, code)
	if err != nil || got != normalized {
		t.Fatalf("Resolve(%q) = %q, %v; want %q", code, got, err, normalized)
	}

	again, _, err := svc.Shorten(ctx, "https://go.dev/doc/")
	if err != nil {
		t.Fatal(err)
	}
	if again != code {
		t.Errorf("duplicate URL got new code %q, want %q", again, code)
	}

	other, _, err := svc.Shorten(ctx, "https://go.dev/blog/")
	if err != nil {
		t.Fatal(err)
	}
	if other == code {
		t.Error("different URLs share a code")
	}
}

func TestServiceResolveErrors(t *testing.T) {
	svc := NewService(store.NewMemory(), "")
	for _, code := range []string{"missing", "bad/code", ""} {
		if _, err := svc.Resolve(context.Background(), code); !errors.Is(err, ErrNotFound) {
			t.Errorf("Resolve(%q) err = %v, want ErrNotFound", code, err)
		}
	}
}

func TestServiceShortenInvalid(t *testing.T) {
	svc := NewService(store.NewMemory(), "")
	if _, _, err := svc.Shorten(context.Background(), "not a url"); !errors.Is(err, ErrInvalidURL) {
		t.Fatalf("err = %v, want ErrInvalidURL", err)
	}
}

func TestServiceRetriesOnCollision(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemory()
	if _, err := mem.Create(ctx, "AAAAAAA", "https://taken.example", HashURL("https://taken.example")); err != nil {
		t.Fatal(err)
	}
	svc := NewService(mem, "")
	codes := []string{"AAAAAAA", "AAAAAAA", "BBBBBBB"}
	calls := 0
	svc.newCode = func(int) (string, error) { c := codes[calls]; calls++; return c, nil }

	code, _, err := svc.Shorten(ctx, "https://new.example")
	if err != nil {
		t.Fatal(err)
	}
	if code != "BBBBBBB" || calls != 3 {
		t.Errorf("code = %q after %d calls, want BBBBBBB after 3", code, calls)
	}
}

func TestServiceGivesUpAfterMaxAttempts(t *testing.T) {
	ctx := context.Background()
	mem := store.NewMemory()
	if _, err := mem.Create(ctx, "AAAAAAA", "https://taken.example", HashURL("https://taken.example")); err != nil {
		t.Fatal(err)
	}
	svc := NewService(mem, "")
	svc.newCode = func(int) (string, error) { return "AAAAAAA", nil }
	if _, _, err := svc.Shorten(ctx, "https://new.example"); err == nil {
		t.Fatal("expected error after exhausting attempts")
	}
}
