package scraper

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"watchit/internal/archive"
	"watchit/internal/model"
)

var (
	metahubBaseDefault = "https://images.metahub.space"
	imdbSugBaseDefault = "https://v3.sg.media-imdb.com"

	reURLIMDbID   = regexp.MustCompile(`(?i)\b(tt\d{6,9})\b`)
	reSeasonDigit = regexp.MustCompile(`\d+`)
	reSearchYear  = regexp.MustCompile(`\s*[\(\[]?(19\d{2}|20\d{2})[\)\]]?\s*$`)
	reSearchPref  = regexp.MustCompile(`^(?:دانلود\s+(?:فیلم|سریال|انیمیشن|مستند)|فیلم|سریال)\s+`)
)

// IMDbPosterURL returns the deterministic Metahub/IMDb poster URL for an IMDb ID.
func IMDbPosterURL(imdbID string) string {
	id := strings.ToLower(strings.TrimSpace(imdbID))
	if !strings.HasPrefix(id, "tt") {
		return ""
	}
	return strings.TrimRight(metahubBaseDefault, "/") + "/poster/medium/" + url.PathEscape(id) + "/img"
}

// IMDbBannerURL returns the deterministic Metahub/IMDb backdrop/banner URL for an IMDb ID.
func IMDbBannerURL(imdbID string) string {
	id := strings.ToLower(strings.TrimSpace(imdbID))
	if !strings.HasPrefix(id, "tt") {
		return ""
	}
	return strings.TrimRight(metahubBaseDefault, "/") + "/background/medium/" + url.PathEscape(id) + "/img"
}

func (c *Client) urlReachable(ctx context.Context, targetURL string) bool {
	if targetURL == "" {
		return false
	}
	cacheKey := "head:" + targetURL
	c.mu.RLock()
	ent, ok := c.cache[cacheKey]
	c.mu.RUnlock()
	if ok && time.Now().Before(ent.expiresAt) {
		return string(ent.data) == "1"
	}

	hCtx, cancel := context.WithTimeout(ctx, 3500*time.Millisecond)
	defer cancel()
	req, err := http.NewRequestWithContext(hCtx, http.MethodHead, targetURL, nil)
	if err != nil {
		return false
	}
	req.Header.Set("User-Agent", UserAgent)
	resp, err := c.httpClient.Do(req)
	okStatus := false
	if err == nil {
		okStatus = resp.StatusCode >= 200 && resp.StatusCode < 300
		resp.Body.Close()
	}

	val := []byte("0")
	if okStatus {
		val = []byte("1")
	}
	c.mu.Lock()
	c.cache[cacheKey] = cacheEntry{
		data:      val,
		expiresAt: time.Now().Add(30 * time.Minute),
	}
	c.mu.Unlock()
	return okStatus
}

func (c *Client) fetchIMDbSuggestionPoster(ctx context.Context, imdbID string) string {
	id := strings.ToLower(strings.TrimSpace(imdbID))
	if !strings.HasPrefix(id, "tt") {
		return ""
	}
	endpoint := strings.TrimRight(imdbSugBaseDefault, "/") + "/suggestion/t/" + url.PathEscape(id) + ".json"
	sCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	body, _, err := c.FetchBytes(sCtx, endpoint, 30*time.Minute, "application/json, */*")
	if err != nil {
		return ""
	}
	var parsed struct {
		D []struct {
			ID string `json:"id"`
			I  struct {
				ImageURL string `json:"imageUrl"`
			} `json:"i"`
		} `json:"d"`
	}
	if err := json.Unmarshal(body, &parsed); err != nil {
		return ""
	}
	for _, it := range parsed.D {
		if strings.EqualFold(it.ID, id) && it.I.ImageURL != "" {
			return it.I.ImageURL
		}
	}
	if len(parsed.D) > 0 && parsed.D[0].I.ImageURL != "" {
		return parsed.D[0].I.ImageURL
	}
	return ""
}

