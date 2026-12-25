package model

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// QualityOption represents one selectable stream quality variant for the current movie or episode.
type QualityOption struct {
	Label       string
	ShortLabel  string
	GroupTitle  string
	AudioKind   string
	Resolution  int
	Item        DownloadItem
	Playlist    []DownloadItem
	PlaylistIdx int
}

var (
	reEpCode   = regexp.MustCompile(`(?i)(?:S\d{1,2}\s*E|EP?|Episode\s*)0*(\d{1,4})\b`)
	reEpFa     = regexp.MustCompile(`قسمت\s*0*(\d{1,4})`)
	reNumToken = regexp.MustCompile(`\b0*(\d{1,4})\b`)
)

func normalizeDigits(s string) string {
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

func urlBaseName(raw string) string {
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return path.Base(raw)
	}
	base := path.Base(u.Path)
	if dec, dErr := url.PathUnescape(base); dErr == nil {
		return dec
	}
	return base
}

func isResOrYearNum(n int) bool {
	switch n {
	case 360, 480, 540, 720, 1080, 2160:
		return true
	}
	return n >= 1900 && n <= 2099
}

// ExtractEpisodeNumber extracts a positive integer episode number from an item's label or URL, returning 0 if none.
func ExtractEpisodeNumber(item DownloadItem) int {
	label := normalizeDigits(item.Label)
	base := normalizeDigits(urlBaseName(item.URL))

	if m := reEpCode.FindStringSubmatch(label); len(m) > 1 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return n
		}
	}
	if m := reEpFa.FindStringSubmatch(label); len(m) > 1 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return n
		}
	}
	if m := reEpCode.FindStringSubmatch(base); len(m) > 1 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return n
		}
	}
	for _, m := range reNumToken.FindAllStringSubmatch(label, -1) {
		if len(m) > 1 {
			if n, err := strconv.Atoi(m[1]); err == nil && n > 0 && !isResOrYearNum(n) {
				return n
			}
		}
	}
	return 0
}

// ExtractEpisodeKey extracts a canonical episode identifier (e.g. "ep:2") from an item's label or URL.
func ExtractEpisodeKey(item DownloadItem) string {
	if n := ExtractEpisodeNumber(item); n > 0 {
		return fmt.Sprintf("ep:%d", n)
	}
	label := normalizeDigits(item.Label)
	base := normalizeDigits(urlBaseName(item.URL))
	norm := strings.ToLower(strings.TrimSpace(label))
	if norm != "" {
		return "lbl:" + norm
	}
	return "url:" + strings.ToLower(base)
}

// ParseResolution detects vertical pixel resolution (2160, 1080, 720, 540, 480, 360) from text hints.
func ParseResolution(texts ...string) int {
	combined := strings.ToLower(normalizeDigits(strings.Join(texts, " ")))
	switch {
	case strings.Contains(combined, "2160") || regexpWord4K(combined):
		return 2160
	case strings.Contains(combined, "1080"):
		return 1080
	case strings.Contains(combined, "720"):
		return 720
	case strings.Contains(combined, "540"):
		return 540
	case strings.Contains(combined, "480"):
		return 480
	case strings.Contains(combined, "360"):
		return 360
	default:
		return 0
	}
}

func regexpWord4K(s string) bool {
	idx := strings.Index(s, "4k")
	for idx >= 0 {
		leftOK := idx == 0 || !isAlphaNumByte(s[idx-1])
		rightIdx := idx + 2
		rightOK := rightIdx >= len(s) || !isAlphaNumByte(s[rightIdx])
		if leftOK && rightOK {
			return true
		}
		next := strings.Index(s[idx+2:], "4k")
		if next < 0 {
			break
		}
		idx += 2 + next
	}
	return false
}

func isAlphaNumByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9')
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func audioTagFA(kind string) string {
	switch kind {
	case "dubbed":
		return "دوبله"
	case "hardsub":
		return "زیرنویس"
	case "original":
		return "زبان اصلی"
	default:
		return ""
	}
}

