//go:build windows || darwin

package player

import (
	"context"
	"net/http"
	"runtime"
	"strings"
	"watchit/internal/mediacache"
)

func needsLocalTLSProxy(mediaURL string) bool {
	return runtime.GOOS == "darwin" && strings.HasPrefix(mediaURL, "https://") && !isLoopbackURL(mediaURL)
}

func needsLocalProxy(mediaURL string) bool {
	return isHTTPURL(mediaURL) && !isLoopbackURL(mediaURL)
}

func isLoopbackURL(u string) bool {
	return strings.HasPrefix(u, "http://127.0.0.1:") ||
		strings.HasPrefix(u, "http://localhost:") ||
		strings.HasPrefix(u, "http://[::1]:")
}

// mediaProxy wraps mediacache.Proxy to provide a local loopback proxy backed by Go's native TLS stack.
type mediaProxy = mediacache.Proxy

func startMediaProxy(parentCtx context.Context, targetURL string) (*mediaProxy, error) {
	return mediacache.StartProxy(parentCtx, nil, targetURL, nil)
}

func startMediaProxyWithClient(parentCtx context.Context, targetURL string, client *http.Client) (*mediaProxy, error) {
	return mediacache.StartProxy(parentCtx, nil, targetURL, client)
}
