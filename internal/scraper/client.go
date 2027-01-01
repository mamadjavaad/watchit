package scraper

import (
	"context"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	BaseURL            = "https://www.myf2mi.top"
	FallbackBaseURL    = "https://myfilm2mx.top"
	DynamicRedirectURL = "https://fmdynamic.sidequest.dpdns.org"
	CDNBaseURL         = "https://intocdn.top"
	UserAgent          = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
)

var activeBaseURLVal atomic.Value

func init() {
	activeBaseURLVal.Store(BaseURL)
}

// ActiveBaseURL returns the latest working site origin used by WatchIt.
func ActiveBaseURL() string {
	if v, ok := activeBaseURLVal.Load().(string); ok && v != "" {
		return v
	}
	return BaseURL
}

// ErrGeoBlocked indicates the CDN returned HTTP 503 or an Iran-IP restriction page.
var ErrGeoBlocked = errors.New("downloads/streams require turning off VPN (Iran IP only / HTTP 503)")

type cacheEntry struct {
	data      []byte
	expiresAt time.Time
}

// Client is an optimized HTTP/2-capable scraper client with in-memory TTL caching and domain failover.
type Client struct {
	httpClient    *http.Client
	baseURL       string
	fallbackBases []string
	dynamicURL    string
	cdnURL        string

	mu         sync.RWMutex
	knownHosts map[string]struct{}
	cache      map[string]cacheEntry
}

// NewClient creates a new scraper Client with connection pooling, caching, and multi-domain failover.
func NewClient() *Client {
	tr := &http.Transport{
		MaxIdleConns:        32,
		MaxIdleConnsPerHost: 16,
		IdleConnTimeout:     90 * time.Second,
		ForceAttemptHTTP2:   true,
	}
	c := &Client{
		httpClient: &http.Client{
			Transport: tr,
			Timeout:   25 * time.Second,
		},
		baseURL:       BaseURL,
		fallbackBases: []string{BaseURL, FallbackBaseURL},
		dynamicURL:    DynamicRedirectURL,
		cdnURL:        CDNBaseURL,
		knownHosts:    make(map[string]struct{}),
		cache:         make(map[string]cacheEntry),
	}
	c.recordKnownHost(BaseURL)
	c.recordKnownHost(FallbackBaseURL)
	return c
}

// FetchBytes retrieves raw response bytes with optional TTL caching.
func (c *Client) FetchBytes(ctx context.Context, rawURL string, ttl time.Duration, accept string) ([]byte, int, error) {
	body, status, _, err := c.fetchBytesWithFinalURL(ctx, rawURL, ttl, accept)
	return body, status, err
}