func hasVideoExt(s string) bool {
	low := strings.ToLower(strings.TrimSpace(s))
	for _, ext := range []string{".mkv", ".mp4", ".avi", ".webm", ".mov", ".m4v"} {
		if strings.Contains(low, ext) {
			return true
		}
	}
	return false
}

// CleanEpisodeLabel formats raw media filenames or truncated directory labels into clean Persian episode labels.
func CleanEpisodeLabel(rawLabel, rawURL string) string {
	lbl := strings.TrimSpace(rawLabel)
	looksRaw := lbl == "" ||
		hasVideoExt(lbl) ||
		strings.HasSuffix(lbl, "..") ||
		strings.HasSuffix(lbl, "..>") ||
		(reEpCode.MatchString(lbl) && (strings.Contains(lbl, ".") || strings.Contains(lbl, "_")))

	if looksRaw {
		if n := ExtractEpisodeNumber(DownloadItem{Label: lbl, URL: rawURL}); n > 0 {
			return fmt.Sprintf("قسمت %02d", n)
		}
		base := urlBaseName(rawURL)
		if dot := strings.LastIndexByte(base, '.'); dot > 0 {
			base = base[:dot]
		}
		if base != "" {
			return base
		}
	}
	return lbl
}

func detectCodecTag(texts ...string) string {
	combined := strings.ToLower(normalizeDigits(strings.Join(texts, " ")))
	has10Bit := strings.Contains(combined, "10bit") || strings.Contains(combined, "10-bit")
	hasX265 := strings.Contains(combined, "x265") || strings.Contains(combined, "hevc") || strings.Contains(combined, "h265") || strings.Contains(combined, "h.265")
	switch {
	case has10Bit && hasX265:
		return "10bit x265"
	case hasX265:
		return "x265"
	case has10Bit:
		return "10bit"
	default:
		return ""
	}
}

// DetectQualityLabel infers a concise resolution/codec label (e.g. "720p x265", "480p") from text hints.
func DetectQualityLabel(texts ...string) string {
	res := ParseResolution(texts...)
	codec := detectCodecTag(texts...)
	resStr := ""
	switch res {
	case 2160:
		resStr = "4K 2160p"
	case 1080, 720, 540, 480, 360:
		resStr = fmt.Sprintf("%dp", res)
	}
	switch {
	case resStr != "" && codec != "":
		return resStr + " " + codec
	case resStr != "":
		return resStr
	case codec != "":
		return codec
	default:
		return ""
	}
}

// DetectAudioKind infers dubbed / original / hardsub from file names, folder names, or headings.
func DetectAudioKind(texts ...string) string {
	combined := strings.ToLower(strings.Join(texts, " "))
	switch {
	case strings.Contains(combined, "دوبله") || strings.Contains(combined, "dubbed") || strings.Contains(combined, "dubbled") || strings.Contains(combined, "farsi.dub"):
		return "dubbed"
	case strings.Contains(combined, "بدون زیرنویس") || strings.Contains(combined, "original"):
		return "original"
	case strings.Contains(combined, "زیرنویس") || strings.Contains(combined, "hardsub") || strings.Contains(combined, "softsub") || strings.Contains(combined, "farsi.sub"):
		return "hardsub"
	default:
		return ""
	}
}

func normalizeSpaces(s string) string {
	return strings.Join(strings.Fields(strings.TrimSpace(s)), " ")
}

