package ui

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gravity-ds/hass-pc-service/agent/internal/config"
)

const testCSRFToken = "csrf-test-token"

func testGuard(t *testing.T) http.Handler {
	t.Helper()
	store, err := config.LoadOrCreate(filepath.Join(t.TempDir(), "config.json"))
	if err != nil {
		t.Fatal(err)
	}
	server := &Server{store: store, csrfToken: testCSRFToken}
	return server.withLocalOrigin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
}

func requestWithHost(method, target, host string) *http.Request {
	req := httptest.NewRequest(method, target, nil)
	req.Host = host
	return req
}

func TestGuardRejectsForeignHost(t *testing.T) {
	handler := testGuard(t)
	for _, host := range []string{"evil.example:8766", "192.168.1.114:8766", "127.0.0.1:9999", ""} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, requestWithHost(http.MethodGet, "http://127.0.0.1:8766/", host))
		if rec.Code != http.StatusForbidden {
			t.Fatalf("host %q: status = %d, want 403", host, rec.Code)
		}
	}
	for _, host := range []string{"127.0.0.1:8766", "localhost:8766", "[::1]:8766", "LOCALHOST:8766"} {
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, requestWithHost(http.MethodGet, "http://127.0.0.1:8766/", host))
		if rec.Code != http.StatusNoContent {
			t.Fatalf("host %q: status = %d, want 204", host, rec.Code)
		}
	}
}

func TestGuardSetsCSRFCookieOnGet(t *testing.T) {
	handler := testGuard(t)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, requestWithHost(http.MethodGet, "http://127.0.0.1:8766/", "127.0.0.1:8766"))
	cookie := rec.Result().Cookies()
	if len(cookie) != 1 {
		t.Fatalf("cookies = %v, want one", cookie)
	}
	got := cookie[0]
	if got.Name != csrfCookieName || got.Value != testCSRFToken {
		t.Fatalf("cookie = %s=%s", got.Name, got.Value)
	}
	if !got.HttpOnly || got.SameSite != http.SameSiteStrictMode {
		t.Fatalf("cookie flags not hardened: %+v", got)
	}
}

func TestGuardRequiresCSRFCookieOnPost(t *testing.T) {
	handler := testGuard(t)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, requestWithHost(http.MethodPost, "http://127.0.0.1:8766/window", "127.0.0.1:8766"))
	if rec.Code != http.StatusForbidden {
		t.Fatalf("POST without cookie status = %d, want 403", rec.Code)
	}

	req := requestWithHost(http.MethodPost, "http://127.0.0.1:8766/window", "127.0.0.1:8766")
	req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: testCSRFToken})
	rec = httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("POST with cookie status = %d, want 204", rec.Code)
	}
}

func TestGuardRejectsCrossSitePost(t *testing.T) {
	handler := testGuard(t)
	cases := []struct {
		name   string
		origin string
		site   string
	}{
		{name: "foreign origin", origin: "http://evil.example"},
		{name: "null origin", origin: "null"},
		{name: "cross-site fetch", site: "cross-site"},
		{name: "same-site fetch", site: "same-site"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := requestWithHost(http.MethodPost, "http://127.0.0.1:8766/window", "127.0.0.1:8766")
			req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: testCSRFToken})
			if tc.origin != "" {
				req.Header.Set("Origin", tc.origin)
			}
			if tc.site != "" {
				req.Header.Set("Sec-Fetch-Site", tc.site)
			}
			rec := httptest.NewRecorder()
			handler.ServeHTTP(rec, req)
			if rec.Code != http.StatusForbidden {
				t.Fatalf("status = %d, want 403", rec.Code)
			}
		})
	}

	req := requestWithHost(http.MethodPost, "http://127.0.0.1:8766/window", "127.0.0.1:8766")
	req.AddCookie(&http.Cookie{Name: csrfCookieName, Value: testCSRFToken})
	req.Header.Set("Origin", "http://127.0.0.1:8766")
	req.Header.Set("Sec-Fetch-Site", "same-origin")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("same-origin POST status = %d, want 204", rec.Code)
	}
}

func TestUIHeaders(t *testing.T) {
	handler := testGuard(t)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, requestWithHost(http.MethodGet, "http://127.0.0.1:8766/", "127.0.0.1:8766"))
	headers := rec.Result().Header
	for key, want := range map[string]string{
		"X-Frame-Options":        "DENY",
		"X-Content-Type-Options": "nosniff",
		"Referrer-Policy":        "no-referrer",
	} {
		if got := headers.Get(key); !strings.EqualFold(got, want) {
			t.Fatalf("%s = %q, want %q", key, got, want)
		}
	}
}
