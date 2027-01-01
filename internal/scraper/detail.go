package scraper

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
	"watchit/internal/archive"
	"watchit/internal/model"
)

var (
	reH1Title        = regexp.MustCompile(`(?is)<h1[^>]*class="[^"]*entry-title[^"]*"[^>]*>(.*?)</h1>`)
	reIMDbRating     = regexp.MustCompile(`(?is)imdb\.com/title/[^"']*"[^>]*>.*?<strong[^>]*>([^<]+)</strong>`)
	reIMDbID         = regexp.MustCompile(`(?i)imdb\.com/title/(tt\d+)`)
	reSatisfaction   = regexp.MustCompile(`(?is)<span[^>]*class="[^"]*feedback-satisfaction[^"]*"[^>]*>([^<]+)</span>`)
	reGroupTitleP    = regexp.MustCompile(`(?is)<p[^>]*class="[^"]*title[^"]*"[^>]*>(.*?)</p>`)
	reSpanText       = regexp.MustCompile(`(?is)<span[^>]*class="(?:[^"]*\s)?text(?:\s[^"]*)?"[^>]*>(.*?)</span>`)
	reQualityAfter   = regexp.MustCompile(`(?is)کیفیت\s*:?\s*</span>\s*(?:<span[^>]*>)?\s*([^<\r\n]+)`)
	reEncoderText    = regexp.MustCompile(`(?is)انکودر\s*:?\s*</span>\s*([^<\r\n]+)`)
	reRuntimeText    = regexp.MustCompile(`(?is)زمان\s*:\s*([^<\r\n]+)`)
	reAgeText        = regexp.MustCompile(`(?is)رده‌سنی\s*:\s*([^<\r\n]+)`)
	reCountryBlock   = regexp.MustCompile(`(?is)کشور سازنده\s*:?\s*</span>\s*(.*?)</div>`)
	reHandleDownload = regexp.MustCompile(`handleDownloadClick\(\s*['"]([^'"]+)['"]`)
	reBtnBadge       = regexp.MustCompile(`(?is)<span[^>]*class="[^"]*btn-lighten[^"]*"[^>]*>(.*?)</span>`)
	rePersonBgURL    = regexp.MustCompile(`(?i)background-image\s*:\s*url\(\s*['"]?([^)'"]+)['"]?\s*\)`)
	rePersonName     = regexp.MustCompile(`(?is)<div[^>]*class="[^"]*person-name[^"]*"[^>]*>(.*?)</div>`)
	rePersonRole     = regexp.MustCompile(`(?is)<div[^>]*class="[^"]*person-role[^"]*"[^>]*>(.*?)</div>`)
	reH3Any          = regexp.MustCompile(`(?is)<h3[^>]*>(.*?)</h3>`)
	reRelatedTitle   = regexp.MustCompile(`(?is)<h[2-5][^>]*id="related-posts-title"[^>]*>(.*?)</h[2-5]>`)
	reFDLJSONScript  = regexp.MustCompile(`(?is)<script[^>]*type=["']application/json["'][^>]*>(.*?)</script>`)
	reButtonTag      = regexp.MustCompile(`(?is)<button\b[^>]*>.*?</button>`)
	reOpenButton     = regexp.MustCompile(`(?is)<button\b[^>]*>`)
)

// FetchDetail fetches and extracts banner, plot, metadata, and #downloads from a movie/series page,
// pairing with the embedded secondary archive by IMDb ID (or serving directly for archive:// URLs).
func (c *Client) FetchDetail(ctx context.Context, pageURL string) (*model.MediaDetail, error) {
	if archive.IsArchiveURL(pageURL) {
		return c.fetchArchiveDetail(ctx, pageURL)
	}

	resolved := c.ResolvePageURL(pageURL)
	var detail *model.MediaDetail
	if u, err := url.Parse(resolved); err == nil && (u.Host == "" || c.isKnownSiteHost(u.Host)) {
		reqURI := u.RequestURI()
		if reqURI == "" {
			reqURI = "/"
		}
		body, usedURL, fErr := c.fetchSiteWithFailover(ctx, reqURI, 5*time.Minute, "", func(b []byte) bool {
			d := c.ParseDetail(resolved, string(b))
			return d.Title != "" || len(d.MovieGroups) > 0 || len(d.Seasons) > 0
		})
		if fErr != nil {
			return nil, fErr
		}
		detail = c.ParseDetail(usedURL, string(body))
	} else {
		body, _, err := c.FetchBytes(ctx, resolved, 5*time.Minute, "")
		if err != nil {
			return nil, err
		}
		detail = c.ParseDetail(resolved, string(body))
	}

	if detail != nil && detail.IMDbID != "" {
		if ent := archive.Lookup(detail.IMDbID); ent != nil {
			mergeArchiveIntoDetail(detail, ent)
		}
		if detail.BannerURL == "" || detail.PosterURL == "" {
			p, b := c.FetchIMDbArtwork(ctx, detail.IMDbID)
			if detail.PosterURL == "" {
				detail.PosterURL = p
			}
			if detail.BannerURL == "" {
				detail.BannerURL = b
			}
		}
	}
	return detail, nil
}