// GroupItemsByQualityTier groups a list of episode/media links into selectable quality tiers,
// guaranteeing at most one ordered item per episode inside each tier.
func GroupItemsByQualityTier(items []DownloadItem, fallbackHint, defaultAudioKind string) []QualityTier {
	type tierBucket struct {
		tier     QualityTier
		spillIdx int
		epSeen   map[string]struct{}
	}

	buckets := make([]*tierBucket, 0, 4)
	findOrCreateBucket := func(baseKey, qual, enc, ak string, res int, epKey string) (*tierBucket, int) {
		for idx, b := range buckets {
			if b.tier.Key == baseKey {
				if epKey == "" {
					return b, idx
				}
				if _, dup := b.epSeen[epKey]; !dup {
					return b, idx
				}
			}
		}
		// Either no bucket for baseKey yet, or all matching buckets already contain epKey -> create a spillover bucket
		spill := 0
		for _, b := range buckets {
			if b.tier.Key == baseKey {
				spill++
			}
		}
		tb := &tierBucket{
			tier: QualityTier{
				Key:        baseKey,
				Quality:    qual,
				Encoder:    enc,
				AudioKind:  ak,
				Resolution: res,
			},
			spillIdx: spill,
			epSeen:   make(map[string]struct{}),
		}
		buckets = append(buckets, tb)
		return tb, len(buckets) - 1
	}

	for _, it := range items {
		if it.IsFolder || strings.TrimSpace(it.URL) == "" {
			continue
		}
		epKey := ExtractEpisodeKey(it)
		normQ := normalizeSpaces(it.Quality)
		normEnc := normalizeSpaces(it.Encoder)
		ak := firstNonEmpty(it.AudioKind, DetectAudioKind(it.Label, it.URL, fallbackHint), defaultAudioKind)

		var baseKey, tierQual string
		var res int
		if normQ != "" {
			res = ParseResolution(normQ, it.URL, fallbackHint)
			tierQual = normQ
			baseKey = strings.ToLower(normQ) + "|" + strings.ToLower(normEnc) + "|" + ak
		} else {
			res = ParseResolution(it.Label, it.URL, fallbackHint)
			codec := detectCodecTag(it.Label, it.URL, fallbackHint)
			tierQual = DetectQualityLabel(it.Label, it.URL, fallbackHint)
			baseKey = fmt.Sprintf("r:%d|c:%s|a:%s", res, codec, ak)
		}

		tb, _ := findOrCreateBucket(baseKey, tierQual, normEnc, ak, res, epKey)
		if epKey != "" {
			tb.epSeen[epKey] = struct{}{}
		}

		cleaned := it
		cleaned.Label = CleanEpisodeLabel(it.Label, it.URL)
		if cleaned.Quality == "" {
			cleaned.Quality = tierQual
		}
		if cleaned.AudioKind == "" {
			cleaned.AudioKind = ak
		}
		tb.tier.Items = append(tb.tier.Items, cleaned)
	}

	if len(buckets) == 0 {
		return nil
	}

	// Sort episodes ascending by episode number inside each tier
	for _, b := range buckets {
		sort.SliceStable(b.tier.Items, func(i, j int) bool {
			ni := ExtractEpisodeNumber(b.tier.Items[i])
			nj := ExtractEpisodeNumber(b.tier.Items[j])
			if ni > 0 && nj > 0 {
				return ni < nj
			}
			if (ni > 0) != (nj > 0) {
				return ni > 0
			}
			return false
		})
	}

	// Sort tiers: highest resolution first, non-spillover first, codec variants stably ordered
	sort.SliceStable(buckets, func(i, j int) bool {
		if buckets[i].tier.Resolution != buckets[j].tier.Resolution {
			return buckets[i].tier.Resolution > buckets[j].tier.Resolution
		}
		if buckets[i].spillIdx != buckets[j].spillIdx {
			return buckets[i].spillIdx < buckets[j].spillIdx
		}
		return false
	})

	tiers := make([]QualityTier, len(buckets))
	for i, b := range buckets {
		t := b.tier
		short := t.Quality
		if short == "" && t.Resolution > 0 {
			short = fmt.Sprintf("%dp", t.Resolution)
		}
		if short == "" {
			short = firstNonEmpty(normalizeSpaces(fallbackHint), "کیفیت اصلی")
		}
		t.ShortLabel = short
		t.Label = short
		if t.Encoder != "" && !strings.Contains(strings.ToLower(t.Label), strings.ToLower(t.Encoder)) {
			t.Label += " · " + t.Encoder
		}
		tiers[i] = t
	}

	audioSet := make(map[string]struct{})
	for _, t := range tiers {
		if t.AudioKind != "" {
			audioSet[t.AudioKind] = struct{}{}
		}
	}
	if len(audioSet) > 1 {
		for i := range tiers {
			if tag := audioTagFA(tiers[i].AudioKind); tag != "" {
				tiers[i].Label += " — " + tag
			}
		}
	}

	counts := make(map[string]int, len(tiers))
	for _, t := range tiers {
		counts[t.Label]++
	}
	seenLabelIdx := make(map[string]int, len(tiers))
	for i := range tiers {
		lbl := tiers[i].Label
		if counts[lbl] > 1 {
			seenLabelIdx[lbl]++
			if seenLabelIdx[lbl] > 1 {
				tiers[i].Label = fmt.Sprintf("%s (#%d)", lbl, seenLabelIdx[lbl])
			}
		}
	}
	return tiers
}

