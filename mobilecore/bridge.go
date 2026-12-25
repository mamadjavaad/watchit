// Package mobilecore exposes WatchIt's Go scraper, quality-grouping, history,
// and settings engines as JSON-returning primitives compatible with gomobile bind.
package mobilecore

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"strings"
	"sync"
	"time"
	"watchit/internal/history"
	"watchit/internal/mediacache"
	"watchit/internal/model"
	"watchit/internal/scraper"
	"watchit/internal/settings"
	"watchit/internal/subtitle"
	"watchit/internal/updater"
)

var (
	mu            sync.Mutex
	client        *scraper.Client
	detailCache   = make(map[string]*model.MediaDetail)
	folderCache   = make(map[string][]model.DownloadItem)
	cacheMgr      *mediacache.Manager
	proxyMu       sync.Mutex
	activeProxies = make(map[string]*mediacache.Proxy)
)

func getCacheManager() *mediacache.Manager {
	mu.Lock()
	defer mu.Unlock()
	if cacheMgr == nil {
		cacheMgr = mediacache.NewManager(mediacache.DefaultCacheDir(), settings.Load().CacheLimitMB)
	}
	return cacheMgr
}

// InitCache configures the writable streaming cache directory (e.g. Android context.cacheDir).
func InitCache(cacheDir string) {
	if strings.TrimSpace(cacheDir) != "" {
		_ = os.Setenv("WATCHIT_CACHE_DIR", cacheDir)
	}
	mu.Lock()
	cacheMgr = mediacache.NewManager(cacheDir, settings.Load().CacheLimitMB)
	mu.Unlock()
}

func getClient() *scraper.Client {
	mu.Lock()
	defer mu.Unlock()
	if client == nil {
		client = scraper.NewClient()
	}
	return client
}

// Init configures the writable app data directory (settings.json / history.json) and initializes caches.
func Init(dataDir string) {
	if dataDir != "" {
		_ = os.Setenv("WATCHIT_DATA_DIR", dataDir)
	}
	mu.Lock()
	if client == nil {
		client = scraper.NewClient()
	}
	if detailCache == nil {
		detailCache = make(map[string]*model.MediaDetail)
	}
	if folderCache == nil {
		folderCache = make(map[string][]model.DownloadItem)
	}
	mu.Unlock()
}

// GetUserAgent returns the HTTP User-Agent string expected by CDN stream hosts.
func GetUserAgent() string {
	return scraper.UserAgent
}

type mobileGroup struct {
	Title string               `json:"title"`
	Kind  string               `json:"kind"`
	Tiers []model.QualityTier  `json:"tiers,omitempty"`
	Items []model.DownloadItem `json:"items,omitempty"`
}

type mobileSeason struct {
	Title       string               `json:"title"`
	Badge       string               `json:"badge"`
	Groups      []mobileGroup        `json:"groups,omitempty"`
	DirectTiers []model.QualityTier  `json:"direct_tiers,omitempty"`
	FolderLinks []model.DownloadItem `json:"folder_links,omitempty"`
}

type mobileDetail struct {
	URL          string            `json:"url"`
	Title        string            `json:"title"`
	BannerURL    string            `json:"banner_url"`
	PosterURL    string            `json:"poster_url"`
	Rating       string            `json:"rating"`
	IMDbID       string            `json:"imdb_id,omitempty"`
	Satisfaction string            `json:"satisfaction"`
	Year         string            `json:"year"`
	Runtime      string            `json:"runtime"`
	AgeRating    string            `json:"age_rating"`
	Country      string            `json:"country"`
	Genres       []string          `json:"genres"`
	Plot         string            `json:"plot"`
	Cast         []model.Person    `json:"cast"`
	IsSeries     bool              `json:"is_series"`
	IsDubbed     bool              `json:"is_dubbed"`
	IsHardsub    bool              `json:"is_hardsub"`
	MovieGroups  []mobileGroup     `json:"movie_groups,omitempty"`
	Seasons      []mobileSeason    `json:"seasons,omitempty"`
	RelatedTitle string            `json:"related_title"`
	Related      []model.MediaCard `json:"related"`
}

