package middleware

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCanonicalRedirect(t *testing.T) {
	h := CanonicalRedirect("https://fazrilsh.com")(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest(http.MethodGet, "/blog/building-scalable-apis?ref=tw", nil)
	req.Host = "www.fazrilsh.com"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusMovedPermanently {
		t.Fatalf("expected 301, got %d", rec.Code)
	}
	if loc := rec.Header().Get("Location"); loc != "https://fazrilsh.com/blog/building-scalable-apis?ref=tw" {
		t.Fatalf("unexpected Location: %q", loc)
	}

	reqApex := httptest.NewRequest(http.MethodGet, "/blog", nil)
	reqApex.Host = "fazrilsh.com"
	recApex := httptest.NewRecorder()
	h.ServeHTTP(recApex, reqApex)
	if recApex.Code != http.StatusOK {
		t.Fatalf("expected apex host 200, got %d", recApex.Code)
	}
}

func TestGzipAndSecurityHeaders(t *testing.T) {
	h := Chain(
		http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = io.WriteString(w, "<html><body>Hello portfolio</body></html>")
		}),
		SecurityHeaders(),
		Gzip(),
	)

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Header().Get("X-Content-Type-Options") != "nosniff" {
		t.Fatal("missing X-Content-Type-Options")
	}
	if rec.Header().Get("X-Frame-Options") != "DENY" {
		t.Fatal("missing X-Frame-Options")
	}
	if rec.Header().Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected gzip Content-Encoding, got %q", rec.Header().Get("Content-Encoding"))
	}
	gr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatal(err)
	}
	defer gr.Close()
	body, _ := io.ReadAll(gr)
	if !strings.Contains(string(body), "Hello portfolio") {
		t.Fatalf("unexpected unzipped body: %q", string(body))
	}
}

func TestRecover(t *testing.T) {
	h := Recover()(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom")
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 after panic, got %d", rec.Code)
	}
}
