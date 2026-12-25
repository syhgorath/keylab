package cli

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

// GitHub'a giden iki küçük istemci (başlık ve JSON): yalnız HTTPS, yönlendirme izlenmez, gövde sınırlı. Yerel TLS sunucusuna httpTransport ile bağlanılır.

func tlsServer(t *testing.T, h http.HandlerFunc) *httptest.Server {
	t.Helper()
	ts := httptest.NewTLSServer(h)
	old := httpTransport
	httpTransport = ts.Client().Transport
	t.Cleanup(func() {
		httpTransport = old
		ts.Close()
	})
	return ts
}

func TestHTTPHeadReturnsLocationWithoutFollowing(t *testing.T) {
	var hits int32
	ts := tlsServer(t, func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		if r.Method != http.MethodHead {
			t.Errorf("yöntem %s, HEAD beklenirdi", r.Method)
		}
		if r.URL.Path == "/atla" {
			w.Header().Set("Location", "https://example.invalid/hedef")
			w.WriteHeader(http.StatusFound)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	if got := httpHead(ts.URL + "/atla"); got != "https://example.invalid/hedef" {
		t.Errorf("Location: %q", got)
	}
	if n := atomic.LoadInt32(&hits); n != 1 {
		t.Errorf("yönlendirme izlenmemeliydi: %d istek", n)
	}
	if got := httpHead(ts.URL + "/duz"); got != "" {
		t.Errorf("yönlendirmesiz yanıtta boş dönmeli: %q", got)
	}
	if got := HTTPHead(ts.URL + "/atla"); got != "https://example.invalid/hedef" {
		t.Errorf("dışa açık HTTPHead aynı sonucu vermeli: %q", got)
	}
}

func TestHTTPClientsRefuseNonHTTPS(t *testing.T) {
	var hits int32
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		atomic.AddInt32(&hits, 1)
		w.Header().Set("Location", "x")
	}))
	defer plain.Close()
	for _, u := range []string{plain.URL, "http://example.invalid/x", "ftp://example.invalid/x", "", "//example.invalid/x"} {
		if got := httpHead(u); got != "" {
			t.Errorf("httpHead(%q) = %q", u, got)
		}
		if got := httpJSON(u); got != "" {
			t.Errorf("httpJSON(%q) = %q", u, got)
		}
	}
	if n := atomic.LoadInt32(&hits); n != 0 {
		t.Errorf("HTTPS dışı adrese %d istek gitti", n)
	}
}

func TestHTTPJSONSendsAcceptAndLimitsBody(t *testing.T) {
	var accept string
	ts := tlsServer(t, func(w http.ResponseWriter, r *http.Request) {
		accept = r.Header.Get("Accept")
		if r.URL.Path == "/buyuk" {
			_, _ = w.Write([]byte(strings.Repeat("x", 3<<20)))
			return
		}
		_, _ = w.Write([]byte(`[{"tag_name":"v1.2.3"}]`))
	})
	if got := httpJSON(ts.URL + "/kucuk"); got != `[{"tag_name":"v1.2.3"}]` {
		t.Errorf("gövde: %q", got)
	}
	if accept != "application/vnd.github+json" {
		t.Errorf("Accept başlığı: %q", accept)
	}
	if got := httpJSON(ts.URL + "/buyuk"); len(got) != 1<<20 {
		t.Errorf("gövde 1 MiB ile sınırlanmalı: %d bayt", len(got))
	}
}

func TestHTTPClientsReturnEmptyOnConnectionFailure(t *testing.T) {
	ts := tlsServer(t, func(w http.ResponseWriter, r *http.Request) {})
	url := ts.URL
	ts.Close() // artık dinlemiyor
	if got := httpHead(url); got != "" {
		t.Errorf("httpHead: %q", got)
	}
	if got := httpJSON(url); got != "" {
		t.Errorf("httpJSON: %q", got)
	}
}

func TestHTTPClientDoesNotFollowRedirects(t *testing.T) {
	c := httpClient()
	if c.Timeout <= 0 {
		t.Error("zaman aşımı olmalı")
	}
	ts := tlsServer(t, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/baska", http.StatusFound)
	})
	resp, err := httpClient().Get(ts.URL + "/x")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusFound {
		t.Errorf("yönlendirme izlendi: %d", resp.StatusCode)
	}
}