type folderTiersResponse struct {
	Tiers         []model.QualityTier `json:"tiers"`
	TotalEpisodes int                 `json:"total_episodes"`
}

type qualityOptionsResponse struct {
	Options   []model.QualityOption `json:"options"`
	ActiveIdx int                   `json:"active_idx"`
}

type quickPlayResponse struct {
	Title       string                `json:"title"`
	PageURL     string                `json:"page_url"`
	IMDbID      string                `json:"imdb_id,omitempty"`
	ImageURL    string                `json:"image_url"`
	PosterURL   string                `json:"poster_url"`
	IsSeries    bool                  `json:"is_series"`
	SeasonTitle string                `json:"season_title,omitempty"`
	Playlist    []model.DownloadItem  `json:"playlist"`
	PlaylistIdx int                   `json:"playlist_idx"`
	Options     []model.QualityOption `json:"options"`
	ActiveIdx   int                   `json:"active_idx"`
}

// FetchHomeJSON fetches the homepage hero slides and showcase sections as JSON.
func FetchHomeJSON(forceRefresh bool) (string, error) {
	c := getClient()
	if forceRefresh {
		c.ClearCache()
	}
	ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
	defer cancel()

	hp, err := c.FetchHome(ctx)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(hp)
	return string(raw), err
}

// SearchJSON queries /quick-search (movies & series only) and returns JSON results.
func SearchJSON(query string) (string, error) {
	c := getClient()
	ctx, cancel := context.WithTimeout(context.Background(), 18*time.Second)
	defer cancel()

	items, err := c.Search(ctx, query)
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(items)
	return string(raw), err
}

func buildMobileDetail(d *model.MediaDetail) mobileDetail {
	md := mobileDetail{
		URL:          d.URL,
		Title:        d.Title,
		BannerURL:    d.BannerURL,
		PosterURL:    d.PosterURL,
		Rating:       d.Rating,
		IMDbID:       d.IMDbID,
		Satisfaction: d.Satisfaction,
		Year:         d.Year,
		Runtime:      d.Runtime,
		AgeRating:    d.AgeRating,
		Country:      d.Country,
		Genres:       d.Genres,
		Plot:         d.Plot,
		Cast:         d.Cast,
		IsSeries:     d.IsSeries,
		IsDubbed:     d.IsDubbed,
		IsHardsub:    d.IsHardsub,
		RelatedTitle: d.RelatedTitle,
		Related:      d.Related,
	}
	for _, g := range d.MovieGroups {
		md.MovieGroups = append(md.MovieGroups, mobileGroup{
			Title: g.Title,
			Kind:  g.Kind,
			Items: g.Items,
		})
	}
	for _, sb := range d.Seasons {
		ms := mobileSeason{
			Title: sb.Title,
			Badge: sb.Badge,
		}
		for _, g := range sb.Groups {
			tiers := model.GroupItemsByQualityTier(g.Items, "", g.Kind)
			if len(tiers) > 0 {
				ms.Groups = append(ms.Groups, mobileGroup{
					Title: g.Title,
					Kind:  g.Kind,
					Tiers: tiers,
				})
			}
		}
		var direct []model.DownloadItem
		for _, fl := range sb.FolderLinks {
			if fl.IsFolder {
				ms.FolderLinks = append(ms.FolderLinks, fl)
			} else if fl.URL != "" {
				direct = append(direct, fl)
			}
		}
		if len(direct) > 0 {
			ms.DirectTiers = model.GroupItemsByQualityTier(direct, sb.Title, "")
		}
		md.Seasons = append(md.Seasons, ms)
	}
	return md
}