// ParseDetail parses a movie or series page HTML into a MediaDetail struct.
func (c *Client) ParseDetail(pageURL, htmlDoc string) *model.MediaDetail {
	detail := &model.MediaDetail{
		URL:      pageURL,
		IsSeries: strings.Contains(pageURL, "/series/"),
	}

	intro := extractTagByID(htmlDoc, "section", "post-intro")
	if intro == "" {
		intro = htmlDoc
	}

	// Banner & Poster
	for _, imgTag := range reImgTag.FindAllString(intro, 12) {
		cls := extractAttr(imgTag, "class")
		src := extractAttr(imgTag, "src")
		if src == "" {
			src = extractAttr(imgTag, "data-src")
		}
		if strings.Contains(cls, "coverimg") && !strings.Contains(cls, "mb-coverimg") && detail.BannerURL == "" {
			detail.BannerURL = c.ResolveImageURL(src)
		} else if strings.Contains(cls, "mb-coverimg") && detail.BannerURL == "" {
			detail.BannerURL = c.ResolveImageURL(src)
		}
	}
	if detail.BannerURL == "" {
		for _, imgTag := range reImgTag.FindAllString(htmlDoc, 16) {
			if strings.Contains(extractAttr(imgTag, "class"), "coverimg") {
				detail.BannerURL = c.ResolveImageURL(extractAttr(imgTag, "src"))
				break
			}
		}
	}

	if figIdx := strings.Index(intro, `<figure class="entry-poster"`); figIdx >= 0 {
		figBlock, _ := findBalancedTag(intro, figIdx, "figure")
		if imgTag := reImgTag.FindString(figBlock); imgTag != "" {
			src := extractAttr(imgTag, "src")
			if src == "" {
				src = extractAttr(imgTag, "data-src")
			}
			detail.PosterURL = c.ResolveImageURL(src)
		}
	}

	if m := reH1Title.FindStringSubmatch(intro); len(m) > 1 {
		detail.Title = cleanText(m[1])
		if ym := reYearInHero.FindString(detail.Title); ym != "" {
			detail.Year = sanitizeMeta(ym)
		}
	}
	if m := reIMDbRating.FindStringSubmatch(intro); len(m) > 1 {
		detail.Rating = sanitizeRating(cleanText(m[1]))
	}
	if m := reIMDbID.FindStringSubmatch(intro); len(m) > 1 {
		detail.IMDbID = strings.ToLower(m[1])
	} else if m := reIMDbID.FindStringSubmatch(htmlDoc); len(m) > 1 {
		detail.IMDbID = strings.ToLower(m[1])
	}
	if m := reSatisfaction.FindStringSubmatch(intro); len(m) > 1 {
		detail.Satisfaction = sanitizeMeta(cleanText(m[1]))
	}

	detail.IsDubbed = strings.Contains(intro, `title="دوبله فارسی"`)
	detail.IsHardsub = strings.Contains(intro, `title="زیرنویس چسبیده"`)

	// Plot (entry-excerpt)
	if exIdx := strings.Index(intro, `class="entry-excerpt`); exIdx >= 0 {
		divStart := strings.LastIndex(intro[:exIdx], "<div")
		if divStart >= 0 {
			exBlock, _ := findBalancedTag(intro, divStart, "div")
			detail.Plot = cleanText(exBlock)
		}
	}

	// Genres
	if gIdx := strings.Index(intro, `class="entry-genres`); gIdx >= 0 {
		divStart := strings.LastIndex(intro[:gIdx], "<div")
		if divStart >= 0 {
			gBlock, _ := findBalancedTag(intro, divStart, "div")
			for _, aMatch := range reAnchorTag.FindAllString(gBlock, -1) {
				if g := cleanText(aMatch); g != "" {
					detail.Genres = append(detail.Genres, g)
				}
			}
		}
	}

	// Metadata (Runtime, Age, Country)
	if m := reRuntimeText.FindStringSubmatch(intro); len(m) > 1 {
		detail.Runtime = sanitizeMeta(cleanText(m[1]))
	}
	if m := reAgeText.FindStringSubmatch(intro); len(m) > 1 {
		detail.AgeRating = sanitizeMeta(cleanText(m[1]))
	}
	if m := reCountryBlock.FindStringSubmatch(intro); len(m) > 1 {
		detail.Country = sanitizeMeta(cleanText(m[1]))
	}

	// Cast (بازیگران) & Directors (کارگردان)
	c.parsePersons(intro, detail)

	// Parse #downloads section
	dlSec := extractTagByID(htmlDoc, "section", "downloads")
	if dlSec != "" {
		// Modern film2media-downloads (.fdl) box: JSON-driven for series, tabbed HTML for movies.
		if fdlBlock := extractDivByClass(dlSec, "fdl"); fdlBlock != "" {
			if seasons := c.parseFDLSeriesDownloads(fdlBlock); len(seasons) > 0 {
				detail.IsSeries = true
				detail.Seasons = seasons
				detail.Seasons[0].Expanded = true
			} else if groups := c.parseFDLMovieDownloads(fdlBlock); len(groups) > 0 {
				detail.MovieGroups = groups
			}
		}

		// Legacy / previous download-season and download-list fallback.
		if len(detail.Seasons) == 0 && len(detail.MovieGroups) == 0 {
			// Note: legacy series sometimes place <div class="download-season"> right after </section>,
			// or inside <section id="downloads">. Check both #downloads and trailing sibling download-season blocks.
			dlScope := dlSec
			if strings.Contains(htmlDoc, `class="download-season`) && !strings.Contains(dlSec, `class="download-season`) {
				if secIdx := strings.Index(htmlDoc, `id="downloads"`); secIdx >= 0 {
					dlScope = htmlDoc[secIdx:]
				}
			}

			if strings.Contains(dlScope, `class="download-season`) {
				detail.IsSeries = true
				detail.Seasons = c.parseSeriesDownloads(dlScope)
				if len(detail.Seasons) > 0 {
					detail.Seasons[0].Expanded = true
				}
			} else {
				detail.MovieGroups = c.parseDownloadLists(dlScope)
			}
		}
	}

	// Suggested / Related items (پیشنهادی)
	if relSec := extractTagByID(htmlDoc, "section", "related-posts"); relSec != "" {
		if tm := reRelatedTitle.FindStringSubmatch(relSec); len(tm) > 1 {
			detail.RelatedTitle = cleanText(tm[1])
		}
		if detail.RelatedTitle == "" {
			detail.RelatedTitle = "پیشنهادی"
		}
		lowerRel := strings.ToLower(relSec)
		search := 0
		for {
			idx := strings.Index(lowerRel[search:], "<article")
			if idx < 0 {
				break
			}
			pos := search + idx
			artHTML, endPos := findBalancedTag(relSec, pos, "article")
			if card, ok := c.parseEntryCard(artHTML); ok {
				detail.Related = append(detail.Related, card)
			}
			if endPos > pos {
				search = endPos
			} else {
				search = pos + 8
			}
		}
	}

	return detail
}

