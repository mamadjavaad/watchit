package scraper

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
)

const failoverAttemptTimeout = 12 * time.Second

var (
	reMetaRefresh = regexp.MustCompile(`(?is)<meta[^>]+http-equiv\s*=\s*["']?refresh["']?[^>]+content\s*=\s*["'][^"']*url\s*=\s*([^"'\s>;]+)`)
	reJSLocation  = regexp.MustCompile(`(?is)(?:window\.)?location(?:\.href)?\s*(?:=|\.replace\(|\.assign\()\s*["'](https?://[^"']+)["']`)
)

// ActiveBaseURL returns the client's currently active site origin (scheme://host).
func (c *Client) ActiveBaseURL() string {
	c.mu.RLock()
	base := c.baseURL
	c.mu.RUnlock()
	if base != "" {
		return base
	}
	return BaseURL
}

func (c *Client) setBaseURL(origin string) {
	norm := normalizeOrigin(origin)
	if norm == "" {
		return
	}
	c.mu.Lock()
	c.baseURL = norm
	if u, err := url.Parse(norm); err == nil {
		if h := stripWWW(u.Host); h != "" {
			if c.knownHosts == nil {
				c.knownHosts = make(map[string]struct{})
			}
			c.knownHosts[h] = struct{}{}
		}
	}
	c.mu.Unlock()
	activeBaseURLVal.Store(norm)
}

func (c *Client) recordKnownHost(rawURL string) {
	u, err := url.Parse(rawURL)
	if err != nil || u.Host == "" {
		return
	}
	key := stripWWW(u.Host)
	if key == "" {
		return
	}
	c.mu.Lock()
	if c.knownHosts == nil {
		c.knownHosts = make(map[string]struct{})
	}
	c.knownHosts[key] = struct{}{}
	c.mu.Unlock()
}

func (c *Client) isKnownSiteHost(host string) bool {
	key := stripWWW(host)
	if key == "" {
		return false
	}
	c.mu.RLock()
	_, ok := c.knownHosts[key]
	c.mu.RUnlock()
	return ok
}

func normalizeOrigin(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	scheme := strings.ToLower(u.Scheme)
	if scheme != "http" && scheme != "https" {
		return ""
	}
	hostname := strings.ToLower(u.Hostname())
	if strings.HasPrefix(hostname, "10.10.34.") {
		return ""
	}
	return scheme + "://" + u.Host
}

// originDedupKey normalizes a host for deduplication, stripping "www." and default ports
// while keeping non-default ports distinct (e.g. local test servers on 127.0.0.1).
func originDedupKey(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" {
		return ""
	}
	host := strings.ToLower(u.Hostname())
	host = strings.TrimPrefix(host, "www.")
	port := u.Port()
	if port != "" && !((u.Scheme == "http" && port == "80") || (u.Scheme == "https" && port == "443")) {
		return host + ":" + port
	}
	return host
}

func stripWWW(host string) string {
	h := strings.ToLower(strings.TrimSpace(host))
	if idx := strings.IndexByte(h, ':'); idx >= 0 {
		h = h[:idx]
	}
	return strings.TrimPrefix(h, "www.")
}

func (c *Client) isDynamicHost(origin string) bool {
	if c.dynamicURL == "" {
		return false
	}
	return originDedupKey(origin) != "" && originDedupKey(origin) == originDedupKey(c.dynamicURL)
}

func (c *Client) candidateOrigins() []string {
	seen := make(map[string]struct{})
	var out []string
	add := func(raw string) {
		norm := normalizeOrigin(raw)
		if norm == "" {
			return
		}
		k := originDedupKey(norm)
		if _, exists := seen[k]; exists {
			return
		}
		seen[k] = struct{}{}
		out = append(out, norm)
	}
	add(c.ActiveBaseURL())
	for _, b := range c.fallbackBases {
		add(b)
	}
	return out
}