// FetchDetailJSON fetches a movie/series page, caches its detail model, and returns tier-grouped JSON.
func FetchDetailJSON(pageURL string, forceRefresh bool) (string, error) {
	c := getClient()
	if forceRefresh {
		c.ClearCache()
		mu.Lock()
		delete(detailCache, pageURL)
		folderCache = make(map[string][]model.DownloadItem)
		mu.Unlock()
	}

	ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
	defer cancel()

	d, err := c.FetchDetail(ctx, pageURL)
	if err != nil {
		return "", err
	}

	mu.Lock()
	detailCache[d.URL] = d
	if pageURL != "" && pageURL != d.URL {
		detailCache[pageURL] = d
	}
	mu.Unlock()

	raw, err := json.Marshal(buildMobileDetail(d))
	return string(raw), err
}

// FetchFolderTiersJSON fetches a legacy season folder (plus 1-level quality subfolders)
// and returns ordered single-quality episode tiers as JSON.
func FetchFolderTiersJSON(dirURL, folderLabel, audioKind string) (string, error) {
	c := getClient()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	eps, err := c.FetchDirectoryEpisodes(ctx, dirURL)
	if err != nil {
		return "", err
	}

	mu.Lock()
	folderCache[dirURL] = eps
	mu.Unlock()

	tiers := model.GroupItemsByQualityTier(eps, folderLabel, audioKind)
	raw, err := json.Marshal(folderTiersResponse{
		Tiers:         tiers,
		TotalEpisodes: len(eps),
	})
	return string(raw), err
}

func cloneFolderCacheLocked() map[string][]model.DownloadItem {
	if len(folderCache) == 0 {
		return nil
	}
	cp := make(map[string][]model.DownloadItem, len(folderCache))
	for k, v := range folderCache {
		cp[k] = v
	}
	return cp
}

// GetQualityOptionsJSON resolves selectable stream quality variants + single-quality playlists.
// Fetches page detail and matching folder directory in the background if not yet cached.
func GetQualityOptionsJSON(pageURL, streamURL, epLabel, quality, audioKind string) (string, error) {
	c := getClient()
	cur := model.DownloadItem{
		Label:     epLabel,
		Quality:   quality,
		URL:       streamURL,
		AudioKind: audioKind,
	}

	var det *model.MediaDetail
	if pageURL != "" {
		mu.Lock()
		det = detailCache[pageURL]
		mu.Unlock()

		if det == nil {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			if fetched, err := c.FetchDetail(ctx, pageURL); err == nil && fetched != nil {
				det = fetched
				mu.Lock()
				detailCache[pageURL] = fetched
				detailCache[fetched.URL] = fetched
				mu.Unlock()
			}
			cancel()
		}
	}

	if det != nil && streamURL != "" {
		streamNoQ := strings.Split(streamURL, "?")[0]
		for _, sb := range det.Seasons {
			for _, fl := range sb.FolderLinks {
				flNoQ := strings.Split(fl.URL, "?")[0]
				if fl.IsFolder && strings.HasPrefix(streamNoQ, flNoQ) {
					mu.Lock()
					cached := folderCache[fl.URL]
					mu.Unlock()
					if len(cached) == 0 {
						ctx, cancel := context.WithTimeout(context.Background(), 22*time.Second)
						if eps, fErr := c.FetchDirectoryEpisodes(ctx, fl.URL); fErr == nil && len(eps) > 0 {
							mu.Lock()
							folderCache[fl.URL] = eps
							mu.Unlock()
						}
						cancel()
					}
					break
				}
			}
		}
	}

	mu.Lock()
	folders := cloneFolderCacheLocked()
	mu.Unlock()

	opts, active := model.CollectQualityOptions(det, folders, cur)
	raw, err := json.Marshal(qualityOptionsResponse{
		Options:   opts,
		ActiveIdx: active,
	})
	return string(raw), err
}

