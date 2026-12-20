package scraper

import (
	"context"
	"regexp"
	"strings"
	"time"
	"watchit/internal/model"
)

var (
	reHeroSlide      = regexp.MustCompile(`(?s)<div class="splide__slide">(.*?)</div>\s*</div>`)
	reImgTag         = regexp.MustCompile(`(?is)<img\b[^>]*>`)
	reAnchorTag      = regexp.MustCompile(`(?is)<a\b[^>]*>.*?</a>`)
	reOpenAnchor     = regexp.MustCompile(`(?is)<a\b[^>]*>`)
	reH2EntryTitle   = regexp.MustCompile(`(?is)<h2[^>]*class="[^"]*entry-title[^"]*"[^>]*>(.*?)</h2>`)
	reH2Any          = regexp.MustCompile(`(?is)<h2[^>]*>(.*?)</h2>`)
	reSubtitleP      = regexp.MustCompile(`(?is)<p[^>]*class="[^"]*text-muted[^"]*"[^>]*>(.*?)</p>`)
	reSectionTitleP  = regexp.MustCompile(`(?is)<p[^>]*id="[^"]*-title"[^>]*>(.*?)</p>`)
	reStrongTag      = regexp.MustCompile(`(?is)<strong[^>]*>(.*?)</strong>`)
	reYearInHero     = regexp.MustCompile(`\b(19\d\d|20\d\d)\b`)
	reEntryMetaScore = regexp.MustCompile(`(?is)<strong[^>]*>(\d+(?:\.\d+)?)</strong>`)
)

// FetchHome fetches and parses the homepage hero spotlight and showcase sections.
func (c *Client) FetchHome(ctx context.Context) (*model.HomePage, error) {
	body, _, err := c.fetchSiteWithFailover(ctx, "/", 5*time.Minute, "", func(b []byte) bool {
		p := c.ParseHome(string(b))
		return len(p.Hero) > 0 || len(p.Sections) > 0
	})
	if err != nil {
		return nil, err
	}
	return c.ParseHome(string(body)), nil
}

// ParseHome parses the homepage HTML without loading headers, login boxes, or footers.
func (c *Client) ParseHome(htmlDoc string) *model.HomePage {
	page := &model.HomePage{}

	if heroSec := extractTagByID(htmlDoc, "section", "suggested-movies"); heroSec != "" {
		page.Hero = c.parseHeroSection(heroSec)
	}

	lowerDoc := strings.ToLower(htmlDoc)
	search := 0
	for {
		idx := strings.Index(lowerDoc[search:], "<section")
		if idx < 0 {
			break
		}
		pos := search + idx
		tagEnd, _ := findTagEnd(htmlDoc, pos)
		if tagEnd < 0 {
			break
		}
		openTag := htmlDoc[pos:tagEnd]
		secID := extractAttr(openTag, "id")
		if strings.HasPrefix(secID, "carougsel-posts") || strings.Contains(extractAttr(openTag, "class"), "posts-splide") {
			secBlock, endPos := findBalancedTag(htmlDoc, pos, "section")
			sec := c.parseShowcaseSection(secID, secBlock)
			if len(sec.Items) > 0 {
				page.Sections = append(page.Sections, sec)
			}
			if endPos > pos {
				search = endPos
				continue
			}
		}
		search = tagEnd
	}

	return page
}

func (c *Client) parseHeroSection(secHTML string) []model.HeroItem {
	var items []model.HeroItem
	lower := strings.ToLower(secHTML)
	search := 0
	for {
		idx := strings.Index(lower[search:], `class="splide__slide"`)
		if idx < 0 {
			break
		}
		divStart := strings.LastIndex(lower[:search+idx], "<div")
		if divStart < 0 {
			search += idx + 10
			continue
		}
		slideHTML, endPos := findBalancedTag(secHTML, divStart, "div")
		if slideHTML == "" {
			break
		}

		var item model.HeroItem
		if imgTag := reImgTag.FindString(slideHTML); imgTag != "" {
			src := extractAttr(imgTag, "data-splide-lazy")
			if src == "" {
				src = extractAttr(imgTag, "src")
			}
			item.BannerURL = c.ResolveImageURL(src)
		}

		for _, aMatch := range reAnchorTag.FindAllString(slideHTML, -1) {
			openA := reOpenAnchor.FindString(aMatch)
			href := extractAttr(openA, "href")
			if href == "" {
				continue
			}
			if h2 := reH2Any.FindStringSubmatch(aMatch); len(h2) > 1 {
				item.Title = cleanText(h2[1])
				item.URL = c.ResolvePageURL(href)
				break
			}
		}

		if st := reStrongTag.FindStringSubmatch(slideHTML); len(st) > 1 {
			item.Rating = cleanText(st[1])
		}
		// Extract standalone year before the title anchor if present.
		if contentIdx := strings.Index(slideHTML, `class="container-fluid content"`); contentIdx >= 0 {
			sub := stripTags(slideHTML[contentIdx:])
			if ym := reYearInHero.FindString(sub); ym != "" && !strings.Contains(item.Title, ym) {
				item.Year = ym
			}
		}

		if item.Title != "" && item.URL != "" {
			items = append(items, item)
		}

		if endPos > divStart {
			search = endPos
		} else {
			search += idx + 10
		}
	}
	return items
}