// FetchIMDbArtwork resolves both a poster (cover) and a widescreen banner URL for an IMDb ID.
// Uses Metahub's IMDb-keyed CDN first (providing separate widescreen background + poster) and
// falls back to IMDb's official suggestion API (m.media-amazon.com) if either is unavailable.
func (c *Client) FetchIMDbArtwork(ctx context.Context, imdbID string) (posterURL, bannerURL string) {
	id := strings.ToLower(strings.TrimSpace(imdbID))
	if !strings.HasPrefix(id, "tt") {
		return "", ""
	}
	candPoster := IMDbPosterURL(id)
	candBanner := IMDbBannerURL(id)

	var (
		wg       sync.WaitGroup
		posterOK bool
		bannerOK bool
	)
	wg.Add(2)
	go func() {
		defer wg.Done()
		posterOK = c.urlReachable(ctx, candPoster)
	}()
	go func() {
		defer wg.Done()
		bannerOK = c.urlReachable(ctx, candBanner)
	}()
	wg.Wait()

	if posterOK {
		posterURL = candPoster
	}
	if bannerOK {
		bannerURL = candBanner
	}

	if posterURL == "" || bannerURL == "" {
		if imdbImg := c.fetchIMDbSuggestionPoster(ctx, id); imdbImg != "" {
			if posterURL == "" {
				posterURL = imdbImg
			}
			if bannerURL == "" {
				bannerURL = imdbImg
			}
		}
	}
	if bannerURL == "" {
		bannerURL = posterURL
	}
	if posterURL == "" {
		posterURL = candPoster
	}
	if bannerURL == "" {
		bannerURL = candBanner
	}
	return posterURL, bannerURL
}

func (c *Client) fetchArchiveDetail(ctx context.Context, rawURL string) (*model.MediaDetail, error) {
	imdbID := archive.IMDbIDFromURL(rawURL)
	if imdbID == "" {
		return nil, fmt.Errorf("شناسه IMDb نامعتبر است: %s", rawURL)
	}
	ent := archive.Lookup(imdbID)
	if ent == nil {
		return nil, fmt.Errorf("عنوانی با شناسه %s در آرشیو یافت نشد", imdbID)
	}

	posterURL, bannerURL := c.FetchIMDbArtwork(ctx, imdbID)
	title := ent.Title
	if title == "" {
		title = ent.TitleFA
	}

	detail := &model.MediaDetail{
		URL:         archive.URLPrefix + imdbID,
		Title:       title,
		BannerURL:   bannerURL,
		PosterURL:   posterURL,
		Rating:      ent.Rating,
		IMDbID:      imdbID,
		Year:        ent.Year,
		Plot:        "", // Archive-only items intentionally leave plot empty
		IsSeries:    ent.IsSeries,
		IsDubbed:    ent.HasDubbed(),
		IsHardsub:   ent.HasSub(),
		MovieGroups: ent.BuildMovieGroups(),
		Seasons:     ent.BuildSeasons(),
	}
	return detail, nil
}

func qualitySignature(quality, rawURL string) string {
	res := model.ParseResolution(quality, rawURL)
	low := strings.ToLower(quality + " " + rawURL)
	has10 := strings.Contains(low, "10bit") || strings.Contains(low, "10-bit")
	has265 := strings.Contains(low, "x265") || strings.Contains(low, "hevc") || strings.Contains(low, "h265") || strings.Contains(low, "h.265")
	codec := ""
	switch {
	case has10 && has265:
		codec = "10bit-x265"
	case has265:
		codec = "x265"
	case has10:
		codec = "10bit"
	}
	return fmt.Sprintf("%d|%s", res, codec)
}

func extractSeasonNumFromTitle(title string) int {
	t := normalizePersianDigitsLocal(title)
	if m := reSeasonDigit.FindString(t); m != "" {
		if n, err := strconv.Atoi(m); err == nil && n > 0 {
			return n
		}
	}
	return 0
}