// QuickPlayJSON fetches page details (and first season folder if needed) and resolves the
// primary playable item, its single-quality episode playlist, and all quality options.
func QuickPlayJSON(pageURL string) (string, error) {
	if pageURL == "" {
		return "", errors.New("empty page url")
	}
	c := getClient()
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	d, err := c.FetchDetail(ctx, pageURL)
	if err != nil {
		return "", err
	}

	mu.Lock()
	detailCache[pageURL] = d
	detailCache[d.URL] = d
	mu.Unlock()

	var (
		playlist    []model.DownloadItem
		playlistIdx int
		seasonTitle string
	)

	for _, g := range d.MovieGroups {
		if len(g.Items) > 0 {
			playlist = g.Items
			break
		}
	}
	if len(playlist) == 0 {
		for _, s := range d.Seasons {
			for _, g := range s.Groups {
				if tiers := model.GroupItemsByQualityTier(g.Items, "", g.Kind); len(tiers) > 0 && len(tiers[0].Items) > 0 {
					playlist = tiers[0].Items
					seasonTitle = s.Title
					break
				}
			}
			if len(playlist) > 0 {
				break
			}
			var direct []model.DownloadItem
			for _, f := range s.FolderLinks {
				if !f.IsFolder && f.URL != "" {
					direct = append(direct, f)
				}
			}
			if len(direct) > 0 {
				if tiers := model.GroupItemsByQualityTier(direct, s.Title, ""); len(tiers) > 0 && len(tiers[0].Items) > 0 {
					playlist = tiers[0].Items
					seasonTitle = s.Title
					break
				}
			}
		}
	}
	if len(playlist) == 0 {
		for _, s := range d.Seasons {
			for _, fl := range s.FolderLinks {
				if !fl.IsFolder || fl.URL == "" {
					continue
				}
				eps, fErr := c.FetchDirectoryEpisodes(ctx, fl.URL)
				if fErr != nil || len(eps) == 0 {
					continue
				}
				mu.Lock()
				folderCache[fl.URL] = eps
				mu.Unlock()

				tiers := model.GroupItemsByQualityTier(eps, fl.Label, fl.AudioKind)
				if len(tiers) > 0 && len(tiers[0].Items) > 0 {
					playlist = tiers[0].Items
					if strings.Contains(s.Title, "تا") && strings.TrimSpace(fl.Label) != "" {
						clean := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(fl.Label), "دانلود"))
						if clean != "" {
							seasonTitle = clean
						}
					}
					if seasonTitle == "" {
						seasonTitle = s.Title
					}
					break
				}
			}
			if len(playlist) > 0 {
				break
			}
		}
	}
	if len(playlist) == 0 {
		return "", errors.New("لینک قابل پخشی برای این عنوان یافت نشد")
	}

	mu.Lock()
	folders := cloneFolderCacheLocked()
	mu.Unlock()

	cur := playlist[playlistIdx]
	opts, active := model.CollectQualityOptions(d, folders, cur)
	if active >= 0 && active < len(opts) && len(opts[active].Playlist) > 0 {
		playlist = opts[active].Playlist
		playlistIdx = opts[active].PlaylistIdx
	}

	img := d.BannerURL
	if img == "" {
		img = d.PosterURL
	}
	raw, err := json.Marshal(quickPlayResponse{
		Title:       d.Title,
		PageURL:     d.URL,
		IMDbID:      d.IMDbID,
		ImageURL:    img,
		PosterURL:   d.PosterURL,
		IsSeries:    d.IsSeries,
		SeasonTitle: seasonTitle,
		Playlist:    playlist,
		PlaylistIdx: playlistIdx,
		Options:     opts,
		ActiveIdx:   active,
	})
	return string(raw), err
}

// GetHistoryJSON returns persisted Continue Watching entries as a JSON array.
func GetHistoryJSON() string {
	entries := history.Load()
	if entries == nil {
		entries = []history.Entry{}
	}
	raw, _ := json.Marshal(entries)
	return string(raw)
}