func (c *Client) parsePersons(intro string, detail *model.MediaDetail) {
	lower := strings.ToLower(intro)
	search := 0
	for {
		idx := strings.Index(lower[search:], `class="persons-list"`)
		if idx < 0 {
			break
		}
		divStart := strings.LastIndex(lower[:search+idx], "<div")
		if divStart < 0 {
			break
		}
		listBlock, endPos := findBalancedTag(intro, divStart, "div")
		heading := ""
		if hm := reH3Any.FindStringSubmatch(listBlock); len(hm) > 1 {
			heading = cleanText(hm[1])
		}

		var people []model.Person
		for _, aMatch := range reAnchorTag.FindAllString(listBlock, -1) {
			openA := reOpenAnchor.FindString(aMatch)
			var p model.Person
			p.URL = c.ResolvePageURL(extractAttr(openA, "href"))
			if nm := rePersonName.FindStringSubmatch(aMatch); len(nm) > 1 {
				p.Name = cleanText(nm[1])
			}
			if rm := rePersonRole.FindStringSubmatch(aMatch); len(rm) > 1 {
				p.Role = cleanText(rm[1])
			}
			if bm := rePersonBgURL.FindStringSubmatch(aMatch); len(bm) > 1 {
				p.PhotoURL = c.ResolveImageURL(bm[1])
			}
			if p.Name != "" {
				people = append(people, p)
			}
		}

		if strings.Contains(heading, "کارگردان") {
			detail.Directors = append(detail.Directors, people...)
		} else {
			detail.Cast = append(detail.Cast, people...)
		}

		if endPos > divStart {
			search = endPos
		} else {
			search += idx + 20
		}
	}
}

func (c *Client) parseSeriesDownloads(scope string) []model.SeasonBlock {
	var seasons []model.SeasonBlock
	lower := strings.ToLower(scope)
	search := 0
	for {
		idx := strings.Index(lower[search:], `class="download-season`)
		if idx < 0 {
			break
		}
		divStart := strings.LastIndex(lower[:search+idx], "<div")
		if divStart < 0 {
			break
		}
		seasonHTML, endPos := findBalancedTag(scope, divStart, "div")
		var sb model.SeasonBlock

		// Header button
		if btnStart := strings.Index(seasonHTML, "<button"); btnStart >= 0 {
			btnHTML, _ := findBalancedTag(seasonHTML, btnStart, "button")
			if bm := reBtnBadge.FindStringSubmatch(btnHTML); len(bm) > 1 {
				sb.Badge = cleanText(bm[1])
				btnHTML = strings.Replace(btnHTML, bm[0], "", 1)
			}
			sb.Title = cleanText(btnHTML)
		}

		if strings.Contains(seasonHTML, `class="download-list`) {
			sb.Groups = c.parseModernSeasonGroups(seasonHTML)
		}

		// Also parse direct/folder links outside download-list (legacy multi-season packs or mixed boxes)
		if len(sb.Groups) == 0 || strings.Contains(seasonHTML, `class="series-downloaditems`) {
			seen := make(map[string]struct{})
			for _, grp := range sb.Groups {
				for _, it := range grp.Items {
					seen[it.URL] = struct{}{}
				}
			}
			for _, fl := range c.parseLegacySeasonLinks(seasonHTML) {
				if _, dup := seen[fl.URL]; !dup {
					sb.FolderLinks = append(sb.FolderLinks, fl)
					seen[fl.URL] = struct{}{}
				}
			}
		}

		if sb.Title != "" && (len(sb.Groups) > 0 || len(sb.FolderLinks) > 0) {
			seasons = append(seasons, sb)
		}

		if endPos > divStart {
			search = endPos
		} else {
			search += idx + 20
		}
	}
	return seasons
}

func (c *Client) parseModernSeasonGroups(seasonHTML string) []model.DownloadGroup {
	var groups []model.DownloadGroup
	lower := strings.ToLower(seasonHTML)
	search := 0
	for {
		idx := strings.Index(lower[search:], `class="download-list`)
		if idx < 0 {
			break
		}
		divStart := strings.LastIndex(lower[:search+idx], "<div")
		if divStart < 0 {
			break
		}
		groupHTML, endPos := findBalancedTag(seasonHTML, divStart, "div")
		grp := model.DownloadGroup{
			Kind: detectGroupKind(groupHTML),
		}
		if tm := reGroupTitleP.FindStringSubmatch(groupHTML); len(tm) > 1 {
			grp.Title = cleanText(tm[1])
		}

		// Each <li> represents a quality tier with nested episode buttons inside series-downloaditems.
		liSearch := 0
		lGroup := strings.ToLower(groupHTML)
		for {
			liIdx := strings.Index(lGroup[liSearch:], "<li")
			if liIdx < 0 {
				break
			}
			liPos := liSearch + liIdx
			liHTML, liEnd := findBalancedTag(groupHTML, liPos, "li")

			quality := extractQualityText(liHTML)
			encoder := ""
			if em := reEncoderText.FindStringSubmatch(liHTML); len(em) > 1 {
				encoder = sanitizeMeta(cleanText(em[1]))
			}

			episodes := c.extractEpisodeItems(liHTML, quality, encoder, grp.Kind)
			grp.Items = append(grp.Items, episodes...)

			if liEnd > liPos {
				liSearch = liEnd
			} else {
				liSearch = liPos + 3
			}
		}

		if len(grp.Items) > 0 {
			groups = append(groups, grp)
		}
		if endPos > divStart {
			search = endPos
		} else {
			search += idx + 20
		}
	}
	return groups
}

func extractQualityText(liHTML string) string {
	if qm := reSpanText.FindStringSubmatch(liHTML); len(qm) > 1 {
		q := cleanText(qm[1])
		if q != "" && !strings.Contains(q, "تعداد قسمت") && !strings.Contains(q, "انکودر") && !strings.Contains(q, "میانگین حجم") {
			return q
		}
	}
	if qm := reQualityAfter.FindStringSubmatch(liHTML); len(qm) > 1 {
		q := cleanText(qm[1])
		if q != "" && !strings.Contains(q, "تعداد قسمت") && !strings.Contains(q, "انکودر") && !strings.Contains(q, "میانگین حجم") {
			return q
		}
	}
	return ""
}

func (c *Client) isSiteNavigationURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	lowPath := strings.ToLower(u.Path)
	for _, seg := range []string{"/profile", "/login", "/register", "/wp-login", "/actors/", "/directors/", "/genres/"} {
		if strings.Contains(lowPath, seg) {
			return true
		}
	}
	if u.Host != "" && c.isKnownSiteHost(u.Host) && !isPlayableOrMediaURL(raw) {
		return true
	}
	if u.Host == "" && strings.HasPrefix(raw, "/") && !isPlayableOrMediaURL(raw) {
		return true
	}
	return false
}

