package scraper

import (
	"context"
	"net/url"
	"path"
	"regexp"
	"strings"
	"time"
	"unicode"
	"watchit/internal/model"
)

var (
	reH1Title        = regexp.MustCompile(`(?is)<h1[^>]*class="[^"]*entry-title[^"]*"[^>]*>(.*?)</h1>`)
	reIMDbRating     = regexp.MustCompile(`(?is)imdb\.com/title/[^"']*"[^>]*>.*?<strong[^>]*>([^<]+)</strong>`)
	reSatisfaction   = regexp.MustCompile(`(?is)<span[^>]*class="[^"]*feedback-satisfaction[^"]*"[^>]*>([^<]+)</span>`)
	reGroupTitleP    = regexp.MustCompile(`(?is)<p[^>]*class="[^"]*title[^"]*"[^>]*>(.*?)</p>`)
	reSpanText       = regexp.MustCompile(`(?is)<span[^>]*class="[^"]*\btext\b[^"]*"[^>]*>(.*?)</span>`)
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
)

// FetchDetail fetches and extracts banner, plot, metadata, and #downloads from a movie/series page.
func (c *Client) FetchDetail(ctx context.Context, pageURL string) (*model.MediaDetail, error) {
	resolved := c.ResolvePageURL(pageURL)
	body, _, err := c.FetchBytes(ctx, resolved, 5*time.Minute, "")
	if err != nil {
		return nil, err
	}
	return c.ParseDetail(resolved, string(body)), nil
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
		} else {
			sb.FolderLinks = c.parseLegacySeasonLinks(seasonHTML)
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

			quality := ""
			if qm := reSpanText.FindStringSubmatch(liHTML); len(qm) > 1 {
				quality = cleanText(qm[1])
			}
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

func (c *Client) parseLegacySeasonLinks(seasonHTML string) []model.DownloadItem {
	var items []model.DownloadItem
	for _, aMatch := range reAnchorTag.FindAllString(seasonHTML, -1) {
		openA := reOpenAnchor.FindString(aMatch)
		cls := extractAttr(openA, "class")
		if strings.Contains(cls, "require-login") {
			continue
		}
		href := extractAttr(openA, "href")
		if href == "" || href == "#" {
			continue
		}
		label := cleanText(aMatch)
		if label == "" {
			continue
		}
		isFolder := strings.HasSuffix(strings.Split(href, "?")[0], "/")
		items = append(items, model.DownloadItem{
			Label:    label,
			URL:      href,
			IsFolder: isFolder,
		})
	}
	return items
}

func (c *Client) extractEpisodeItems(liHTML, quality, encoder, kind string) []model.DownloadItem {
	var items []model.DownloadItem
	seen := make(map[string]struct{})
	for _, aMatch := range reAnchorTag.FindAllString(liHTML, -1) {
		openA := reOpenAnchor.FindString(aMatch)
		cls := extractAttr(openA, "class")
		if strings.Contains(cls, "require-login") {
			continue
		}
		href := extractAttr(openA, "href")
		if href == "" || href == "#" {
			continue
		}
		if strings.Contains(href, "?playit=") {
			continue
		}
		if !isPlayableOrMediaURL(href) {
			continue
		}
		if _, dup := seen[href]; dup {
			continue
		}
		seen[href] = struct{}{}

		label := cleanText(aMatch)
		if label == "" {
			label = filenameFromURL(href)
		}
		items = append(items, model.DownloadItem{
			Label:     label,
			Quality:   quality,
			Encoder:   encoder,
			URL:       href,
			AudioKind: kind,
		})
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

			quality := ""
			if qm := reSpanText.FindStringSubmatch(liHTML); len(qm) > 1 {
				quality = cleanText(qm[1])
			}
			encoder := ""
			if em := reEncoderText.FindStringSubmatch(liHTML); len(em) > 1 {
				encoder = sanitizeMeta(cleanText(em[1]))
			}

			mediaURL := extractMovieDirectURL(liHTML)
			if mediaURL != "" {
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

// FetchDirectoryEpisodes fetches a legacy season directory listing and returns playable episode URLs.
func (c *Client) FetchDirectoryEpisodes(ctx context.Context, dirURL string) ([]model.DownloadItem, error) {
	body, _, err := c.FetchBytes(ctx, dirURL, 5*time.Minute, "")
	if err != nil {
		return nil, err
	}
	return ParseDirectoryListing(dirURL, string(body)), nil
}

// ParseDirectoryListing extracts playable video files from an Apache/Nginx directory index HTML page.
func ParseDirectoryListing(baseDirURL, htmlDoc string) []model.DownloadItem {
	base, err := url.Parse(baseDirURL)
	var items []model.DownloadItem
	seen := make(map[string]struct{})
	for _, aMatch := range reAnchorTag.FindAllString(htmlDoc, -1) {
		openA := reOpenAnchor.FindString(aMatch)
		href := extractAttr(openA, "href")
		if href == "" || href == "../" || strings.HasPrefix(href, "?") || strings.HasPrefix(href, "#") {
			continue
		}
		resolved := href
		if err == nil {
			if ref, rErr := url.Parse(href); rErr == nil {
				resolved = base.ResolveReference(ref).String()
			}
		}
		if !isPlayableOrMediaURL(resolved) {
			continue
		}
		if _, dup := seen[resolved]; dup {
			continue
		}
		seen[resolved] = struct{}{}
		label := cleanText(aMatch)
		if label == "" || strings.HasSuffix(label, "..") {
			label = filenameFromURL(resolved)
		}
		items = append(items, model.DownloadItem{
			Label: label,
			URL:   resolved,
		})
	}
	return items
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
