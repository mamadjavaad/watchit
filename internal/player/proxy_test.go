//go:build windows || darwin

package player

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"
)

func TestMediaProxyStreamsRangeAndHeaders(t *testing.T) {
	payload := make([]byte, 1024)
	for i := range payload {
		payload[i] = byte(i % 251)
	}
	modTime := time.Date(2025, 1, 2, 3, 4, 5, 0, time.UTC)

	var seenUA string
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenUA = r.Header.Get("User-Agent")
		w.Header().Set("Content-Type", "video/x-matroska")
		http.ServeContent(w, r, "sample.mkv", modTime, bytes.NewReader(payload))
	}))
	defer srv.Close()

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	proxy, err := startMediaProxyWithClient(ctx, srv.URL+"/movies/sample.mkv", srv.Client())
	if err != nil {
		t.Fatalf("startMediaProxyWithClient: %v", err)
	}
	defer proxy.Close()

	parsed, err := url.Parse(proxy.URL())
	if err != nil {
		t.Fatalf("parse proxy url: %v", err)
	}
	if parsed.Hostname() != "127.0.0.1" {
		t.Fatalf("expected loopback host 127.0.0.1, got %q", parsed.Hostname())
	}
	if !strings.HasSuffix(parsed.Path, ".mkv") {
		t.Fatalf("expected .mkv suffix preserved in proxy path, got %q", parsed.Path)
	}

	// Full GET
	resp, err := http.Get(proxy.URL())
	if err != nil {
		t.Fatalf("GET proxy: %v", err)
	}
	body, err := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatalf("read full GET body: %v", err)
	}
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK, got %d", resp.StatusCode)
	}
	if resp.Header.Get("Content-Type") != "video/x-matroska" {
		t.Fatalf("unexpected Content-Type: %q", resp.Header.Get("Content-Type"))
	}
	if !bytes.Equal(body, payload) {
		t.Fatalf("full GET payload mismatch: got %d bytes, want %d bytes", len(body), len(payload))
	}
	if seenUA == "" {
		t.Fatalf("expected User-Agent to be forwarded")
	}

	// Range GET
	req, err := http.NewRequest(http.MethodGet, proxy.URL(), nil)
	if err != nil {
		t.Fatalf("new range request: %v", err)
	}
	req.Header.Set("Range", "bytes=100-199")
	resp, err = http.DefaultClient.Do(req)
	if err != nil {
		t.Fatalf("range GET proxy: %v", err)
	}
	body, err = io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if err != nil {
		t.Fatalf("read range body: %v", err)
	}
	if resp.StatusCode != http.StatusPartialContent {
		t.Fatalf("expected 206 Partial Content, got %d", resp.StatusCode)
	}
	if got := resp.Header.Get("Content-Range"); got != "bytes 100-199/1024" {
		t.Fatalf("unexpected Content-Range: %q", got)
	}
	if !bytes.Equal(body, payload[100:200]) {
		t.Fatalf("range GET payload mismatch")
	}

	// HEAD
	resp, err = http.Head(proxy.URL())
	if err != nil {
		t.Fatalf("HEAD proxy: %v", err)
	}
	headBody, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected 200 OK on HEAD, got %d", resp.StatusCode)
	}
	if resp.Header.Get("Content-Length") != "1024" {
		t.Fatalf("expected Content-Length 1024 on HEAD, got %q", resp.Header.Get("Content-Length"))
	}
	if len(headBody) != 0 {
		t.Fatalf("expected empty body on HEAD, got %d bytes", len(headBody))
	}

	// Wrong path
	wrongURL := "http://" + parsed.Host + "/wrong.mkv"
	resp, err = http.Get(wrongURL)
	if err != nil {
		t.Fatalf("wrong path GET: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusNotFound {
		t.Fatalf("expected 404 for wrong path, got %d", resp.StatusCode)
	}
}

func TestBundledFFprobeThroughMediaProxy(t *testing.T) {
	ffprobePath := os.Getenv("WATCHIT_TEST_FFPROBE")
	if ffprobePath == "" {
		t.Skip("WATCHIT_TEST_FFPROBE not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	_, err := Probe(ctx, ffprobePath, "https://example.com")
	if err == nil {
		t.Fatalf("expected non-media URL probe to return an error (no video stream / invalid data)")
	}
	msg := strings.ToLower(err.Error())
	for _, bad := range []string{"certificate verify failed", "0a000086", "502"} {
		if strings.Contains(msg, bad) {
			t.Fatalf("TLS proxy failed with %q: %v", bad, err)
		}
	}
	t.Logf("Probe reached upstream cleanly through Go TLS proxy (expected non-video error): %v", err)
}