func (c *Client) parseLegacySeasonLinks(seasonHTML string) []model.DownloadItem {
	var items []model.DownloadItem
	seen := make(map[string]struct{})
	for _, aMatch := range reAnchorTag.FindAllString(seasonHTML, -1) {
		openA := reOpenAnchor.FindString(aMatch)
		cls := extractAttr(openA, "class")
		if strings.Contains(cls, "require-login") {
			continue
		}
		href := strings.TrimSpace(extractAttr(openA, "href"))
		if href == "" || strings.HasPrefix(href, "#") || strings.HasPrefix(strings.ToLower(href), "javascript:") || strings.Contains(href, "?playit=") {
			continue
		}
		if c.isSiteNavigationURL(href) {
			continue
		}
		isMedia := isPlayableOrMediaURL(href)
		isFolder := strings.HasSuffix(strings.Split(href, "?")[0], "/")
		if !isMedia && !isFolder {
			continue
		}
		if _, dup := seen[href]; dup {
			continue
		}
		seen[href] = struct{}{}

		rawLabel := cleanText(aMatch)
		if rawLabel == "" && !isFolder {
			rawLabel = filenameFromURL(href)
		}
		if rawLabel == "" {
			continue
		}
		label := rawLabel
		if !isFolder {
			label = model.CleanEpisodeLabel(rawLabel, href)
		}
		items = append(items, model.DownloadItem{
			Label:     label,
			Quality:   model.DetectQualityLabel(rawLabel, href),
			URL:       href,
			IsFolder:  isFolder,
			AudioKind: model.DetectAudioKind(rawLabel, href),
		})
	}
	return items
}

func (c *Client) extractEpisodeItems(liHTML, quality, encoder, kind string) []model.DownloadItem {
	var items []model.DownloadItem
	seen := make(map[string]struct{})
	addItem := func(href, rawLabel string) {
		if href == "" || strings.HasPrefix(href, "#") || strings.HasPrefix(strings.ToLower(href), "javascript:") {
			return
		}
		if strings.Contains(href, "?playit=") || !isPlayableOrMediaURL(href) {
			return
		}
		if _, dup := seen[href]; dup {
			return
		}
		seen[href] = struct{}{}

		q := sanitizeQualityCodec(strings.TrimSpace(quality), href)
		if q == "" {
			q = model.DetectQualityLabel(rawLabel, href)
		}
		lbl := model.CleanEpisodeLabel(rawLabel, href)
		items = append(items, model.DownloadItem{
			Label:     lbl,
			Quality:   q,
			Encoder:   encoder,
			URL:       href,
			AudioKind: kind,
		})
	}

	for _, aMatch := range reAnchorTag.FindAllString(liHTML, -1) {
		openA := reOpenAnchor.FindString(aMatch)
		cls := extractAttr(openA, "class")
		if strings.Contains(cls, "require-login") {
			continue
		}
		href := strings.TrimSpace(extractAttr(openA, "href"))
		addItem(href, cleanText(aMatch))
	}
	for _, m := range reHandleDownload.FindAllStringSubmatch(liHTML, -1) {
		if len(m) > 1 {
			addItem(strings.TrimSpace(m[1]), "")
		}
	}
	return items
}

func (c *Client) parseDownloadLists(scope string) []model.DownloadGroup {
	var groups []model.DownloadGroup
	lower := strings.ToLower(scope)
	search := 0
	for {
		idx := strings.Index(lower[search:], `class="download-list`)
		if idx < 0 {
			break
		}
		divStart := strings.LastIndex(lower[:search+idx], "<div")
		if divStart < 0 {
			break
		}
		groupHTML, endPos := findBalancedTag(scope, divStart, "div")
		grp := model.DownloadGroup{
			Kind: detectGroupKind(groupHTML),
		}
		if tm := reGroupTitleP.FindStringSubmatch(groupHTML); len(tm) > 1 {
			grp.Title = cleanText(tm[1])
		}

		liSearch := 0
		lGroup := strings.ToLower(groupHTML)
		for {
			liIdx := strings.Index(lGroup[liSearch:], "<li")
			if liIdx < 0 {
				break
			}
			liPos := liSearch + liIdx
			liHTML, liEnd := findBalancedTag(groupHTML, liPos, "li")

			quality := extractQualityText(liHTML)
			encoder := ""
			if em := reEncoderText.FindStringSubmatch(liHTML); len(em) > 1 {
				encoder = sanitizeMeta(cleanText(em[1]))
			}

			mediaURL := extractMovieDirectURL(liHTML)
			if mediaURL != "" {
				quality = sanitizeQualityCodec(quality, mediaURL)
				label := quality
				if label == "" {
					label = filenameFromURL(mediaURL)
				}
				grp.Items = append(grp.Items, model.DownloadItem{
					Label:     label,
					Quality:   quality,
					Encoder:   encoder,
					URL:       mediaURL,
					AudioKind: grp.Kind,
				})
			}

			if liEnd > liPos {
				liSearch = liEnd
			} else {
				liSearch = liPos + 3
			}
		}

		if len(grp.Items) > 0 {
			groups = append(groups, grp)
		}
		if endPos > divStart {
			search = endPos
		} else {
			search += idx + 20
		}
	}
	return groups
}

func extractMovieDirectURL(liHTML string) string {
	for _, openA := range reOpenAnchor.FindAllString(liHTML, -1) {
		cls := extractAttr(openA, "class")
		if strings.Contains(cls, "require-login") {
			continue
		}
		href := extractAttr(openA, "href")
		if href != "" && href != "#" && !strings.Contains(href, "?playit=") && isPlayableOrMediaURL(href) {
			return href
		}
	}
	if m := reHandleDownload.FindStringSubmatch(liHTML); len(m) > 1 {
		return m[1]
	}
	return ""
}

