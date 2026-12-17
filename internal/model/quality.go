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

// ExtractEpisodeKey extracts a canonical episode identifier (e.g. "ep:2") from an item's label or URL.
func ExtractEpisodeKey(item DownloadItem) string {
	label := normalizeDigits(item.Label)
	base := normalizeDigits(urlBaseName(item.URL))

	if m := reEpCode.FindStringSubmatch(label); len(m) > 1 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return fmt.Sprintf("ep:%d", n)
		}
	}
	if m := reEpFa.FindStringSubmatch(label); len(m) > 1 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return fmt.Sprintf("ep:%d", n)
		}
	}
	if m := reEpCode.FindStringSubmatch(base); len(m) > 1 {
		if n, err := strconv.Atoi(m[1]); err == nil && n > 0 {
			return fmt.Sprintf("ep:%d", n)
		}
	}
	for _, m := range reNumToken.FindAllStringSubmatch(label, -1) {
		if len(m) > 1 {
			if n, err := strconv.Atoi(m[1]); err == nil && n > 0 && !isResOrYearNum(n) {
				return fmt.Sprintf("ep:%d", n)
			}
		}
	}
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
					type tierKey struct {
						quality string
						encoder string
					}
					tierLists := make(map[tierKey][]DownloadItem)
					var tierOrder []tierKey
					for _, it := range g.Items {
						if it.IsFolder || it.URL == "" {
							continue
						}
						tk := tierKey{quality: it.Quality, encoder: it.Encoder}
						if _, exists := tierLists[tk]; !exists {
							tierOrder = append(tierOrder, tk)
						}
						tierLists[tk] = append(tierLists[tk], it)
					}
					for _, tk := range tierOrder {
						tierEps := tierLists[tk]
						for epIdx, it := range tierEps {
							if ExtractEpisodeKey(it) == curEp {
								ak := firstNonEmpty(it.AudioKind, g.Kind)
								raw = append(raw, QualityOption{
									GroupTitle:  g.Title,
									AudioKind:   ak,
									Resolution:  ParseResolution(it.Quality, g.Title, it.URL),
									Item:        it,
									Playlist:    tierEps,
									PlaylistIdx: epIdx,
								})
							}
						}
					}
				}

				// Legacy direct links and expanded folder links
				var directEps []DownloadItem
				for _, f := range sb.FolderLinks {
					if !f.IsFolder && f.URL != "" {
						directEps = append(directEps, f)
					}
				}
				for epIdx, f := range directEps {
					if ExtractEpisodeKey(f) == curEp || f.URL == cur.URL {
						raw = append(raw, QualityOption{
							GroupTitle:  sb.Title,
							AudioKind:   f.AudioKind,
							Resolution:  ParseResolution(f.Quality, f.Label, f.URL),
							Item:        f,
							Playlist:    directEps,
							PlaylistIdx: epIdx,
						})
					}
				}

				for _, f := range sb.FolderLinks {
					if !f.IsFolder {
						continue
					}
					eps := folderItems[f.URL]
					if len(eps) == 0 {
						continue
					}
					for epIdx, it := range eps {
						if ExtractEpisodeKey(it) == curEp || it.URL == cur.URL {
							itCopy := it
							if itCopy.Quality == "" {
								if r := ParseResolution(it.Label, it.URL); r > 0 {
									itCopy.Quality = fmt.Sprintf("%dp", r)
								} else if r := ParseResolution(f.Label); r > 0 {
									itCopy.Quality = fmt.Sprintf("%dp", r)
								} else {
									itCopy.Quality = strings.TrimSpace(f.Label)
								}
							}
							if itCopy.AudioKind == "" {
								itCopy.AudioKind = f.AudioKind
							}
							raw = append(raw, QualityOption{
								GroupTitle:  f.Label,
								AudioKind:   itCopy.AudioKind,
								Resolution:  ParseResolution(itCopy.Quality, f.Label, itCopy.URL),
								Item:        itCopy,
								Playlist:    eps,
								PlaylistIdx: epIdx,
							})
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

	// Disambiguate colliding labels with Encoder or GroupTitle
	labelCounts := make(map[string]int, len(dedup))
	for _, o := range dedup {
		labelCounts[o.Label]++
	}
	for i := range dedup {
		o := &dedup[i]
		if labelCounts[o.Label] > 1 {
			extra := firstNonEmpty(o.Item.Encoder, o.GroupTitle)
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
