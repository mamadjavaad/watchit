package subtitle

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	onlineUA           = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"
	maxOnlineSubBytes  = 10 << 20 // 10 MiB safety cap for downloaded subtitles / zips
	maxOnlineResults   = 40
	openSubBaseDefault = "https://opensubtitles-v3.strem.io"
	subf2mBaseDefault  = "https://subf2m.co"
	imdbSugBaseDefault = "https://v3.sg.media-imdb.com"
)

// SearchQuery describes a movie or TV series episode for online subtitle search.
type SearchQuery struct {
	IMDbID   string
	Title    string
	Year     string
	IsSeries bool
	Season   int
	Episode  int
	EpHint   string // optional episode filename/URL/label for automatic S/E extraction
}

// OnlineResult represents a single downloadable subtitle entry from an online provider.
type OnlineResult struct {
	ID          string `json:"id"`
	Provider    string `json:"provider"`     // "Subf2m" or "OpenSubtitles"
	Language    string `json:"language"`     // "fa" or "en"
	LangLabel   string `json:"lang_label"`   // "فارسی" or "انگلیسی"
	Release     string `json:"release"`      // release or translator description
	DownloadURL string `json:"download_url"` // direct .srt/.vtt or .zip URL
	IsZip       bool   `json:"is_zip"`
	Season      int    `json:"season,omitempty"`
	Episode     int    `json:"episode,omitempty"`
	EpMatched   bool   `json:"ep_matched,omitempty"`
}

// providerConfig allows unit tests to swap base URLs for httptest servers.
type providerConfig struct {
	openSubBase string
	subf2mBase  string
	imdbSugBase string
	client      *http.Client
}

func defaultProviderConfig() providerConfig {
	return providerConfig{
		openSubBase: openSubBaseDefault,
		subf2mBase:  subf2mBaseDefault,
		imdbSugBase: imdbSugBaseDefault,
		client:      &http.Client{Timeout: 14 * time.Second},
	}
}

var (
	reYearTrail      = regexp.MustCompile(`\s*[\(\[]?(19\d{2}|20\d{2})[\)\]]?\s*$`)
	reYearAny        = regexp.MustCompile(`\b(19\d{2}|20\d{2})\b`)
	rePrefixFa       = regexp.MustCompile(`^(?:دانلود\s+(?:فیلم|سریال|انیمیشن|مستند)|فیلم|سریال)\s+`)
	reSxxExx         = regexp.MustCompile(`(?i)\bS(\d{1,2})\s*[-._ ]?E(\d{1,3})\b`)
	reNxNN           = regexp.MustCompile(`(?i)\b(\d{1,2})x(\d{1,3})\b`)
	reSeasonWord     = regexp.MustCompile(`(?i)\bseason\s*(\d{1,2})\b`)
	reEpisodeWord    = regexp.MustCompile(`(?i)\b(?:episode|ep)\s*(\d{1,3})\b`)
	reEpisodeOnly    = regexp.MustCompile(`(?i)\bE(\d{1,3})\b`)
	reFaSeasonNum    = regexp.MustCompile(`فصل\s*(\d{1,2})`)
	reFaEpisodeNum   = regexp.MustCompile(`قسمت\s*(\d{1,3})`)
	reMultiSpace     = regexp.MustCompile(`\s+`)
	reSubf2mAnchor   = regexp.MustCompile(`(?is)<a\s+[^>]*href=["'](/subtitles/[^"'?#]+)["'][^>]*>(.*?)</a>`)
	reSubf2mItemOpen = regexp.MustCompile(`(?i)<li\s+class=['"]item(?:\s+[^'"]*)?['"][^>]*>`)
	reSubf2mDownload = regexp.MustCompile(`(?is)href=['"](/subtitles/[^'"]+/\d+)['"]`)
	reSubf2mRelease  = regexp.MustCompile(`(?is)<li[^>]*>([^<]+)</li>`)
	reSubf2mScroll   = regexp.MustCompile(`(?is)<ul\s+class=['"]scrolllist['"][^>]*>(.*?)</ul>`)
	reSubf2mComment  = regexp.MustCompile(`(?is)<p\s+class=['"]comment['"][^>]*>(.*?)</p>`)
	reStripTags      = regexp.MustCompile(`(?s)<[^>]*>`)
)