// FetchDirectoryEpisodes fetches a legacy season directory listing and returns playable episode URLs
// (including 1 level of nested quality/audio subdirectories if present).
func (c *Client) FetchDirectoryEpisodes(ctx context.Context, dirURL string) ([]model.DownloadItem, error) {
	body, _, err := c.FetchBytes(ctx, dirURL, 5*time.Minute, "")
	if err != nil {
		return nil, err
	}
	files, subDirs := parseDirectoryHTML(dirURL, string(body))
	if len(subDirs) == 0 {
		return files, nil
	}

	var validSubs []model.DownloadItem
	for _, sd := range subDirs {
		if isIgnoredMediaSubdir(sd.Label) {
			continue
		}
		validSubs = append(validSubs, sd)
		if len(validSubs) >= 10 {
			break
		}
	}
	if len(validSubs) == 0 {
		return files, nil
	}

	subResults := make([][]model.DownloadItem, len(validSubs))
	sem := make(chan struct{}, 3)
	var wg sync.WaitGroup
	for i, sd := range validSubs {
		wg.Add(1)
		go func(idx int, sub model.DownloadItem) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			sBody, _, sErr := c.FetchBytes(ctx, sub.URL, 5*time.Minute, "")
			if sErr != nil {
				return
			}
			subFiles, _ := parseDirectoryHTML(sub.URL, string(sBody))
			subQ := model.DetectQualityLabel(sub.Label, sub.URL)
			subAudio := model.DetectAudioKind(sub.Label, sub.URL)
			for j := range subFiles {
				if subFiles[j].Quality == "" && subQ != "" {
					subFiles[j].Quality = subQ
				}
				if subFiles[j].AudioKind == "" && subAudio != "" {
					subFiles[j].AudioKind = subAudio
				}
			}
			subResults[idx] = subFiles
		}(i, sd)
	}
	wg.Wait()

	seen := make(map[string]struct{}, len(files))
	for _, it := range files {
		seen[it.URL] = struct{}{}
	}
	for _, sf := range subResults {
		for _, it := range sf {
			if _, dup := seen[it.URL]; !dup {
				seen[it.URL] = struct{}{}
				files = append(files, it)
			}
		}
	}
	return files, nil
}

func isIgnoredMediaSubdir(name string) bool {
	low := strings.ToLower(strings.TrimSpace(strings.TrimRight(name, "/")))
	switch low {
	case "sub", "subs", "subtitle", "subtitles", "srt", "poster", "posters", "cover", "covers", "sample", "samples", "trailer", "trailers", "extras":
		return true
	}
	return strings.Contains(low, "subtitle") || strings.Contains(low, "sample") || strings.Contains(low, "trailer")
}

// ParseDirectoryListing extracts playable video files from an Apache/Nginx directory index HTML page.
func ParseDirectoryListing(baseDirURL, htmlDoc string) []model.DownloadItem {
	files, _ := parseDirectoryHTML(baseDirURL, htmlDoc)
	return files
}

func parseDirectoryHTML(baseDirURL, htmlDoc string) (files []model.DownloadItem, subDirs []model.DownloadItem) {
	base, err := url.Parse(baseDirURL)
	basePathClean := ""
	if err == nil {
		basePathClean = strings.TrimRight(base.Path, "/") + "/"
	}
	seenFiles := make(map[string]struct{})
	seenDirs := make(map[string]struct{})

	for _, aMatch := range reAnchorTag.FindAllString(htmlDoc, -1) {
		openA := reOpenAnchor.FindString(aMatch)
		href := strings.TrimSpace(extractAttr(openA, "href"))
		if href == "" || href == "../" || href == "./" || strings.HasPrefix(href, "?") || strings.HasPrefix(href, "#") {
			continue
		}
		resolved := href
		var refU *url.URL
		if err == nil {
			if rParsed, rErr := url.Parse(href); rErr == nil {
				refU = base.ResolveReference(rParsed)
				resolved = refU.String()
			}
		}
		rawLabel := cleanText(aMatch)
		noQuery := strings.Split(resolved, "?")[0]

		if isPlayableOrMediaURL(resolved) {
			if _, dup := seenFiles[resolved]; dup {
				continue
			}
			seenFiles[resolved] = struct{}{}
			if rawLabel == "" || strings.HasSuffix(rawLabel, "..") || strings.HasSuffix(rawLabel, "..>") {
				rawLabel = filenameFromURL(resolved)
			}
			files = append(files, model.DownloadItem{
				Label:     model.CleanEpisodeLabel(rawLabel, resolved),
				Quality:   model.DetectQualityLabel(rawLabel, filenameFromURL(resolved), baseDirURL),
				URL:       resolved,
				AudioKind: model.DetectAudioKind(rawLabel, filenameFromURL(resolved), baseDirURL),
			})
			continue
		}

		if strings.HasSuffix(noQuery, "/") && refU != nil && err == nil {
			if refU.RawQuery != "" || !strings.EqualFold(refU.Host, base.Host) {
				continue
			}
			refPathClean := strings.TrimRight(refU.Path, "/") + "/"
			if len(refPathClean) <= len(basePathClean) || !strings.HasPrefix(refPathClean, basePathClean) {
				continue
			}
			if _, dup := seenDirs[resolved]; dup {
				continue
			}
			seenDirs[resolved] = struct{}{}
			dirName := strings.Trim(strings.TrimPrefix(refPathClean, basePathClean), "/")
			if decoded, decErr := url.PathUnescape(dirName); decErr == nil && decoded != "" {
				dirName = decoded
			}
			if dirName == "" {
				dirName = rawLabel
			}
			subDirs = append(subDirs, model.DownloadItem{
				Label:    dirName,
				URL:      resolved,
				IsFolder: true,
			})
		}
	}
	return files, subDirs
}

func detectGroupKind(groupHTML string) string {
	lower := strings.ToLower(groupHTML)
	tagEnd := strings.IndexByte(lower, '>')
	head := lower
	if tagEnd > 0 {
		head = lower[:tagEnd]
	}
	switch {
	case strings.Contains(head, "dubbled") || strings.Contains(lower, "دوبله"):
		return "dubbed"
	case strings.Contains(lower, "بدون زیرنویس"):
		return "original"
	case strings.Contains(head, "hardsub") || strings.Contains(lower, "زیرنویس"):
		return "hardsub"
	default:
		return "other"
	}
}

func isPlayableOrMediaURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	ext := strings.ToLower(path.Ext(u.Path))
	switch ext {
	case ".mkv", ".mp4", ".avi", ".webm", ".mov", ".m4v":
		return true
	default:
		return false
	}
}

func filenameFromURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	base := path.Base(u.Path)
	if decoded, decErr := url.PathUnescape(base); decErr == nil {
		return decoded
	}
	return base
}

func sanitizeMeta(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	low := strings.ToLower(s)
	switch low {
	case "-", "--", "---", "—", "–", ".", "..", "...", ".-.", "?",
		"n/a", "na", "none", "null", "unknown", "نامشخص", "ندارد", "0", "0%", "0 دقیقه":
		return ""
	}
	hasAlphaNum := false
	for _, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			hasAlphaNum = true
			break
		}
	}
	if !hasAlphaNum {
		return ""
	}
	return s
}

func sanitizeRating(s string) string {
	s = sanitizeMeta(s)
	if s == "" {
		return ""
	}
	for _, r := range s {
		if (r >= '1' && r <= '9') || (r >= '۱' && r <= '۹') {
			return s
		}
	}
	return ""
}

// --- Modern film2media-downloads (.fdl) parser ---

type fdlSeriesPayload struct {
	Base    json.RawMessage `json:"base"`
	Seasons []fdlSeasonData `json:"seasons"`
}

type fdlSeasonData struct {
	Types json.RawMessage `json:"types"`
	Note  json.RawMessage `json:"note"`
}

type fdlQualityData struct {
	Q    string              `json:"q"`
	Spec string              `json:"spec"`
	Eps  [][]json.RawMessage `json:"eps"`
}

func hasCSSClass(classAttr, target string) bool {
	for _, tok := range strings.Fields(classAttr) {
		if tok == target {
			return true
		}
	}
	return false
}

func extractDivByClass(doc, targetClass string) string {
	lower := strings.ToLower(doc)
	search := 0
	for {
		idx := strings.Index(lower[search:], "<div")
		if idx < 0 {
			return ""
		}
		pos := search + idx
		nextIdx := pos + 4
		if nextIdx < len(doc) && (doc[nextIdx] == '>' || doc[nextIdx] == ' ' || doc[nextIdx] == '\t' || doc[nextIdx] == '\n' || doc[nextIdx] == '\r') {
			tagEnd, _ := findTagEnd(doc, pos)
			if tagEnd < 0 {
				return ""
			}
			openTag := doc[pos:tagEnd]
			if hasCSSClass(extractAttr(openTag, "class"), targetClass) {
				block, _ := findBalancedTag(doc, pos, "div")
				return block
			}
			search = tagEnd
		} else {
			search = nextIdx
		}
	}
}

func fdlTypeToKind(fdlType string) string {
	switch strings.ToLower(strings.TrimSpace(fdlType)) {
	case "dub":
		return "dubbed"
	case "sub":
		return "hardsub"
	case "none":
		return "original"
	default:
		return "other"
	}
}

func fdlDefaultTypeTitle(fdlType string) string {
	switch strings.ToLower(strings.TrimSpace(fdlType)) {
	case "dub":
		return "دوبله فارسی"
	case "sub":
		return "زیرنویس چسبیده"
	case "none":
		return "بدون زیرنویس"
	default:
		return ""
	}
}

func formatFDLSizeMB(mb int) string {
	if mb <= 0 {
		return ""
	}
	if mb >= 1000 {
		gb := float64(mb) / 1024.0
		s := fmt.Sprintf("%.1f", gb)
		s = strings.TrimSuffix(s, ".0")
		return s + " GB"
	}
	return fmt.Sprintf("%d MB", mb)
}

func urlHasX264(mediaURL string) bool {
	low := strings.ToLower(mediaURL)
	return strings.Contains(low, "x264") || strings.Contains(low, "h264") || strings.Contains(low, "h.264") || strings.Contains(low, ".avc.") || strings.Contains(low, "_avc_")
}

func urlHasX265(mediaURL string) bool {
	low := strings.ToLower(mediaURL)
	return strings.Contains(low, "x265") || strings.Contains(low, "hevc") || strings.Contains(low, "h265") || strings.Contains(low, "h.265")
}

func urlHas10Bit(mediaURL string) bool {
	low := strings.ToLower(mediaURL)
	return strings.Contains(low, "10bit") || strings.Contains(low, "10-bit")
}

// sanitizeQualityCodec strips bogus "x264" tokens injected by Film2Media's default .fdl spec
// whenever the actual media URL does not indicate x264/H.264, and reflects x265/10bit if present in the URL.
func sanitizeQualityCodec(qual, mediaURL string) string {
	qual = strings.TrimSpace(strings.ReplaceAll(qual, "·", " "))
	if qual == "" {
		return ""
	}
	has264 := urlHasX264(mediaURL)
	has265 := urlHasX265(mediaURL)
	has10 := urlHas10Bit(mediaURL)

	fields := strings.Fields(qual)
	kept := make([]string, 0, len(fields))
	already265 := false
	already10 := false
	for _, tok := range fields {
		low := strings.ToLower(tok)
		if low == "x264" || low == "h264" || low == "h.264" {
			if !has264 || has265 {
				continue
			}
		}
		if low == "x265" || low == "hevc" || low == "h265" || low == "h.265" {
			already265 = true
		}
		if low == "10bit" || low == "10-bit" {
			already10 = true
		}
		kept = append(kept, tok)
	}
	if has265 && !already265 {
		kept = append(kept, "x265")
	}
	if has10 && !already10 {
		kept = append(kept, "10bit")
	}
	return strings.Join(kept, " ")
}

func combineFDLQuality(q, spec, mediaURL string) string {
	q = strings.TrimSpace(q)
	spec = strings.TrimSpace(strings.ReplaceAll(spec, "·", " "))
	spec = strings.Join(strings.Fields(spec), " ")
	var combined string
	switch {
	case q == "":
		combined = spec
	case spec == "":
		combined = q
	case strings.Contains(strings.ToLower(spec), strings.ToLower(q)):
		combined = spec
	default:
		combined = q + " " + spec
	}
	return sanitizeQualityCodec(combined, mediaURL)
}

func parseJSONInt(raw json.RawMessage) int {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return 0
	}
	var n int
	if err := json.Unmarshal(raw, &n); err == nil {
		return n
	}
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return int(f)
	}
	var str string
	if err := json.Unmarshal(raw, &str); err == nil {
		if v, err := strconv.Atoi(strings.TrimSpace(str)); err == nil {
			return v
		}
	}
	return 0
}