func normalizePersianDigitsLocal(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r >= '۰' && r <= '۹':
			b.WriteByte(byte('0' + (r - '۰')))
		case r >= '٠' && r <= '٩':
			b.WriteByte(byte('0' + (r - '٠')))
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

// mergeArchiveIntoDetail pairs a Film2Media detail page with the embedded archive by IMDb ID,
// adding any additional movie qualities / audio groups and missing series seasons/folders.
func mergeArchiveIntoDetail(detail *model.MediaDetail, ent *archive.Entry) {
	if detail == nil || ent == nil {
		return
	}
	if detail.Year == "" && ent.Year != "" {
		detail.Year = ent.Year
	}
	if detail.Rating == "" && ent.Rating != "" {
		detail.Rating = ent.Rating
	}

	// 1. Merge movie qualities into matching audio groups (or add missing audio groups).
	if len(ent.MovieLinks) > 0 {
		archGroups := ent.BuildMovieGroups()
		seenURL := make(map[string]struct{})
		for _, g := range detail.MovieGroups {
			for _, it := range g.Items {
				seenURL[it.URL] = struct{}{}
			}
		}

		for _, ag := range archGroups {
			targetIdx := -1
			for idx := range detail.MovieGroups {
				if detail.MovieGroups[idx].Kind == ag.Kind {
					targetIdx = idx
					break
				}
			}
			if targetIdx < 0 {
				var added []model.DownloadItem
				for _, it := range ag.Items {
					if _, dup := seenURL[it.URL]; dup {
						continue
					}
					seenURL[it.URL] = struct{}{}
					added = append(added, it)
				}
				if len(added) > 0 {
					detail.MovieGroups = append(detail.MovieGroups, model.DownloadGroup{
						Title: ag.Title,
						Kind:  ag.Kind,
						Items: added,
					})
					if ag.Kind == "dubbed" {
						detail.IsDubbed = true
					} else if ag.Kind == "hardsub" {
						detail.IsHardsub = true
					}
				}
				continue
			}

			// Existing group found: add archive items that provide new quality/codec tiers.
			existingSigs := make(map[string]struct{}, len(detail.MovieGroups[targetIdx].Items))
			for _, it := range detail.MovieGroups[targetIdx].Items {
				existingSigs[qualitySignature(it.Quality, it.URL)] = struct{}{}
			}
			appended := false
			for _, it := range ag.Items {
				if _, dup := seenURL[it.URL]; dup {
					continue
				}
				sig := qualitySignature(it.Quality, it.URL)
				if _, hasSig := existingSigs[sig]; hasSig {
					continue
				}
				seenURL[it.URL] = struct{}{}
				existingSigs[sig] = struct{}{}
				detail.MovieGroups[targetIdx].Items = append(detail.MovieGroups[targetIdx].Items, it)
				appended = true
			}
			if appended {
				sort.SliceStable(detail.MovieGroups[targetIdx].Items, func(i, j int) bool {
					ri := model.ParseResolution(detail.MovieGroups[targetIdx].Items[i].Quality, detail.MovieGroups[targetIdx].Items[i].URL)
					rj := model.ParseResolution(detail.MovieGroups[targetIdx].Items[j].Quality, detail.MovieGroups[targetIdx].Items[j].URL)
					if ri != rj {
						return ri > rj
					}
					return false
				})
			}
		}
	}

	// 2. Merge series folders / missing seasons for TV shows.
	if len(ent.SeriesFolders) > 0 {
		archSeasons := ent.BuildSeasons()
		seasonByNum := make(map[int]int, len(detail.Seasons))
		seenURL := make(map[string]struct{})
		for idx, sb := range detail.Seasons {
			if sn := extractSeasonNumFromTitle(sb.Title); sn > 0 {
				if _, exists := seasonByNum[sn]; !exists {
					seasonByNum[sn] = idx
				}
			}
			for _, g := range sb.Groups {
				for _, it := range g.Items {
					seenURL[it.URL] = struct{}{}
				}
			}
			for _, fl := range sb.FolderLinks {
				seenURL[fl.URL] = struct{}{}
			}
		}

		for _, as := range archSeasons {
			sn := extractSeasonNumFromTitle(as.Title)
			if existingIdx, ok := seasonByNum[sn]; ok {
				existingSigs := make(map[string]struct{})
				sb := &detail.Seasons[existingIdx]
				for _, g := range sb.Groups {
					for _, it := range g.Items {
						ak := it.AudioKind
						if ak == "" {
							ak = g.Kind
						}
						existingSigs[ak+"|"+qualitySignature(it.Quality, it.URL)] = struct{}{}
					}
				}
				for _, fl := range sb.FolderLinks {
					existingSigs[fl.AudioKind+"|"+qualitySignature(fl.Quality, fl.URL)] = struct{}{}
				}
				for _, fl := range as.FolderLinks {
					if _, dup := seenURL[fl.URL]; dup {
						continue
					}
					sig := fl.AudioKind + "|" + qualitySignature(fl.Quality, fl.URL)
					if _, hasSig := existingSigs[sig]; hasSig {
						continue
					}
					seenURL[fl.URL] = struct{}{}
					existingSigs[sig] = struct{}{}
					sb.FolderLinks = append(sb.FolderLinks, fl)
				}
			} else {
				as.Expanded = len(detail.Seasons) == 0
				detail.Seasons = append(detail.Seasons, as)
				detail.IsSeries = true
			}
		}
	}
}

func cleanSearchDedupeTitle(raw string) string {
	s := strings.TrimSpace(raw)
	s = reSearchPref.ReplaceAllString(s, "")
	s = reSearchYear.ReplaceAllString(s, "")
	return archive.NormalizeSearchText(s)
}

func mergeSearchWithArchive(f2mItems []model.SearchItem, query string) []model.SearchItem {
	archHits := archive.Search(query, 24)
	if len(archHits) == 0 {
		return f2mItems
	}

	seenIMDb := make(map[string]struct{}, len(f2mItems))
	seenTitleYear := make(map[string]struct{}, len(f2mItems)*2)
	seenTitle := make(map[string]struct{}, len(f2mItems)*2)

	for _, it := range f2mItems {
		if m := reURLIMDbID.FindStringSubmatch(it.URL); len(m) > 1 {
			seenIMDb[strings.ToLower(m[1])] = struct{}{}
		}
		if nt := cleanSearchDedupeTitle(it.Title); nt != "" {
			seenTitle[nt] = struct{}{}
			if it.Year != "" {
				seenTitleYear[nt+"|"+it.Year] = struct{}{}
			}
		}
		if nf := cleanSearchDedupeTitle(it.TitleFA); nf != "" {
			seenTitle[nf] = struct{}{}
			if it.Year != "" {
				seenTitleYear[nf+"|"+it.Year] = struct{}{}
			}
		}
	}

	out := make([]model.SearchItem, 0, len(f2mItems)+len(archHits))
	out = append(out, f2mItems...)

	for _, ent := range archHits {
		if _, dup := seenIMDb[ent.IMDbID]; dup {
			continue
		}
		nt := cleanSearchDedupeTitle(ent.Title)
		nf := cleanSearchDedupeTitle(ent.TitleFA)
		if nt != "" {
			if ent.Year != "" {
				if _, dup := seenTitleYear[nt+"|"+ent.Year]; dup {
					continue
				}
			}
			if _, dup := seenTitle[nt]; dup {
				continue
			}
		}
		if nf != "" {
			if ent.Year != "" {
				if _, dup := seenTitleYear[nf+"|"+ent.Year]; dup {
					continue
				}
			}
			if _, dup := seenTitle[nf]; dup {
				continue
			}
		}

		seenIMDb[ent.IMDbID] = struct{}{}
		title := ent.Title
		if title == "" {
			title = ent.TitleFA
		}
		itemType := "movie"
		if ent.IsSeries {
			itemType = "series"
		}
		out = append(out, model.SearchItem{
			ID:        ent.IMDbID,
			Title:     title,
			TitleFA:   ent.TitleFA,
			URL:       archive.URLPrefix + ent.IMDbID,
			PosterURL: IMDbPosterURL(ent.IMDbID),
			Rating:    ent.Rating,
			Year:      ent.Year,
			Type:      itemType,
			IsDubbed:  ent.HasDubbed(),
			IsHardsub: ent.HasSub(),
		})
	}
	return out
}
