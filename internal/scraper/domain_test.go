package scraper

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
)

const testHomeHTML = `<html><body>
<section id="carougsel-posts1" class="posts-splide">
  <div class="row mb-4"><div class="col"><p id="carougsel-posts1-title" class="fsz-22 fw-900">فیلم‌های به روز شده</p></div></div>
  <article class="post-item">
    <a href="/11991/tt1877830/" class="stretched-link"><h2 class="entry-title">The Batman</h2></a>
    <img src="/wp-content/uploads/batman.jpg">
  </article>
</section>
</body></html>`

const testSearchJSON = `[{"post_id":"11991","title":"The Batman","title_fa":"بتمن","url":"/11991/tt1877830/","image":"/wp-content/uploads/batman.jpg","rating":"7.8","year":"2022","type":"movie"}]`

const testDetailHTML = `<html><body>
<section id="post-intro"><h1 class="entry-title">The Batman</h1></section>
<section id="downloads"><div class="box"><p class="title">دوبله فارسی</p><a href="https://pebblecdn.ir/The.Batman.1080p.mkv">1080p</a></div></section>
</body></html>`

func newTestFailoverClient(primary, fallback, dynamic string) *Client {
	c := NewClient()
	c.fallbackBases = []string{primary, fallback}
	c.dynamicURL = dynamic
	c.setBaseURL(primary)
	c.recordKnownHost(primary)
	c.recordKnownHost(fallback)
	return c
}

func TestFailoverPrimaryToFallbackDomain(t *testing.T) {
	origGlobal := ActiveBaseURL()
	defer activeBaseURLVal.Store(origGlobal)

	var primaryHits atomic.Int32
	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		primaryHits.Add(1)
		http.Error(w, "upstream down", http.StatusBadGateway)
	}))
	defer primary.Close()

	var fallbackHits atomic.Int32
	fallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		fallbackHits.Add(1)
		if strings.HasPrefix(r.URL.Path, "/quick-search") {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(testSearchJSON))
			return
		}
		_, _ = w.Write([]byte(testHomeHTML))
	}))
	defer fallback.Close()

	c := newTestFailoverClient(primary.URL, fallback.URL, "")
	home, err := c.FetchHome(context.Background())
	if err != nil {
		t.Fatalf("FetchHome failed: %v", err)
	}
	if len(home.Sections) == 0 || len(home.Sections[0].Items) == 0 {
		t.Fatalf("expected parsed home items, got %+v", home)
	}
	if got := c.ActiveBaseURL(); got != fallback.URL {
		t.Fatalf("expected ActiveBaseURL=%s, got %s", fallback.URL, got)
	}
	if primaryHits.Load() != 1 {
		t.Fatalf("expected 1 primary hit, got %d", primaryHits.Load())
	}

	// Subsequent search should hit the newly active fallback directly without retrying dead primary.
	results, err := c.Search(context.Background(), "batman")
	if err != nil {
		t.Fatalf("Search failed: %v", err)
	}
	if len(results) != 1 || results[0].Title != "The Batman" {
		t.Fatalf("unexpected search results: %+v", results)
	}
	if primaryHits.Load() != 1 {
		t.Fatalf("expected dead primary to be skipped after failover, got %d hits", primaryHits.Load())
	}
	if fallbackHits.Load() < 2 {
		t.Fatalf("expected fallback to handle both home and search, got %d hits", fallbackHits.Load())
	}
}

func TestFailoverToDynamicRedirectorHTTP302(t *testing.T) {
	origGlobal := ActiveBaseURL()
	defer activeBaseURLVal.Store(origGlobal)

	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusInternalServerError)
	}))
	defer primary.Close()

	// Simulate ISP block page returning HTTP 200 with no movies
	fallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<html><body><h1>Access Denied</h1></body></html>`))
	}))
	defer fallback.Close()

	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(testHomeHTML))
	}))
	defer mirror.Close()

	dynamic := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, mirror.URL+"/", http.StatusFound)
	}))
	defer dynamic.Close()

	c := newTestFailoverClient(primary.URL, fallback.URL, dynamic.URL)
	home, err := c.FetchHome(context.Background())
	if err != nil {
		t.Fatalf("FetchHome failed: %v", err)
	}
	if len(home.Sections) == 0 {
		t.Fatalf("expected sections from dynamic mirror")
	}
	if got := c.ActiveBaseURL(); got != mirror.URL {
		t.Fatalf("expected ActiveBaseURL to become redirected mirror %s (NOT dynamic %s), got %s", mirror.URL, dynamic.URL, got)
	}
	if got := ActiveBaseURL(); got != mirror.URL {
		t.Fatalf("expected global ActiveBaseURL=%s, got %s", mirror.URL, got)
	}
}

func TestFailoverToDynamicRedirectorMetaRefresh(t *testing.T) {
	origGlobal := ActiveBaseURL()
	defer activeBaseURLVal.Store(origGlobal)

	primary := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusBadGateway)
	}))
	defer primary.Close()

	fallback := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, "down", http.StatusBadGateway)
	}))
	defer fallback.Close()

	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(testHomeHTML))
	}))
	defer mirror.Close()

	dynamic := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`<html><head><meta http-equiv="refresh" content="0;url=` + mirror.URL + `/"></head><body></body></html>`))
	}))
	defer dynamic.Close()

	c := newTestFailoverClient(primary.URL, fallback.URL, dynamic.URL)
	home, err := c.FetchHome(context.Background())
	if err != nil {
		t.Fatalf("FetchHome failed: %v", err)
	}
	if len(home.Sections) == 0 {
		t.Fatalf("expected sections from meta-refresh mirror")
	}
	if got := c.ActiveBaseURL(); got != mirror.URL {
		t.Fatalf("expected ActiveBaseURL=%s, got %s", mirror.URL, got)
	}
}

func TestFetchDetailRewritesOldHistoryDomain(t *testing.T) {
	origGlobal := ActiveBaseURL()
	defer activeBaseURLVal.Store(origGlobal)

	mirror := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/11991/tt1877830/" {
			http.NotFound(w, r)
			return
		}
		_, _ = w.Write([]byte(testDetailHTML))
	}))
	defer mirror.Close()

	c := NewClient()
	c.fallbackBases = []string{mirror.URL}
	c.dynamicURL = ""
	c.setBaseURL(mirror.URL)

	// Pass an old myf2mi.top URL like one stored in Continue Watching history.
	det, err := c.FetchDetail(context.Background(), "https://www.myf2mi.top/11991/tt1877830/")
	if err != nil {
		t.Fatalf("FetchDetail failed: %v", err)
	}
	if det.Title != "The Batman" {
		t.Fatalf("expected title The Batman, got %q", det.Title)
	}
	if !strings.HasPrefix(det.URL, mirror.URL) {
		t.Fatalf("expected rewritten detail URL on %s, got %s", mirror.URL, det.URL)
	}
}

func TestIsKnownSiteHost(t *testing.T) {
	origGlobal := ActiveBaseURL()
	defer activeBaseURLVal.Store(origGlobal)

	c := NewClient()
	c.recordKnownHost("https://newmirror.example.top")

	for _, host := range []string{"www.myf2mi.top", "myf2mi.top", "myfilm2mx.top", "www.myfilm2mx.top", "newmirror.example.top"} {
		if !c.isKnownSiteHost(host) {
			t.Errorf("expected %q to be a known site host", host)
		}
	}
	for _, host := range []string{"intocdn.top", "pebblecdn.ir", "example.com"} {
		if c.isKnownSiteHost(host) {
			t.Errorf("expected %q NOT to be a known site host", host)
		}
	}
}