// UpsertHistoryJSON saves/updates a single Continue Watching entry and returns the updated list as JSON.
func UpsertHistoryJSON(entryJSON string) string {
	var e history.Entry
	if err := json.Unmarshal([]byte(entryJSON), &e); err != nil {
		return GetHistoryJSON()
	}
	list := history.Upsert(history.Load(), e)
	_ = history.Save(list)
	raw, _ := json.Marshal(list)
	return string(raw)
}

// RemoveHistory deletes an entry by key and returns the updated Continue Watching list as JSON.
func RemoveHistory(key string) string {
	entries := history.Load()
	for _, e := range entries {
		if e.Key == key && e.StreamURL != "" {
			_ = getCacheManager().RemoveURL(e.StreamURL)
			break
		}
	}
	list := history.Remove(entries, key)
	_ = history.Save(list)
	if list == nil {
		list = []history.Entry{}
	}
	raw, _ := json.Marshal(list)
	return string(raw)
}

// GetSettingsJSON returns persisted user theme & glow settings as JSON.
func GetSettingsJSON() string {
	s := settings.Load()
	raw, _ := json.Marshal(s)
	return string(raw)
}

// SaveSettingsJSON validates and persists theme accent ID and glow level without wiping subtitle settings.
func SaveSettingsJSON(accentID, glowLevel string) error {
	def := settings.Default()
	cur := settings.Load()
	if accentID == "" {
		accentID = def.AccentID
	}
	switch glowLevel {
	case "off", "subtle", "cinema", "vivid":
	default:
		glowLevel = def.GlowLevel
	}
	cur.AccentID = accentID
	cur.GlowLevel = glowLevel
	return settings.Save(cur)
}

// SaveSubtitleSettingsJSON validates and persists subtitle size and color without wiping theme settings.
func SaveSubtitleSettingsJSON(subSize float64, subColor string) error {
	def := settings.Default()
	cur := settings.Load()
	if subSize < 0.70 || subSize > 1.75 {
		subSize = float64(def.SubSize)
	}
	switch subColor {
	case "white", "yellow", "cyan", "green", "orange":
	default:
		subColor = def.SubColor
	}
	cur.SubSize = float32(subSize)
	cur.SubColor = subColor
	return settings.Save(cur)
}

// SaveCacheLimitMB validates and persists the streaming disk cache limit and applies LRU eviction.
func SaveCacheLimitMB(limitMB int) error {
	if limitMB < settings.MinCacheLimitMB {
		limitMB = settings.MinCacheLimitMB
	} else if limitMB > settings.MaxCacheLimitMB {
		limitMB = settings.MaxCacheLimitMB
	}
	cur := settings.Load()
	cur.CacheLimitMB = limitMB
	getCacheManager().SetLimitMB(limitMB)
	return settings.Save(cur)
}

// GetCacheStatsJSON returns disk usage stats for the streaming media cache as JSON.
func GetCacheStatsJSON() string {
	raw, _ := json.Marshal(getCacheManager().Stats())
	return string(raw)
}

// ClearMediaCache deletes all inactive cached media entries from disk.
func ClearMediaCache() error {
	return getCacheManager().Clear()
}

// ResetSettingsJSON resets all user settings to defaults and returns the updated settings JSON.
func ResetSettingsJSON() string {
	def := settings.Default()
	_ = settings.Save(def)
	getCacheManager().SetLimitMB(def.CacheLimitMB)
	raw, _ := json.Marshal(def)
	return string(raw)
}

type streamProxyHandle struct {
	Token    string `json:"token"`
	LocalURL string `json:"local_url"`
}

