//go:build windows || darwin

package player

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"path"
	"runtime"
	"strings"
	"sync"
	"time"
	"watchit/internal/scraper"
)

func needsLocalTLSProxy(mediaURL string) bool {
	return runtime.GOOS == "darwin" && strings.HasPrefix(mediaURL, "https://")
}

// mediaProxy relays a single HTTPS media URL over local loopback HTTP using Go's native TLS stack,
// avoiding static OpenSSL CA-bundle failures in bundled macOS ffmpeg/ffprobe binaries.
type mediaProxy struct {
	targetURL string
	path      string
	localURL  string
	ln        net.Listener
	server    *http.Server
	client    *http.Client
	transport *http.Transport
	stopWatch func() bool
	closeOnce sync.Once
}

func startMediaProxy(parentCtx context.Context, targetURL string) (*mediaProxy, error) {
	tr := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		DisableCompression:    true,
		DialContext:           (&net.Dialer{Timeout: 15 * time.Second, KeepAlive: 30 * time.Second}).DialContext,
		TLSHandshakeTimeout:   15 * time.Second,
		ResponseHeaderTimeout: 25 * time.Second,
		MaxIdleConns:          8,
		IdleConnTimeout:       60 * time.Second,
	}
	client := &http.Client{
		Transport: tr,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 10 {
				return fmt.Errorf("too many redirects (%d)", len(via))
			}
			if len(via) > 0 {
				if ua := via[0].Header.Get("User-Agent"); ua != "" && req.Header.Get("User-Agent") == "" {
					req.Header.Set("User-Agent", ua)
				}
				if rng := via[0].Header.Get("Range"); rng != "" && req.Header.Get("Range") == "" {
					req.Header.Set("Range", rng)
				}
			}
			return nil
		},
	}
	p, err := startMediaProxyWithClient(parentCtx, targetURL, client)
	if err != nil {
		tr.CloseIdleConnections()
		return nil, err
	}
	p.transport = tr
	return p, nil
}

func startMediaProxyWithClient(parentCtx context.Context, targetURL string, client *http.Client) (*mediaProxy, error) {
	if client == nil {
		return nil, fmt.Errorf("media proxy requires an http client")
	}
	if _, err := url.ParseRequestURI(targetURL); err != nil {
		return nil, fmt.Errorf("invalid media url: %w", err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("media proxy listen: %w", err)
	}

	var randBuf [12]byte
	if _, err := rand.Read(randBuf[:]); err != nil {
		_ = ln.Close()
		return nil, fmt.Errorf("media proxy token: %w", err)
	}

	ext := ""
	if u, parseErr := url.Parse(targetURL); parseErr == nil {
		e := path.Ext(u.Path)
		if len(e) > 1 && len(e) <= 8 && !strings.ContainsAny(e, "/\\?&") {
			ext = e
		}
	}
	routePath := "/" + hex.EncodeToString(randBuf[:]) + ext

	p := &mediaProxy{
		targetURL: targetURL,
		path:      routePath,
		localURL:  "http://" + ln.Addr().String() + routePath,
		ln:        ln,
		client:    client,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		p.serve(parentCtx, w, r)
	})
	p.server = &http.Server{Handler: mux}

	if parentCtx != nil {
		p.stopWatch = context.AfterFunc(parentCtx, func() {
			p.Close()
		})
	}

	go func() {
		_ = p.server.Serve(ln)
	}()

	return p, nil
}

func (p *mediaProxy) URL() string {
	return p.localURL
}

func (p *mediaProxy) Close() {
	p.closeOnce.Do(func() {
		if p.stopWatch != nil {
			p.stopWatch()
		}
		if p.server != nil {
			_ = p.server.Close()
		}
		if p.ln != nil {
			_ = p.ln.Close()
		}
		if p.transport != nil {
			p.transport.CloseIdleConnections()
		}
	})
}

func (p *mediaProxy) serve(parentCtx context.Context, w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != p.path {
		http.NotFound(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	reqCtx := r.Context()
	if parentCtx != nil {
		var cancel context.CancelFunc
		reqCtx, cancel = context.WithCancel(r.Context())
		defer cancel()
		stop := context.AfterFunc(parentCtx, cancel)
		defer stop()
	}

	upReq, err := http.NewRequestWithContext(reqCtx, r.Method, p.targetURL, nil)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	upReq.Header.Set("User-Agent", scraper.UserAgent)
	for _, h := range []string{"Range", "If-Range", "Accept"} {
		if v := r.Header.Get(h); v != "" {
			upReq.Header.Set(h, v)
		}
	}

	resp, err := p.client.Do(upReq)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadGateway)
		return
	}
	defer resp.Body.Close()

	dst := w.Header()
	for _, h := range []string{"Content-Type", "Content-Length", "Content-Range", "Accept-Ranges", "ETag", "Last-Modified"} {
		if v := resp.Header.Get(h); v != "" {
			dst.Set(h, v)
		}
	}
	w.WriteHeader(resp.StatusCode)
	if r.Method != http.MethodHead {
		_, _ = io.Copy(w, resp.Body)
	}
}