func (c *Client) resolveDynamicOrigin(ctx context.Context) (string, error) {
	if c.dynamicURL == "" {
		return "", fmt.Errorf("no dynamic redirect URL configured")
	}
	dynCtx, cancel := context.WithTimeout(ctx, failoverAttemptTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(dynCtx, http.MethodGet, c.dynamicURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	req.Header.Set("Accept-Language", "fa-IR,fa;q=0.9,en-US;q=0.8,en;q=0.7")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.Request != nil && resp.Request.URL != nil {
		finalOrig := normalizeOrigin(resp.Request.URL.String())
		if finalOrig != "" && !c.isDynamicHost(finalOrig) {
			return finalOrig, nil
		}
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil {
		return "", err
	}
	doc := string(body)

	if m := reMetaRefresh.FindStringSubmatch(doc); len(m) > 1 {
		target := strings.Trim(m[1], `"' `)
		if orig := normalizeOrigin(target); orig != "" && !c.isDynamicHost(orig) {
			return orig, nil
		}
	}
	if m := reJSLocation.FindStringSubmatch(doc); len(m) > 1 {
		target := strings.Trim(m[1], `"' `)
		if orig := normalizeOrigin(target); orig != "" && !c.isDynamicHost(orig) {
			return orig, nil
		}
	}

	return "", fmt.Errorf("dynamic redirector %s did not redirect to a valid domain", c.dynamicURL)
}

func (c *Client) fetchSiteWithFailover(
	ctx context.Context,
	pathAndQuery string,
	ttl time.Duration,
	accept string,
	validate func(body []byte) bool,
) (body []byte, usedURL string, err error) {
	if !strings.HasPrefix(pathAndQuery, "/") {
		pathAndQuery = "/" + pathAndQuery
	}

	candidates := c.candidateOrigins()
	tried := make(map[string]struct{}, len(candidates)+1)
	var (
		lastErr error
		sawGeo  bool
	)

	tryOrigin := func(origin string) ([]byte, string, bool) {
		targetURL := origin + pathAndQuery
		attCtx, cancel := context.WithTimeout(ctx, failoverAttemptTimeout)
		defer cancel()

		data, _, finalURL, fErr := c.fetchBytesWithFinalURL(attCtx, targetURL, ttl, accept)
		if fErr != nil {
			if errors.Is(fErr, ErrGeoBlocked) {
				sawGeo = true
			}
			lastErr = fErr
			return nil, "", false
		}
		if validate != nil && !validate(data) {
			// Evict invalid (e.g., ISP filtering page) cached payload so retries don't stick on it.
			c.mu.Lock()
			delete(c.cache, targetURL)
			c.mu.Unlock()
			lastErr = fmt.Errorf("unexpected response content from %s", targetURL)
			return nil, "", false
		}

		canonicalOrigin := origin
		canonicalURL := targetURL
		if finalOrig := normalizeOrigin(finalURL); finalOrig != "" && !c.isDynamicHost(finalOrig) {
			canonicalOrigin = finalOrig
			if finalURL != "" {
				canonicalURL = finalURL
			}
		}
		c.setBaseURL(canonicalOrigin)
		if ttl > 0 && canonicalURL != targetURL {
			c.mu.Lock()
			c.cache[canonicalURL] = cacheEntry{
				data:      data,
				expiresAt: time.Now().Add(ttl),
			}
			c.mu.Unlock()
		}
		return data, canonicalURL, true
	}

	for _, origin := range candidates {
		tried[originDedupKey(origin)] = struct{}{}
		if data, canonicalURL, ok := tryOrigin(origin); ok {
			return data, canonicalURL, nil
		}
	}

	// All static domains failed — ask the dynamic redirector for the latest mirror.
	if dynOrigin, dynErr := c.resolveDynamicOrigin(ctx); dynErr == nil && dynOrigin != "" {
		if _, already := tried[originDedupKey(dynOrigin)]; !already {
			c.recordKnownHost(dynOrigin)
			if data, canonicalURL, ok := tryOrigin(dynOrigin); ok {
				return data, canonicalURL, nil
			}
		}
	} else if dynErr != nil && lastErr == nil {
		lastErr = dynErr
	}

	if sawGeo {
		return nil, "", ErrGeoBlocked
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("all WatchIt domains failed for %s", pathAndQuery)
	}
	return nil, "", lastErr
}