// CollectQualityOptions gathers all available stream quality variants for the currently playing movie or episode.
func CollectQualityOptions(d *MediaDetail, folderItems map[string][]DownloadItem, cur DownloadItem) ([]QualityOption, int) {
	var raw []QualityOption

	if d != nil {
		// 1. Check movies (#downloads MovieGroups)
		inMovies := false
		for _, g := range d.MovieGroups {
			for _, it := range g.Items {
				if it.URL == cur.URL {
					inMovies = true
					break
				}
			}
			if inMovies {
				break
			}
		}
		if inMovies {
			for _, g := range d.MovieGroups {
				for _, it := range g.Items {
					if it.IsFolder || it.URL == "" {
						continue
					}
					ak := firstNonEmpty(it.AudioKind, g.Kind)
					raw = append(raw, QualityOption{
						GroupTitle:  g.Title,
						AudioKind:   ak,
						Resolution:  ParseResolution(it.Quality, it.Label, g.Title, it.URL),
						Item:        it,
						Playlist:    []DownloadItem{it},
						PlaylistIdx: 0,
					})
				}
			}
		} else {
			// 2. Check series (#downloads Seasons)
			seasonIdx := findSeasonForURL(d.Seasons, folderItems, cur.URL)
			if seasonIdx >= 0 {
				sb := d.Seasons[seasonIdx]
				curEp := ExtractEpisodeKey(cur)

				// Modern grouped tiers
				for _, g := range sb.Groups {
					tiers := GroupItemsByQualityTier(g.Items, g.Title, g.Kind)
					for _, tier := range tiers {
						for epIdx, it := range tier.Items {
							if ExtractEpisodeKey(it) == curEp || it.URL == cur.URL {
								raw = append(raw, QualityOption{
									GroupTitle:  g.Title,
									AudioKind:   firstNonEmpty(it.AudioKind, tier.AudioKind, g.Kind),
									Resolution:  tier.Resolution,
									Item:        it,
									Playlist:    tier.Items,
									PlaylistIdx: epIdx,
								})
							}
						}
					}
				}

				// Legacy direct links
				var directEps []DownloadItem
				for _, f := range sb.FolderLinks {
					if !f.IsFolder && f.URL != "" {
						directEps = append(directEps, f)
					}
				}
				if len(directEps) > 0 {
					for _, tier := range GroupItemsByQualityTier(directEps, sb.Title, "") {
						for epIdx, it := range tier.Items {
							if ExtractEpisodeKey(it) == curEp || it.URL == cur.URL {
								raw = append(raw, QualityOption{
									GroupTitle:  sb.Title,
									AudioKind:   firstNonEmpty(it.AudioKind, tier.AudioKind),
									Resolution:  tier.Resolution,
									Item:        it,
									Playlist:    tier.Items,
									PlaylistIdx: epIdx,
								})
							}
						}
					}
				}

				// Expanded folder links (grouped cleanly by quality tier)
				for _, f := range sb.FolderLinks {
					if !f.IsFolder {
						continue
					}
					eps := folderItems[f.URL]
					if len(eps) == 0 {
						continue
					}
					for _, tier := range GroupItemsByQualityTier(eps, f.Label, f.AudioKind) {
						for epIdx, it := range tier.Items {
							if ExtractEpisodeKey(it) == curEp || it.URL == cur.URL {
								raw = append(raw, QualityOption{
									GroupTitle:  f.Label,
									AudioKind:   firstNonEmpty(it.AudioKind, tier.AudioKind, f.AudioKind),
									Resolution:  tier.Resolution,
									Item:        it,
									Playlist:    tier.Items,
									PlaylistIdx: epIdx,
								})
							}
						}
					}
				}
			}
		}
	}

	// Ensure cur is always present
	foundCur := false
	for _, opt := range raw {
		if opt.Item.URL == cur.URL {
			foundCur = true
			break
		}
	}
	if !foundCur {
		raw = append(raw, QualityOption{
			AudioKind:   cur.AudioKind,
			Resolution:  ParseResolution(cur.Quality, cur.Label, cur.URL),
			Item:        cur,
			Playlist:    []DownloadItem{cur},
			PlaylistIdx: 0,
		})
	}

	// Deduplicate by URL
	seenURL := make(map[string]struct{}, len(raw))
	dedup := make([]QualityOption, 0, len(raw))
	for _, opt := range raw {
		if _, dup := seenURL[opt.Item.URL]; dup {
			continue
		}
		seenURL[opt.Item.URL] = struct{}{}
		dedup = append(dedup, opt)
	}

	// Detect distinct audio kinds
	audioSet := make(map[string]struct{})
	for _, opt := range dedup {
		if opt.AudioKind != "" {
			audioSet[opt.AudioKind] = struct{}{}
		}
	}
	multiAudio := len(audioSet) > 1

	// Build concise ShortLabel & readable Label
	for i := range dedup {
		o := &dedup[i]
		short := o.Item.Quality
		if short == "" && o.Resolution > 0 {
			short = fmt.Sprintf("%dp", o.Resolution)
		}
		if short == "" {
			short = firstNonEmpty(o.GroupTitle, o.Item.Label, "اصلی")
		}
		o.ShortLabel = short
		lbl := short
		if multiAudio {
			if tag := audioTagFA(o.AudioKind); tag != "" {
				lbl += " — " + tag
			} else if o.GroupTitle != "" && o.GroupTitle != short {
				lbl += " — " + o.GroupTitle
			}
		}
		o.Label = lbl
	}

	// Disambiguate colliding labels with Encoder, Size, or GroupTitle
	labelCounts := make(map[string]int, len(dedup))
	for _, o := range dedup {
		labelCounts[o.Label]++
	}
	for i := range dedup {
		o := &dedup[i]
		if labelCounts[o.Label] > 1 {
			extra := firstNonEmpty(o.Item.Encoder, o.Item.Size, o.GroupTitle)
			if extra != "" && !strings.Contains(o.Label, extra) {
				o.Label += " (" + extra + ")"
			}
		}
	}

	// Sort: highest resolution first, then matching cur.AudioKind first
	curAudio := cur.AudioKind
	sort.SliceStable(dedup, func(i, j int) bool {
		if dedup[i].Resolution != dedup[j].Resolution {
			return dedup[i].Resolution > dedup[j].Resolution
		}
		iMatch := curAudio != "" && dedup[i].AudioKind == curAudio
		jMatch := curAudio != "" && dedup[j].AudioKind == curAudio
		if iMatch != jMatch {
			return iMatch
		}
		return false
	})

	activeIdx := 0
	for i, o := range dedup {
		if o.Item.URL == cur.URL {
			activeIdx = i
			break
		}
	}
	return dedup, activeIdx
}

func findSeasonForURL(seasons []SeasonBlock, folderItems map[string][]DownloadItem, targetURL string) int {
	for sIdx, sb := range seasons {
		for _, g := range sb.Groups {
			for _, it := range g.Items {
				if it.URL == targetURL {
					return sIdx
				}
			}
		}
		for _, f := range sb.FolderLinks {
			if f.URL == targetURL {
				return sIdx
			}
			if f.IsFolder && folderItems != nil {
				for _, it := range folderItems[f.URL] {
					if it.URL == targetURL {
						return sIdx
					}
				}
			}
		}
	}
	return -1
}