func normalizePersianDigits(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r >= '۰' && r <= '۹':
			b.WriteRune('0' + (r - '۰'))
		case r >= '٠' && r <= '٩':
			b.WriteRune('0' + (r - '٠'))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

var faOrdinalMap = []struct {
	word string
	num  int
}{
	{"بیستم", 20}, {"نوزدهم", 19}, {"هجدهم", 18}, {"هفدهم", 17}, {"شانزدهم", 16},
	{"پانزدهم", 15}, {"چهاردهم", 14}, {"سیزدهم", 13}, {"دوازدهم", 12}, {"یازدهم", 11},
	{"دهم", 10}, {"نهم", 9}, {"هشتم", 8}, {"هفتم", 7}, {"ششم", 6},
	{"پنجم", 5}, {"چهارم", 4}, {"سوم", 3}, {"دوم", 2}, {"اول", 1},
}

var enSeasonSlugs = map[int][]string{
	1: {"first-season", "season-1", "1st-season"},
	2: {"second-season", "season-2", "2nd-season"},
	3: {"third-season", "season-3", "3rd-season"},
	4: {"fourth-season", "season-4", "4th-season"},
	5: {"fifth-season", "season-5", "5th-season"},
	6: {"sixth-season", "season-6", "6th-season"},
	7: {"seventh-season", "season-7", "7th-season"},
	8: {"eighth-season", "season-8", "8th-season"},
	9: {"ninth-season", "season-9", "9th-season"},
	10: {"tenth-season", "season-10", "10th-season"},
}

// CleanSearchTitle normalizes a movie/series title for external IMDb & subtitle searches.
func CleanSearchTitle(raw string) string {
	s := strings.TrimSpace(raw)
	s = rePrefixFa.ReplaceAllString(s, "")
	s = reYearTrail.ReplaceAllString(s, "")
	// Replace separators commonly found in slugs/titles
	s = strings.ReplaceAll(s, "—", " ")
	s = strings.ReplaceAll(s, "–", " ")
	s = strings.Trim(s, " -_:.")
	s = reMultiSpace.ReplaceAllString(s, " ")
	return strings.TrimSpace(s)
}

// ExtractSeasonEpisode extracts season and episode numbers from filenames, URLs, or Persian labels.
func ExtractSeasonEpisode(inputs ...string) (season, episode int) {
	for _, raw := range inputs {
		if raw == "" {
			continue
		}
		s := normalizePersianDigits(raw)
		if decoded, err := url.PathUnescape(s); err == nil {
			s = decoded
		}
		if m := reSxxExx.FindStringSubmatch(s); len(m) == 3 {
			sv, _ := strconv.Atoi(m[1])
			ev, _ := strconv.Atoi(m[2])
			if sv > 0 && ev > 0 {
				return sv, ev
			}
		}
		if m := reNxNN.FindStringSubmatch(s); len(m) == 3 {
			sv, _ := strconv.Atoi(m[1])
			ev, _ := strconv.Atoi(m[2])
			if sv > 0 && ev > 0 {
				return sv, ev
			}
		}
		if season == 0 {
			if m := reSeasonWord.FindStringSubmatch(s); len(m) == 2 {
				season, _ = strconv.Atoi(m[1])
			} else if m := reFaSeasonNum.FindStringSubmatch(s); len(m) == 2 {
				season, _ = strconv.Atoi(m[1])
			} else if strings.Contains(s, "فصل") {
				for _, ord := range faOrdinalMap {
					if strings.Contains(s, "فصل "+ord.word) {
						season = ord.num
						break
					}
				}
			}
		}
		if episode == 0 {
			if m := reEpisodeWord.FindStringSubmatch(s); len(m) == 2 {
				episode, _ = strconv.Atoi(m[1])
			} else if m := reFaEpisodeNum.FindStringSubmatch(s); len(m) == 2 {
				episode, _ = strconv.Atoi(m[1])
			} else if m := reEpisodeOnly.FindStringSubmatch(s); len(m) == 2 {
				episode, _ = strconv.Atoi(m[1])
			}
		}
	}
	return season, episode
}

// matchesEpisode reports whether release/filename text refers to the given season & episode.
func matchesEpisode(text string, season, episode int) bool {
	if episode <= 0 {
		return false
	}
	low := strings.ToLower(text)
	if season > 0 {
		patterns := []string{
			fmt.Sprintf("s%02de%02d", season, episode),
			fmt.Sprintf("s%de%02d", season, episode),
			fmt.Sprintf("s%02de%d", season, episode),
			fmt.Sprintf("s%de%d", season, episode),
			fmt.Sprintf("%dx%02d", season, episode),
			fmt.Sprintf("%dx%d", season, episode),
		}
		for _, p := range patterns {
			if strings.Contains(low, p) {
				return true
			}
		}
	}
	e2 := fmt.Sprintf("e%02d", episode)
	if idx := strings.Index(low, e2); idx >= 0 {
		after := idx + len(e2)
		if after >= len(low) || low[after] < '0' || low[after] > '9' {
			return true
		}
	}
	return false
}

// ResolveIMDbID resolves a movie or series title (+ optional year) to an IMDb tt... ID
// using IMDb's public, zero-key suggestion API.
func ResolveIMDbID(ctx context.Context, client *http.Client, title, year string, isSeries bool) string {
	cfg := defaultProviderConfig()
	if client != nil {
		cfg.client = client
	}
	return resolveIMDbIDWithCfg(ctx, cfg, title, year, isSeries)
}

func resolveIMDbIDWithCfg(ctx context.Context, cfg providerConfig, title, year string, isSeries bool) string {
	clean := CleanSearchTitle(title)
	if clean == "" {
		return ""
	}
	var first byte
	for i := 0; i < len(clean); i++ {
		c := clean[i]
		if c >= 'A' && c <= 'Z' {
			c += 'a' - 'A'
		}
		if (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') {
			first = c
			break
		}
	}
	if first == 0 {
		return ""
	}
	endpoint := fmt.Sprintf("%s/suggestion/%c/%s.json", strings.TrimRight(cfg.imdbSugBase, "/"), first, url.PathEscape(strings.ToLower(clean)))
	body, err := httpGetBytes(ctx, cfg.client, endpoint, 2<<20)
	if err != nil {
		return ""
	}
	var parsed struct {
		D []struct {
			ID  string `json:"id"`
			L   string `json:"l"`
			QID string `json:"qid"`
			Y   int    `json:"y"`
		} `json:"d"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return ""
	}
	wantYear, _ := strconv.Atoi(strings.TrimSpace(year))
	cleanLow := strings.ToLower(clean)
	bestID := ""
	bestScore := -1
	for _, it := range parsed.D {
		if !strings.HasPrefix(it.ID, "tt") {
			continue
		}
		score := 0
		lLow := strings.ToLower(strings.TrimSpace(it.L))
		if lLow == cleanLow {
			score += 10
		} else if strings.Contains(lLow, cleanLow) || strings.Contains(cleanLow, lLow) {
			score += 4
		}
		if wantYear > 0 && it.Y == wantYear {
			score += 6
		} else if wantYear > 0 && it.Y > 0 && absInt(it.Y-wantYear) == 1 {
			score += 2
		}
		qid := strings.ToLower(it.QID)
		isTV := strings.Contains(qid, "tvseries") || strings.Contains(qid, "tvminiseries")
		if isSeries && isTV {
			score += 5
		} else if !isSeries && qid == "movie" {
			score += 5
		}
		if score > bestScore {
			bestScore = score
			bestID = strings.ToLower(it.ID)
		}
	}
	if bestScore < 4 {
		return ""
	}
	return bestID
}

// SearchOnline queries OpenSubtitles v3 and Subf2m in parallel using zero API keys.
// Persian results are returned first, followed by English results.
func SearchOnline(ctx context.Context, q SearchQuery) ([]OnlineResult, error) {
	return searchOnlineWithCfg(ctx, defaultProviderConfig(), q)
}

func searchOnlineWithCfg(ctx context.Context, cfg providerConfig, q SearchQuery) ([]OnlineResult, error) {
	if q.Season == 0 || q.Episode == 0 {
		s, e := ExtractSeasonEpisode(q.EpHint, q.Title)
		if q.Season == 0 && s > 0 {
			q.Season = s
		}
		if q.Episode == 0 && e > 0 {
			q.Episode = e
		}
	}
	if q.Season > 0 && q.Episode > 0 {
		q.IsSeries = true
	}
	if q.Year == "" {
		if ym := reYearAny.FindString(q.Title); ym != "" {
			q.Year = ym
		}
	}

	imdbID := strings.ToLower(strings.TrimSpace(q.IMDbID))
	if imdbID == "" && strings.TrimSpace(q.Title) != "" {
		rCtx, rCancel := context.WithTimeout(ctx, 6*time.Second)
		imdbID = resolveIMDbIDWithCfg(rCtx, cfg, q.Title, q.Year, q.IsSeries)
		rCancel()
	}

	var (
		wg      sync.WaitGroup
		mu      sync.Mutex
		all     []OnlineResult
		osErr   error
		sfErr   error
	)

	// Provider 1: OpenSubtitles v3 (public zero-key Stremio endpoint)
	if imdbID != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			pCtx, pCancel := context.WithTimeout(ctx, 12*time.Second)
			defer pCancel()
			res, err := searchOpenSubtitles(pCtx, cfg, imdbID, q.IsSeries, q.Season, q.Episode)
			mu.Lock()
			if err != nil {
				osErr = err
			} else {
				all = append(all, res...)
			}
			mu.Unlock()
		}()
	}

	// Provider 2: Subf2m (public zero-key HTML + direct zip download, rich Persian library)
	if CleanSearchTitle(q.Title) != "" {
		wg.Add(1)
		go func() {
			defer wg.Done()
			pCtx, pCancel := context.WithTimeout(ctx, 12*time.Second)
			defer pCancel()
			res, err := searchSubf2m(pCtx, cfg, q)
			mu.Lock()
			if err != nil {
				sfErr = err
			} else {
				all = append(all, res...)
			}
			mu.Unlock()
		}()
	}

	wg.Wait()

	// Deduplicate by DownloadURL
	seen := make(map[string]bool, len(all))
	dedup := make([]OnlineResult, 0, len(all))
	for _, r := range all {
		if r.DownloadURL == "" || seen[r.DownloadURL] {
			continue
		}
		seen[r.DownloadURL] = true
		dedup = append(dedup, r)
	}

	// Sort: Persian first -> episode-matched first -> Subf2m slightly ahead of OpenSub for Persian
	sort.SliceStable(dedup, func(i, j int) bool {
		a, b := dedup[i], dedup[j]
		if a.Language != b.Language {
			return a.Language == "fa"
		}
		if a.EpMatched != b.EpMatched {
			return a.EpMatched
		}
		if a.Language == "fa" && a.Provider != b.Provider {
			return a.Provider == "Subf2m"
		}
		return false
	})

	if len(dedup) > maxOnlineResults {
		dedup = dedup[:maxOnlineResults]
	}

	if len(dedup) == 0 {
		if osErr != nil && sfErr != nil {
			return nil, fmt.Errorf("خطا در جستجوی زیرنویس آنلاین (دسترسی به سرورها ممکن نشد)")
		}
		if imdbID == "" && CleanSearchTitle(q.Title) == "" {
			return nil, errors.New("اطلاعات فیلم برای جستجوی زیرنویس کافی نیست")
		}
		if osErr != nil && CleanSearchTitle(q.Title) == "" {
			return nil, osErr
		}
		if sfErr != nil && imdbID == "" {
			return nil, sfErr
		}
	}
	return dedup, nil
}

func searchOpenSubtitles(ctx context.Context, cfg providerConfig, imdbID string, isSeries bool, season, episode int) ([]OnlineResult, error) {
	base := strings.TrimRight(cfg.openSubBase, "/")
	var endpoint string
	if isSeries && season > 0 && episode > 0 {
		endpoint = fmt.Sprintf("%s/subtitles/series/%s:%d:%d.json", base, url.PathEscape(imdbID), season, episode)
	} else {
		endpoint = fmt.Sprintf("%s/subtitles/movie/%s.json", base, url.PathEscape(imdbID))
	}
	body, err := httpGetBytes(ctx, cfg.client, endpoint, 4<<20)
	if err != nil {
		return nil, err
	}
	return parseOpenSubtitlesJSON(body, season, episode)
}

func parseOpenSubtitlesJSON(raw []byte, season, episode int) ([]OnlineResult, error) {
	var parsed struct {
		Subtitles []struct {
			ID               string `json:"id"`
			URL              string `json:"url"`
			Lang             string `json:"lang"`
			SubtitleFileName string `json:"subtitleFileName"`
			MovieReleaseName string `json:"movieReleaseName"`
			Season           int    `json:"season"`
			Episode          int    `json:"episode"`
		} `json:"subtitles"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, err
	}
	var faList, enList []OnlineResult
	for _, s := range parsed.Subtitles {
		if s.URL == "" {
			continue
		}
		lang := strings.ToLower(strings.TrimSpace(s.Lang))
		var normLang, langLabel string
		switch lang {
		case "per", "fa", "fas":
			normLang, langLabel = "fa", "فارسی"
		case "eng", "en":
			normLang, langLabel = "en", "انگلیسی"
		default:
			continue
		}
		rel := strings.TrimSpace(s.MovieReleaseName)
		if rel == "" {
			rel = strings.TrimSpace(s.SubtitleFileName)
		}
		if rel == "" {
			rel = "OpenSubtitles " + langLabel
		}
		epMatch := episode > 0 && ((s.Season == season && s.Episode == episode) || matchesEpisode(rel+" "+s.SubtitleFileName, season, episode))
		item := OnlineResult{
			ID:          "os:" + s.ID,
			Provider:    "OpenSubtitles",
			Language:    normLang,
			LangLabel:   langLabel,
			Release:     rel,
			DownloadURL: s.URL,
			IsZip:       false,
			Season:      season,
			Episode:     episode,
			EpMatched:   epMatch,
		}
		if normLang == "fa" {
			if len(faList) < 15 {
				faList = append(faList, item)
			}
		} else {
			if len(enList) < 10 {
				enList = append(enList, item)
			}
		}
	}
	return append(faList, enList...), nil
}

func searchSubf2m(ctx context.Context, cfg providerConfig, q SearchQuery) ([]OnlineResult, error) {
	base := strings.TrimRight(cfg.subf2mBase, "/")
	clean := CleanSearchTitle(q.Title)
	if clean == "" {
		return nil, errors.New("empty title")
	}
	searchURL := base + "/subtitles/searchbytitle?query=" + url.QueryEscape(clean) + "&l="
	searchHTML, err := httpGetBytes(ctx, cfg.client, searchURL, 2<<20)
	if err != nil {
		return nil, err
	}
	slug := pickSubf2mSlug(string(searchHTML), clean, q.Year, q.IsSeries, q.Season)
	if slug == "" {
		return nil, nil
	}

	var (
		wg     sync.WaitGroup
		mu     sync.Mutex
		out    []OnlineResult
		errFa  error
		errEn  error
	)
	fetchLang := func(langPath, normLang, langLabel string, limit int) {
		defer wg.Done()
		lURL := fmt.Sprintf("%s/subtitles/%s/%s", base, slug, langPath)
		body, fErr := httpGetBytes(ctx, cfg.client, lURL, 3<<20)
		if fErr != nil {
			mu.Lock()
			if normLang == "fa" {
				errFa = fErr
			} else {
				errEn = fErr
			}
			mu.Unlock()
			return
		}
		items := parseSubf2mListHTML(base, string(body), normLang, langLabel, q.Season, q.Episode, limit)
		mu.Lock()
		out = append(out, items...)
		mu.Unlock()
	}

	wg.Add(2)
	go fetchLang("farsi_persian", "fa", "فارسی", 20)
	go fetchLang("english", "en", "انگلیسی", 8)
	wg.Wait()

	if len(out) == 0 && errFa != nil && errEn != nil {
		return nil, errFa
	}
	return out, nil
}

func pickSubf2mSlug(htmlDoc, title, year string, isSeries bool, season int) string {
	titleLow := strings.ToLower(strings.TrimSpace(title))
	bestSlug := ""
	bestScore := -1
	seasonSlugs := enSeasonSlugs[season]
	seasonNumToken := ""
	if season > 0 {
		seasonNumToken = fmt.Sprintf("season-%d", season)
	}

	for _, m := range reSubf2mAnchor.FindAllStringSubmatch(htmlDoc, -1) {
		href := strings.TrimSpace(m[1])
		label := strings.ToLower(strings.TrimSpace(cleanHTMLText(m[2])))
		slug := strings.TrimPrefix(href, "/subtitles/")
		slug = strings.Trim(slug, "/")
		if slug == "" || strings.Contains(slug, "/") || strings.HasPrefix(slug, "search") {
			continue
		}
		slugLow := strings.ToLower(slug)
		score := 0

		// Prefer matching title words
		if strings.HasPrefix(label, titleLow) {
			score += 8
		} else if strings.Contains(label, titleLow) {
			score += 4
		}
		if year != "" && strings.Contains(label, year) {
			score += 6
		}
		if isSeries && season > 0 {
			matchedSeason := false
			for _, tok := range seasonSlugs {
				if strings.Contains(slugLow, tok) {
					score += 12
					matchedSeason = true
					break
				}
			}
			if !matchedSeason && seasonNumToken != "" && strings.Contains(slugLow, seasonNumToken) {
				score += 12
				matchedSeason = true
			}
			if !matchedSeason && (strings.Contains(slugLow, "-season") || strings.Contains(slugLow, "season-")) {
				score -= 4
			}
			if !matchedSeason && strings.TrimSpace(strings.TrimSuffix(label, "("+year+")")) == titleLow {
				score += 5
			}
		} else {
			if strings.Contains(slugLow, "-season") {
				score -= 6
			}
			if label == titleLow || (year != "" && label == fmt.Sprintf("%s (%s)", titleLow, year)) {
				score += 8
			}
		}
		if score > bestScore {
			bestScore = score
			bestSlug = slug
		}
	}
	if bestScore < 4 {
		return ""
	}
	return bestSlug
}

func parseSubf2mListHTML(base, htmlDoc, normLang, langLabel string, season, episode, limit int) []OnlineResult {
	var out []OnlineResult
	var epMatches, others []OnlineResult
	locs := reSubf2mItemOpen.FindAllStringIndex(htmlDoc, -1)
	for i, loc := range locs {
		start := loc[1]
		end := len(htmlDoc)
		if i+1 < len(locs) {
			end = locs[i+1][0]
		}
		if end-start > 16384 {
			end = start + 16384
		}
		inner := htmlDoc[start:end]
		dm := reSubf2mDownload.FindStringSubmatch(inner)
		if len(dm) < 2 {
			continue
		}
		itemPath := strings.TrimSpace(dm[1])
		dlURL := strings.TrimRight(base, "/") + itemPath + "/download"

		var relList []string
		if sm := reSubf2mScroll.FindStringSubmatch(inner); len(sm) > 1 {
			for _, rm := range reSubf2mRelease.FindAllStringSubmatch(sm[1], -1) {
				txt := strings.TrimSpace(cleanHTMLText(rm[1]))
				if txt != "" {
					relList = append(relList, txt)
				}
			}
		}
		release := ""
		epMatched := false
		if episode > 0 {
			for _, r := range relList {
				if matchesEpisode(r, season, episode) {
					release = r
					epMatched = true
					break
				}
			}
		}
		if release == "" && len(relList) > 0 {
			release = relList[0]
		}
		if release == "" {
			if cm := reSubf2mComment.FindStringSubmatch(inner); len(cm) > 1 {
				release = strings.TrimSpace(cleanHTMLText(cm[1]))
			}
		}
		if release == "" {
			release = "Subf2m " + langLabel
		}
		// Keep UI label concise
		if runes := []rune(release); len(runes) > 96 {
			release = string(runes[:96]) + "..."
		}

		res := OnlineResult{
			ID:          "sf:" + path.Base(itemPath),
			Provider:    "Subf2m",
			Language:    normLang,
			LangLabel:   langLabel,
			Release:     release,
			DownloadURL: dlURL,
			IsZip:       true,
			Season:      season,
			Episode:     episode,
			EpMatched:   epMatched,
		}
		if epMatched {
			epMatches = append(epMatches, res)
		} else {
			others = append(others, res)
		}
	}
	out = append(out, epMatches...)
	out = append(out, others...)
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// DownloadAndParse fetches an OnlineResult (direct .srt/.vtt or .zip archive),
// extracts the best matching subtitle file if zipped, decodes UTF-8/UTF-16/CP1256,
// and returns sorted timed cues plus a friendly display name.
func DownloadAndParse(ctx context.Context, res OnlineResult) ([]Cue, string, error) {
	return downloadAndParseWithClient(ctx, defaultProviderConfig().client, res)
}

func downloadAndParseWithClient(ctx context.Context, client *http.Client, res OnlineResult) ([]Cue, string, error) {
	if strings.TrimSpace(res.DownloadURL) == "" {
		return nil, "", errors.New("لینک دانلود زیرنویس نامعتبر است")
	}
	raw, err := httpGetBytes(ctx, client, res.DownloadURL, maxOnlineSubBytes)
	if err != nil {
		return nil, "", fmt.Errorf("خطا در دانلود زیرنویس: %w", err)
	}
	if len(raw) == 0 {
		return nil, "", errors.New("فایل زیرنویس دانلودشده خالی است")
	}

	displayName := strings.TrimSpace(res.Release)
	if res.IsZip || (len(raw) >= 4 && raw[0] == 'P' && raw[1] == 'K' && raw[2] == 0x03 && raw[3] == 0x04) {
		subBytes, entryName, zErr := extractBestSubtitleFromZip(raw, res.Season, res.Episode)
		if zErr != nil {
			return nil, "", zErr
		}
		raw = subBytes
		if entryName != "" {
			displayName = path.Base(strings.ReplaceAll(entryName, "\\", "/"))
		}
	}
	if displayName == "" {
		displayName = res.Provider + " (" + res.LangLabel + ")"
	}

	cues := ParseBytes(raw)
	if len(cues) == 0 {
		return nil, "", errors.New("متن زیرنویس معتبری در فایل یافت نشد")
	}
	return cues, displayName, nil
}

func extractBestSubtitleFromZip(zipData []byte, season, episode int) ([]byte, string, error) {
	zr, err := zip.NewReader(bytes.NewReader(zipData), int64(len(zipData)))
	if err != nil {
		return nil, "", errors.New("فایل فشرده زیرنویس قابل باز کردن نیست")
	}
	var bestFile *zip.File
	bestScore := -1
	for _, f := range zr.File {
		if f.FileInfo().IsDir() {
			continue
		}
		name := strings.ReplaceAll(f.Name, "\\", "/")
		if strings.Contains(name, "__MACOSX/") {
			continue
		}
		ext := strings.ToLower(path.Ext(name))
		if ext != ".srt" && ext != ".vtt" {
			continue
		}
		if f.UncompressedSize64 == 0 || f.UncompressedSize64 > maxOnlineSubBytes {
			continue
		}
		score := 1
		if ext == ".srt" {
			score += 2
		}
		if episode > 0 && matchesEpisode(name, season, episode) {
			score += 50
		}
		// Tie-breaker: prefer larger subtitle file (full dialog over forced/short)
		if bestFile == nil || score > bestScore || (score == bestScore && f.UncompressedSize64 > bestFile.UncompressedSize64) {
			bestFile = f
			bestScore = score
		}
	}
	if bestFile == nil {
		return nil, "", errors.New("فایل .srt یا .vtt در آرشیو زیرنویس پیدا نشد")
	}
	rc, err := bestFile.Open()
	if err != nil {
		return nil, "", err
	}
	defer rc.Close()
	data, err := io.ReadAll(io.LimitReader(rc, maxOnlineSubBytes+1))
	if err != nil {
		return nil, "", err
	}
	if len(data) > maxOnlineSubBytes {
		return nil, "", errors.New("حجم فایل زیرنویس بیش از حد مجاز است")
	}
	return data, bestFile.Name, nil
}

func httpGetBytes(ctx context.Context, client *http.Client, rawURL string, maxBytes int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", onlineUA)
	req.Header.Set("Accept", "*/*")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	return io.ReadAll(io.LimitReader(resp.Body, maxBytes))
}

func cleanHTMLText(s string) string {
	s = reStripTags.ReplaceAllString(s, " ")
	s = html.UnescapeString(s)
	return reMultiSpace.ReplaceAllString(strings.TrimSpace(s), " ")
}

func absInt(x int) int {
	if x < 0 {
		return -x
	}
	return x
}