func parseJSONStringOrInt(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return ""
	}
	var str string
	if err := json.Unmarshal(raw, &str); err == nil {
		return strings.TrimSpace(str)
	}
	var n int
	if err := json.Unmarshal(raw, &n); err == nil {
		return strconv.Itoa(n)
	}
	return ""
}

func parseJSONNonZeroLabel(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" || s == "0" || s == "false" {
		return ""
	}
	var str string
	if err := json.Unmarshal(raw, &str); err == nil {
		return strings.TrimSpace(str)
	}
	return ""
}

func joinFDLMediaURL(baseURL, relPath string) string {
	relPath = strings.TrimSpace(relPath)
	if relPath == "" {
		return ""
	}
	if strings.HasPrefix(relPath, "http://") || strings.HasPrefix(relPath, "https://") {
		return relPath
	}
	baseURL = strings.TrimSpace(baseURL)
	if baseURL == "" {
		return ""
	}
	return strings.TrimRight(baseURL, "/") + "/" + strings.TrimLeft(relPath, "/")
}

func (c *Client) parseFDLSeriesDownloads(fdlBlock string) []model.SeasonBlock {
	m := reFDLJSONScript.FindStringSubmatch(fdlBlock)
	if len(m) < 2 {
		return nil
	}
	var payload fdlSeriesPayload
	if err := json.Unmarshal([]byte(strings.TrimSpace(m[1])), &payload); err != nil {
		return nil
	}
	if len(payload.Seasons) == 0 {
		return nil
	}

	baseMap := make(map[string]string)
	if trimmed := strings.TrimSpace(string(payload.Base)); strings.HasPrefix(trimmed, "{") {
		_ = json.Unmarshal([]byte(trimmed), &baseMap)
	}

	seasonTitles := make(map[int]string)
	tabTitles := make(map[string]string)
	for _, btn := range reButtonTag.FindAllString(fdlBlock, -1) {
		openBtn := reOpenButton.FindString(btn)
		cls := extractAttr(openBtn, "class")
		txt := cleanText(btn)
		if txt == "" {
			continue
		}
		if hasCSSClass(cls, "fdl-season") {
			if idx, err := strconv.Atoi(strings.TrimSpace(extractAttr(openBtn, "data-season"))); err == nil {
				seasonTitles[idx] = txt
			}
		}
		if hasCSSClass(cls, "fdl-tab") {
			if t := strings.TrimSpace(extractAttr(openBtn, "data-type")); t != "" {
				tabTitles[t] = txt
			}
		}
	}

	var seasons []model.SeasonBlock
	for sIdx, sd := range payload.Seasons {
		typesMap := make(map[string][]fdlQualityData)
		if trimmed := strings.TrimSpace(string(sd.Types)); strings.HasPrefix(trimmed, "{") {
			_ = json.Unmarshal([]byte(trimmed), &typesMap)
		}
		if len(typesMap) == 0 {
			continue
		}

		noteMap := make(map[string][]string)
		if trimmed := strings.TrimSpace(string(sd.Note)); strings.HasPrefix(trimmed, "{") {
			_ = json.Unmarshal([]byte(trimmed), &noteMap)
		}

		// Order types consistently: dub, sub, none, then any other sorted keys.
		orderedTypes := make([]string, 0, len(typesMap))
		seenType := make(map[string]struct{}, len(typesMap))
		for _, pref := range []string{"dub", "sub", "none"} {
			if _, ok := typesMap[pref]; ok {
				orderedTypes = append(orderedTypes, pref)
				seenType[pref] = struct{}{}
			}
		}
		var extraTypes []string
		for k := range typesMap {
			if _, ok := seenType[k]; !ok {
				extraTypes = append(extraTypes, k)
			}
		}
		sort.Strings(extraTypes)
		orderedTypes = append(orderedTypes, extraTypes...)

		title := seasonTitles[sIdx]
		if title == "" {
			title = fmt.Sprintf("فصل %d", sIdx+1)
		}

		badge := ""
		for _, tk := range orderedTypes {
			if notes := noteMap[tk]; len(notes) > 0 && strings.TrimSpace(notes[0]) != "" {
				badge = strings.TrimSpace(notes[0])
				break
			}
		}

		sb := model.SeasonBlock{
			Title: title,
			Badge: badge,
		}

		for _, tk := range orderedTypes {
			quals := typesMap[tk]
			kind := fdlTypeToKind(tk)
			grpTitle := tabTitles[tk]
			if grpTitle == "" {
				grpTitle = fdlDefaultTypeTitle(tk)
			}
			grp := model.DownloadGroup{
				Title: grpTitle,
				Kind:  kind,
			}

			seenURL := make(map[string]struct{})
			for _, qd := range quals {
				for _, ep := range qd.Eps {
					// Tuple format: [from, to, label, MB, minutes, server, path, fileId]
					if len(ep) < 7 {
						continue
					}
					serverKey := parseJSONStringOrInt(ep[5])
					relPath := parseJSONStringOrInt(ep[6])
					fullURL := joinFDLMediaURL(baseMap[serverKey], relPath)
					if fullURL == "" || !isPlayableOrMediaURL(fullURL) {
						continue
					}
					if _, dup := seenURL[fullURL]; dup {
						continue
					}
					seenURL[fullURL] = struct{}{}

					epFrom := parseJSONInt(ep[0])
					epTo := parseJSONInt(ep[1])
					customLbl := parseJSONNonZeroLabel(ep[2])
					sizeMB := parseJSONInt(ep[3])

					lbl := customLbl
					if lbl == "" {
						if epFrom > 0 && epTo > epFrom {
							lbl = fmt.Sprintf("قسمت %02d و %02d", epFrom, epTo)
						} else if epFrom > 0 {
							lbl = fmt.Sprintf("قسمت %02d", epFrom)
						} else {
							lbl = model.CleanEpisodeLabel("", fullURL)
						}
					}

					q := combineFDLQuality(qd.Q, qd.Spec, fullURL)
					if q == "" {
						q = model.DetectQualityLabel(lbl, fullURL)
					}

					grp.Items = append(grp.Items, model.DownloadItem{
						Label:     lbl,
						Quality:   q,
						Size:      formatFDLSizeMB(sizeMB),
						URL:       fullURL,
						AudioKind: kind,
					})
				}
			}

			if len(grp.Items) > 0 {
				sb.Groups = append(sb.Groups, grp)
			}
		}

		if len(sb.Groups) > 0 {
			seasons = append(seasons, sb)
		}
	}
	return seasons
}