func (c *Client) fetchBytesWithFinalURL(ctx context.Context, rawURL string, ttl time.Duration, accept string) ([]byte, int, string, error) {
	if ttl > 0 {
		c.mu.RLock()
		ent, ok := c.cache[rawURL]
		c.mu.RUnlock()
		if ok && time.Now().Before(ent.expiresAt) {
			return ent.data, http.StatusOK, rawURL, nil
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, 0, "", err
	}
	req.Header.Set("User-Agent", UserAgent)
	req.Header.Set("Accept-Language", "fa-IR,fa;q=0.9,en-US;q=0.8,en;q=0.7")
	if accept != "" {
		req.Header.Set("Accept", accept)
	} else {
		req.Header.Set("Accept", "text/html,application/xhtml+xml,application/xml;q=0.9,*/*;q=0.8")
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, 0, "", err
	}
	defer resp.Body.Close()

	finalURL := rawURL
	if resp.Request != nil && resp.Request.URL != nil {
		finalURL = resp.Request.URL.String()
	}

	// Limit body read to 8MB to avoid memory spikes.
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	if err != nil {
		return nil, resp.StatusCode, finalURL, err
	}

	if resp.StatusCode == http.StatusServiceUnavailable {
		return body, resp.StatusCode, finalURL, ErrGeoBlocked
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		bodyStr := string(body)
		if strings.Contains(bodyStr, "محدود به IP ایران") || strings.Contains(bodyStr, "Download unavailable") {
			return body, resp.StatusCode, finalURL, ErrGeoBlocked
		}
		return body, resp.StatusCode, finalURL, fmt.Errorf("HTTP %d from %s", resp.StatusCode, rawURL)
	}

	bodyStr := string(body)
	if strings.Contains(bodyStr, "محدود به IP ایران") && strings.Contains(bodyStr, "Download unavailable") {
		return body, resp.StatusCode, finalURL, ErrGeoBlocked
	}

	if ttl > 0 {
		c.mu.Lock()
		c.cache[rawURL] = cacheEntry{
			data:      body,
			expiresAt: time.Now().Add(ttl),
		}
		c.mu.Unlock()
	}
	return body, resp.StatusCode, finalURL, nil
}

// ClearCache clears all cached HTML and search responses.
func (c *Client) ClearCache() {
	c.mu.Lock()
	c.cache = make(map[string]cacheEntry)
	c.mu.Unlock()
}

// ResolvePageURL resolves a relative site path against the currently active base URL.
func (c *Client) ResolvePageURL(raw string) string {
	raw = strings.TrimSpace(html.UnescapeString(raw))
	if raw == "" {
		return ""
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") || strings.HasPrefix(strings.ToLower(raw), "archive://") {
		return raw
	}
	if strings.HasPrefix(raw, "//") {
		return "https:" + raw
	}
	base := c.ActiveBaseURL()
	u, err := url.Parse(base)
	if err != nil {
		return base + "/" + strings.TrimLeft(raw, "/")
	}
	ref, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	return u.ResolveReference(ref).String()
}

// ResolveImageURL resolves poster/banner paths, preferring intocdn.top for /wp-content/.
func (c *Client) ResolveImageURL(raw string) string {
	raw = strings.TrimSpace(html.UnescapeString(raw))
	if raw == "" || strings.HasPrefix(raw, "data:") {
		return ""
	}
	if strings.HasPrefix(raw, "http://") || strings.HasPrefix(raw, "https://") {
		return raw
	}
	if strings.HasPrefix(raw, "//") {
		return "https:" + raw
	}
	if strings.HasPrefix(raw, "/wp-content/") {
		return c.cdnURL + raw
	}
	base := c.ActiveBaseURL()
	if strings.HasPrefix(raw, "/") {
		return base + raw
	}
	return base + "/" + raw
}

var (
	reTags  = regexp.MustCompile(`(?s)<[^>]*>`)
	reSpace = regexp.MustCompile(`\s+`)
)

func stripTags(s string) string {
	return reTags.ReplaceAllString(s, " ")
}

func cleanText(s string) string {
	s = stripTags(s)
	s = html.UnescapeString(s)
	s = strings.ReplaceAll(s, "\u200c", "\u200c") // preserve ZWNJ for Persian shaping
	s = reSpace.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

func extractAttr(tag, attr string) string {
	lowerTag := strings.ToLower(tag)
	lowerAttr := strings.ToLower(attr)
	searchFrom := 0
	for {
		idx := strings.Index(lowerTag[searchFrom:], lowerAttr)
		if idx < 0 {
			return ""
		}
		pos := searchFrom + idx
		// Ensure word boundary before attribute name
		if pos > 0 {
			prev := lowerTag[pos-1]
			if prev != ' ' && prev != '\t' && prev != '\n' && prev != '\r' && prev != '<' {
				searchFrom = pos + len(lowerAttr)
				continue
			}
		}
		after := pos + len(lowerAttr)
		for after < len(tag) && (tag[after] == ' ' || tag[after] == '\t' || tag[after] == '\n' || tag[after] == '\r') {
			after++
		}
		if after >= len(tag) || tag[after] != '=' {
			searchFrom = after
			continue
		}
		after++
		for after < len(tag) && (tag[after] == ' ' || tag[after] == '\t' || tag[after] == '\n' || tag[after] == '\r') {
			after++
		}
		if after >= len(tag) {
			return ""
		}
		quote := tag[after]
		if quote == '"' || quote == '\'' {
			end := strings.IndexByte(tag[after+1:], quote)
			if end < 0 {
				return ""
			}
			return html.UnescapeString(tag[after+1 : after+1+end])
		}
		end := after
		for end < len(tag) && tag[end] != ' ' && tag[end] != '\t' && tag[end] != '>' {
			end++
		}
		return html.UnescapeString(tag[after:end])
	}
}

// findBalancedTag extracts the full `<tag ...>...</tag>` substring starting at startIdx.
func findBalancedTag(doc string, startIdx int, tagName string) (string, int) {
	if startIdx < 0 || startIdx >= len(doc) {
		return "", -1
	}
	lowerDoc := strings.ToLower(doc)
	lowerTag := strings.ToLower(tagName)
	openPrefix := "<" + lowerTag
	closePrefix := "</" + lowerTag

	depth := 0
	i := startIdx
	n := len(doc)
	for i < n {
		lt := strings.IndexByte(doc[i:], '<')
		if lt < 0 {
			break
		}
		pos := i + lt
		if strings.HasPrefix(lowerDoc[pos:], "<!--") {
			endComment := strings.Index(doc[pos+4:], "-->")
			if endComment < 0 {
				break
			}
			i = pos + 4 + endComment + 3
			continue
		}
		if strings.HasPrefix(lowerDoc[pos:], closePrefix) {
			nextIdx := pos + len(closePrefix)
			if nextIdx < n && (doc[nextIdx] == '>' || doc[nextIdx] == ' ' || doc[nextIdx] == '\t' || doc[nextIdx] == '\n' || doc[nextIdx] == '\r') {
				gt := strings.IndexByte(doc[nextIdx:], '>')
				if gt < 0 {
					break
				}
				depth--
				endPos := nextIdx + gt + 1
				if depth <= 0 {
					return doc[startIdx:endPos], endPos
				}
				i = endPos
				continue
			}
		}
		if strings.HasPrefix(lowerDoc[pos:], openPrefix) {
			nextIdx := pos + len(openPrefix)
			if nextIdx < n && (doc[nextIdx] == '>' || doc[nextIdx] == ' ' || doc[nextIdx] == '\t' || doc[nextIdx] == '\n' || doc[nextIdx] == '\r' || doc[nextIdx] == '/') {
				tagEnd, selfClosing := findTagEnd(doc, pos)
				if tagEnd < 0 {
					break
				}
				if !selfClosing {
					depth++
				} else if depth == 0 {
					return doc[startIdx:tagEnd], tagEnd
				}
				i = tagEnd
				continue
			}
		}
		i = pos + 1
	}
	return doc[startIdx:], len(doc)
}

func findTagEnd(doc string, pos int) (int, bool) {
	inQuote := byte(0)
	for i := pos + 1; i < len(doc); i++ {
		ch := doc[i]
		if inQuote != 0 {
			if ch == inQuote {
				inQuote = 0
			}
			continue
		}
		if ch == '"' || ch == '\'' {
			inQuote = ch
			continue
		}
		if ch == '>' {
			selfClosing := i > pos && doc[i-1] == '/'
			return i + 1, selfClosing
		}
	}
	return -1, false
}

// extractTagByID finds `<tagName ... id="targetID" ...>...</tagName>` in doc.
func extractTagByID(doc, tagName, targetID string) string {
	lowerDoc := strings.ToLower(doc)
	openPrefix := "<" + strings.ToLower(tagName)
	search := 0
	for {
		idx := strings.Index(lowerDoc[search:], openPrefix)
		if idx < 0 {
			return ""
		}
		pos := search + idx
		nextIdx := pos + len(openPrefix)
		if nextIdx < len(doc) && (doc[nextIdx] == '>' || doc[nextIdx] == ' ' || doc[nextIdx] == '\t' || doc[nextIdx] == '\n' || doc[nextIdx] == '\r') {
			tagEnd, _ := findTagEnd(doc, pos)
			if tagEnd < 0 {
				return ""
			}
			openTag := doc[pos:tagEnd]
			if extractAttr(openTag, "id") == targetID {
				block, _ := findBalancedTag(doc, pos, tagName)
				return block
			}
			search = tagEnd
		} else {
			search = nextIdx
		}
	}
}