func (c *Client) parseShowcaseSection(secID, secHTML string) model.Section {
	sec := model.Section{ID: secID}
	if tm := reSectionTitleP.FindStringSubmatch(secHTML); len(tm) > 1 {
		sec.Title = cleanText(tm[1])
	}
	for _, aTag := range reOpenAnchor.FindAllString(secHTML, 4) {
		if strings.Contains(extractAttr(aTag, "class"), "btn-toPrimary") {
			sec.MoreURL = c.ResolvePageURL(extractAttr(aTag, "href"))
			break
		}
	}

	lower := strings.ToLower(secHTML)
	search := 0
	for {
		idx := strings.Index(lower[search:], "<article")
		if idx < 0 {
			break
		}
		pos := search + idx
		artHTML, endPos := findBalancedTag(secHTML, pos, "article")
		if card, ok := c.parseEntryCard(artHTML); ok {
			sec.Items = append(sec.Items, card)
		}
		if endPos > pos {
			search = endPos
		} else {
			search = pos + 8
		}
	}
	return sec
}

func (c *Client) parseEntryCard(artHTML string) (model.MediaCard, bool) {
	var card model.MediaCard

	for _, openA := range reOpenAnchor.FindAllString(artHTML, -1) {
		if strings.Contains(extractAttr(openA, "class"), "stretched-link") {
			card.URL = c.ResolvePageURL(extractAttr(openA, "href"))
			break
		}
	}
	if h2 := reH2EntryTitle.FindStringSubmatch(artHTML); len(h2) > 1 {
		card.Title = cleanText(h2[1])
	}
	if card.URL == "" || card.Title == "" {
		return card, false
	}

	if strings.Contains(card.URL, "/series/") {
		card.Type = "series"
	} else {
		card.Type = "movie"
	}

	if imgTag := reImgTag.FindString(artHTML); imgTag != "" {
		src := extractAttr(imgTag, "data-splide-lazy")
		if src == "" {
			src = extractAttr(imgTag, "data-src")
		}
		if src == "" {
			src = extractAttr(imgTag, "src")
		}
		card.PosterURL = c.ResolveImageURL(src)
	}

	if sub := reSubtitleP.FindStringSubmatch(artHTML); len(sub) > 1 {
		card.Subtitle = cleanText(sub[1])
	}

	card.IsDubbed = strings.Contains(artHTML, `title="دوبله فارسی"`) || strings.Contains(artHTML, "دوبله فارسی")
	card.IsHardsub = strings.Contains(artHTML, `title="زیرنویس چسبیده"`) || strings.Contains(artHTML, "زیرنویس چسبیده")

	if metaIdx := strings.Index(artHTML, `class="entry-meta"`); metaIdx >= 0 {
		endMeta := strings.Index(artHTML[metaIdx:], `class="entry-icons"`)
		metaSlice := artHTML[metaIdx:]
		if endMeta > 0 {
			metaSlice = artHTML[metaIdx : metaIdx+endMeta]
		}
		if rm := reEntryMetaScore.FindStringSubmatch(metaSlice); len(rm) > 1 {
			card.Rating = rm[1]
		}
	}

	if gIdx := strings.Index(artHTML, `class="entry-ganers"`); gIdx >= 0 {
		gBlock, _ := findBalancedTag(artHTML, strings.LastIndex(artHTML[:gIdx], "<div"), "div")
		for _, aMatch := range reAnchorTag.FindAllString(gBlock, -1) {
			if g := cleanText(aMatch); g != "" {
				card.Genres = append(card.Genres, g)
			}
		}
	}

	return card, true
}