type fdlTabInfo struct {
	Type  string
	Title string
}

func (c *Client) parseFDLMovieDownloads(fdlBlock string) []model.DownloadGroup {
	tabByControls := make(map[string]fdlTabInfo)
	tabByID := make(map[string]fdlTabInfo)
	for _, btn := range reButtonTag.FindAllString(fdlBlock, -1) {
		openBtn := reOpenButton.FindString(btn)
		if !hasCSSClass(extractAttr(openBtn, "class"), "fdl-tab") {
			continue
		}
		info := fdlTabInfo{
			Type:  strings.TrimSpace(extractAttr(openBtn, "data-type")),
			Title: cleanText(btn),
		}
		if ctrl := strings.TrimSpace(extractAttr(openBtn, "aria-controls")); ctrl != "" {
			tabByControls[ctrl] = info
		}
		if id := strings.TrimSpace(extractAttr(openBtn, "id")); id != "" {
			tabByID[id] = info
		}
	}

	var groups []model.DownloadGroup
	lower := strings.ToLower(fdlBlock)
	search := 0
	for {
		idx := strings.Index(lower[search:], "<div")
		if idx < 0 {
			break
		}
		pos := search + idx
		nextIdx := pos + 4
		if nextIdx >= len(fdlBlock) || !(fdlBlock[nextIdx] == '>' || fdlBlock[nextIdx] == ' ' || fdlBlock[nextIdx] == '\t' || fdlBlock[nextIdx] == '\n' || fdlBlock[nextIdx] == '\r') {
			search = nextIdx
			continue
		}
		tagEnd, _ := findTagEnd(fdlBlock, pos)
		if tagEnd < 0 {
			break
		}
		openTag := fdlBlock[pos:tagEnd]
		if !hasCSSClass(extractAttr(openTag, "class"), "fdl-list") {
			search = tagEnd
			continue
		}

		panelHTML, endPos := findBalancedTag(fdlBlock, pos, "div")
		panelID := strings.TrimSpace(extractAttr(openTag, "id"))
		labeledBy := strings.TrimSpace(extractAttr(openTag, "aria-labelledby"))

		info, ok := tabByControls[panelID]
		if !ok && labeledBy != "" {
			info, ok = tabByID[labeledBy]
		}
		if !ok && strings.HasPrefix(panelID, "fdl-p-") {
			info.Type = strings.TrimPrefix(panelID, "fdl-p-")
		}
		if info.Title == "" {
			info.Title = fdlDefaultTypeTitle(info.Type)
		}

		grp := model.DownloadGroup{
			Title: info.Title,
			Kind:  fdlTypeToKind(info.Type),
		}

		// Parse each <section class="fdl-q"> inside this panel
		lowerPanel := strings.ToLower(panelHTML)
		qSearch := 0
		for {
			qIdx := strings.Index(lowerPanel[qSearch:], "<section")
			if qIdx < 0 {
				break
			}
			qPos := qSearch + qIdx
			qTagEnd, _ := findTagEnd(panelHTML, qPos)
			if qTagEnd < 0 {
				break
			}
			qOpen := panelHTML[qPos:qTagEnd]
			if !hasCSSClass(extractAttr(qOpen, "class"), "fdl-q") {
				qSearch = qTagEnd
				continue
			}

			qBlock, qEnd := findBalancedTag(panelHTML, qPos, "section")
			qName := ""
			if hm := reH3Any.FindStringSubmatch(qBlock); len(hm) > 1 {
				qName = cleanText(hm[1])
			}

			// Parse each <div class="fdl-row"> inside this quality section
			lowerQ := strings.ToLower(qBlock)
			rSearch := 0
			for {
				rIdx := strings.Index(lowerQ[rSearch:], "<div")
				if rIdx < 0 {
					break
				}
				rPos := rSearch + rIdx
				rTagEnd, _ := findTagEnd(qBlock, rPos)
				if rTagEnd < 0 {
					break
				}
				rOpen := qBlock[rPos:rTagEnd]
				if !hasCSSClass(extractAttr(rOpen, "class"), "fdl-row") {
					rSearch = rTagEnd
					continue
				}

				rowHTML, rEnd := findBalancedTag(qBlock, rPos, "div")
				mediaURL := extractFDLRowMediaURL(rowHTML)
				if mediaURL != "" {
					spec := ""
					if specDiv := extractDivByClass(rowHTML, "fdl-spec"); specDiv != "" {
						spec = cleanText(specDiv)
					}
					sizeText := ""
					if sizeDiv := extractDivByClass(rowHTML, "fdl-size"); sizeDiv != "" {
						sizeText = cleanText(sizeDiv)
					}
					qual := combineFDLQuality(qName, spec, mediaURL)
					if qual == "" {
						qual = model.DetectQualityLabel(qName, spec, mediaURL)
					}
					lbl := qual
					if lbl == "" {
						lbl = filenameFromURL(mediaURL)
					}
					grp.Items = append(grp.Items, model.DownloadItem{
						Label:     lbl,
						Quality:   qual,
						Size:      sizeText,
						URL:       mediaURL,
						AudioKind: grp.Kind,
					})
				}

				if rEnd > rPos {
					rSearch = rEnd
				} else {
					rSearch = rTagEnd
				}
			}

			if qEnd > qPos {
				qSearch = qEnd
			} else {
				qSearch = qTagEnd
			}
		}

		if len(grp.Items) > 0 {
			groups = append(groups, grp)
		}

		if endPos > pos {
			search = endPos
		} else {
			search = tagEnd
		}
	}
	return groups
}

func extractFDLRowMediaURL(rowHTML string) string {
	if u := extractMovieDirectURL(rowHTML); u != "" {
		return u
	}
	for _, openBtn := range reOpenButton.FindAllString(rowHTML, -1) {
		for _, attr := range []string{"data-km", "data-copy"} {
			if raw := strings.TrimSpace(extractAttr(openBtn, attr)); raw != "" && isPlayableOrMediaURL(raw) {
				return raw
			}
		}
	}
	return ""
}