// StartStreamProxy launches a cached multi-connection loopback proxy for mediaURL.
func StartStreamProxy(mediaURL string) (string, error) {
	if strings.TrimSpace(mediaURL) == "" {
		return "", errors.New("empty media url")
	}
	pr, err := mediacache.StartProxy(context.Background(), getCacheManager(), mediaURL, nil)
	if err != nil {
		return "", err
	}
	var b [8]byte
	_, _ = rand.Read(b[:])
	token := hex.EncodeToString(b[:])

	proxyMu.Lock()
	if activeProxies == nil {
		activeProxies = make(map[string]*mediacache.Proxy)
	}
	activeProxies[token] = pr
	proxyMu.Unlock()

	raw, err := json.Marshal(streamProxyHandle{Token: token, LocalURL: pr.URL()})
	return string(raw), err
}

// StopStreamProxy cancels and releases a previously started loopback caching proxy.
func StopStreamProxy(token string) {
	if token == "" {
		return
	}
	proxyMu.Lock()
	pr := activeProxies[token]
	delete(activeProxies, token)
	proxyMu.Unlock()
	if pr != nil {
		pr.Close()
	}
}

// GetStreamBufferedFraction returns the contiguous cached frontier [0..1] for an active proxy token.
func GetStreamBufferedFraction(token string) float64 {
	if token == "" {
		return 0
	}
	proxyMu.Lock()
	pr := activeProxies[token]
	proxyMu.Unlock()
	if pr == nil {
		return 0
	}
	return pr.BufferedFraction()
}

// GetAppVersion returns the compiled WatchIt Cinema version tag (e.g. "v0.0.7-alpha").
func GetAppVersion() string {
	return updater.CurrentVersion
}

// CheckUpdateJSON queries GitHub Releases (including prereleases) for Android updates.
func CheckUpdateJSON() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	res, err := updater.Check(ctx, "android")
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(res)
	return string(raw), err
}

// ParseSubtitleJSON decodes UTF-8 / UTF-16 / Windows-1256 (Persian ANSI) .srt/.vtt bytes
// and returns sorted timed cues as a JSON array.
func ParseSubtitleJSON(raw []byte) (string, error) {
	if len(raw) == 0 {
		return "", errors.New("فایل زیرنویس خالی است")
	}
	if len(raw) > 10<<20 {
		return "", errors.New("حجم فایل زیرنویس بیش از ۱۰ مگابایت است")
	}
	cues := subtitle.ParseBytes(raw)
	if len(cues) == 0 {
		return "", errors.New("متن زیرنویس معتبری در فایل یافت نشد")
	}
	out, err := json.Marshal(cues)
	return string(out), err
}

// SearchOnlineSubtitlesJSON queries OpenSubtitles v3 and Subf2m in parallel (zero API keys)
// and returns sorted OnlineResult entries (Persian first, then English) as JSON.
func SearchOnlineSubtitlesJSON(imdbID, title, year, epHint string, isSeries bool) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	results, err := subtitle.SearchOnline(ctx, subtitle.SearchQuery{
		IMDbID:   imdbID,
		Title:    title,
		Year:     year,
		IsSeries: isSeries,
		EpHint:   epHint,
	})
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(results)
	return string(raw), err
}

type onlineSubDownloadResponse struct {
	Name string         `json:"name"`
	Cues []subtitle.Cue `json:"cues"`
}

// DownloadOnlineSubtitleJSON downloads a subtitle (direct .srt/.vtt or .zip archive),
// extracts and decodes UTF-8/UTF-16/Windows-1256 Persian text, and returns name + cues as JSON.
func DownloadOnlineSubtitleJSON(downloadURL, release string, isZip bool, season, episode int) (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cues, name, err := subtitle.DownloadAndParse(ctx, subtitle.OnlineResult{
		DownloadURL: downloadURL,
		Release:     release,
		IsZip:       isZip,
		Season:      season,
		Episode:     episode,
	})
	if err != nil {
		return "", err
	}
	raw, err := json.Marshal(onlineSubDownloadResponse{
		Name: name,
		Cues: cues,
	})
	return string(raw), err
}
